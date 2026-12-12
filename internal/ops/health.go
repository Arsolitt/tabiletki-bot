package ops

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"
)

const (
	pingTimeout       = 2 * time.Second
	shutdownTimeout   = 5 * time.Second
	readHeaderTimeout = 5 * time.Second

	contentTypeHeader = "Content-Type"
	contentTypeJSON   = "application/json"

	statusOK          = "ok"
	statusUnavailable = "unavailable"

	reasonDB     = "db"
	reasonTick   = "tick"
	reasonPoller = "poller"
)

type HealthDeps struct {
	PingDB      func(ctx context.Context) error
	LastTickAt  func() time.Time
	PollerReady func() bool
	Clock       func() time.Time
	MaxTickAge  time.Duration
}

type HealthServer struct {
	deps   HealthDeps
	logger *slog.Logger
	addr   string
	mu     sync.Mutex
}

type healthResponse struct {
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
}

func NewHealthServer(addr string, deps HealthDeps, logger *slog.Logger) *HealthServer {
	if logger == nil {
		logger = slog.Default()
	}

	return &HealthServer{deps: deps, logger: logger, addr: addr}
}

func (s *HealthServer) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", s.handleHealth)
	mux.HandleFunc("/readyz", s.handleReady)

	return mux
}

func (s *HealthServer) Run(ctx context.Context) error {
	var listenConfig net.ListenConfig

	listener, err := listenConfig.Listen(ctx, "tcp", s.Addr())
	if err != nil {
		if ctx.Err() != nil && errors.Is(err, ctx.Err()) {
			return nil
		}

		return fmt.Errorf("listen: %w", err)
	}

	server := &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: readHeaderTimeout,
	}

	s.setAddr(listener.Addr().String())

	serveErr := make(chan error, 1)

	go func() {
		serveErr <- server.Serve(listener)
	}()

	select {
	case err := <-serveErr:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}

		return err
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		s.logger.ErrorContext(shutdownCtx, "health server shutdown failed", "error", err)
	}

	if err := <-serveErr; err != nil && !errors.Is(err, http.ErrServerClosed) {
		s.logger.ErrorContext(shutdownCtx, "health server serve failed", "error", err)
	}

	return nil
}

func (s *HealthServer) Addr() string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.addr
}

func (s *HealthServer) handleHealth(w http.ResponseWriter, r *http.Request) {
	s.serve(w, r, false)
}

func (s *HealthServer) handleReady(w http.ResponseWriter, r *http.Request) {
	s.serve(w, r, true)
}

func (s *HealthServer) serve(w http.ResponseWriter, r *http.Request, ready bool) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		w.WriteHeader(http.StatusMethodNotAllowed)

		return
	}

	reason := s.check(r.Context(), ready)
	if reason != "" {
		body := healthResponse{Status: statusUnavailable, Reason: reason}
		s.writeJSON(r.Context(), w, http.StatusServiceUnavailable, body)

		return
	}

	s.writeJSON(r.Context(), w, http.StatusOK, healthResponse{Status: statusOK})
}

func (s *HealthServer) check(ctx context.Context, ready bool) string {
	if s.ping(ctx) != nil {
		return reasonDB
	}

	if !s.tickFresh() {
		return reasonTick
	}

	if ready && !s.pollerReady() {
		return reasonPoller
	}

	return ""
}

func (s *HealthServer) ping(ctx context.Context) error {
	pingCtx, cancel := context.WithTimeout(ctx, pingTimeout)
	defer cancel()

	return s.deps.PingDB(pingCtx)
}

func (s *HealthServer) tickFresh() bool {
	if s.deps.LastTickAt == nil {
		return true
	}

	last := s.deps.LastTickAt()
	if last.IsZero() {
		return false
	}

	return s.now().Sub(last) <= s.deps.MaxTickAge
}

func (s *HealthServer) pollerReady() bool {
	return s.deps.PollerReady == nil || s.deps.PollerReady()
}

func (s *HealthServer) now() time.Time {
	if s.deps.Clock != nil {
		return s.deps.Clock()
	}

	return time.Now()
}

func (s *HealthServer) writeJSON(ctx context.Context, w http.ResponseWriter, status int, body healthResponse) {
	w.Header().Set(contentTypeHeader, contentTypeJSON)
	w.WriteHeader(status)

	if err := json.NewEncoder(w).Encode(body); err != nil {
		s.logger.ErrorContext(ctx, "health response write failed", "error", err)
	}
}

func (s *HealthServer) setAddr(addr string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.addr = addr
}
