package ops_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Arsolitt/tabiletki_bot/internal/ops"
)

const (
	testMaxTickAge     = 30 * time.Second
	testRequestTimeout = 5 * time.Second
	testBindWait       = 2 * time.Second
	listenZero         = "127.0.0.1:0"
	listenByName       = "localhost:0"
)

type healthBody struct {
	Status string `json:"status"`
	Reason string `json:"reason"`
}

func TestNewLoggerWritesJSONRecords(t *testing.T) {
	var buf bytes.Buffer

	logger, err := ops.NewLogger(&buf, "DEBUG")
	if err != nil {
		t.Fatalf("NewLogger: %v", err)
	}

	logger.Debug("debug record")
	logger.Info("info record", "attempt", 1)

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("got %d records, want 2: %q", len(lines), buf.String())
	}

	for i, want := range []string{"debug record", "info record"} {
		record := map[string]any{}
		if err := json.Unmarshal([]byte(lines[i]), &record); err != nil {
			t.Fatalf("record %d is not JSON: %v", i, err)
		}

		if record["msg"] != want {
			t.Fatalf("record %d msg = %v, want %q", i, record["msg"], want)
		}
	}
}

func TestNewLoggerFiltersBelowLevel(t *testing.T) {
	var buf bytes.Buffer

	logger, err := ops.NewLogger(&buf, "WaRn")
	if err != nil {
		t.Fatalf("NewLogger: %v", err)
	}

	logger.Info("hidden record")
	logger.Warn("visible record")

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 1 {
		t.Fatalf("got %d records, want 1: %q", len(lines), buf.String())
	}

	if !strings.Contains(lines[0], "visible record") {
		t.Fatalf("record %q does not carry the warn message", lines[0])
	}
}

func TestNewLoggerRejectsUnknownLevel(t *testing.T) {
	logger, err := ops.NewLogger(io.Discard, "verbose")
	if err == nil {
		t.Fatal("NewLogger accepted an unknown level")
	}

	if logger != nil {
		t.Fatal("NewLogger returned a logger together with an error")
	}
}

func TestNewLoggerAcceptsNilWriter(t *testing.T) {
	logger, err := ops.NewLogger(nil, "info")
	if err != nil {
		t.Fatalf("NewLogger: %v", err)
	}

	if logger == nil {
		t.Fatal("NewLogger returned a nil logger")
	}
}

func TestHealthzHandler(t *testing.T) {
	now := time.Date(2026, time.December, 1, 9, 0, 0, 0, time.UTC)
	dbErr := errors.New("database is down")

	cases := []struct {
		mutate     func(*ops.HealthDeps)
		name       string
		wantReason string
		wantStatus int
	}{
		{name: "healthy", mutate: func(*ops.HealthDeps) {}, wantStatus: http.StatusOK},
		{
			name:       "database down",
			mutate:     func(deps *ops.HealthDeps) { deps.PingDB = func(context.Context) error { return dbErr } },
			wantStatus: http.StatusServiceUnavailable,
			wantReason: "db",
		},
		{
			name:       "tick never ran",
			mutate:     func(deps *ops.HealthDeps) { deps.LastTickAt = func() time.Time { return time.Time{} } },
			wantStatus: http.StatusServiceUnavailable,
			wantReason: "tick",
		},
		{
			name:       "tick is stale",
			mutate:     func(deps *ops.HealthDeps) { deps.LastTickAt = func() time.Time { return now.Add(-time.Hour) } },
			wantStatus: http.StatusServiceUnavailable,
			wantReason: "tick",
		},
		{
			name: "tick at the age limit is fresh",
			mutate: func(deps *ops.HealthDeps) {
				deps.LastTickAt = func() time.Time { return now.Add(-testMaxTickAge) }
			},
			wantStatus: http.StatusOK,
		},
		{
			name:       "tick check disabled",
			mutate:     func(deps *ops.HealthDeps) { deps.LastTickAt = nil },
			wantStatus: http.StatusOK,
		},
		{
			name: "clock defaults to now",
			mutate: func(deps *ops.HealthDeps) {
				deps.Clock = nil
				deps.LastTickAt = time.Now
			},
			wantStatus: http.StatusOK,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			deps := healthyDeps(now)
			tc.mutate(&deps)

			status, body := probe(t, deps, "/healthz")
			if status != tc.wantStatus {
				t.Fatalf("status = %d, want %d", status, tc.wantStatus)
			}

			if body.Reason != tc.wantReason {
				t.Fatalf("reason = %q, want %q", body.Reason, tc.wantReason)
			}

			wantStatusField := "ok"
			if tc.wantStatus != http.StatusOK {
				wantStatusField = "unavailable"
			}

			if body.Status != wantStatusField {
				t.Fatalf("status field = %q, want %q", body.Status, wantStatusField)
			}
		})
	}
}

func TestReadyzHandler(t *testing.T) {
	now := time.Date(2026, time.December, 1, 9, 0, 0, 0, time.UTC)
	dbErr := errors.New("database is down")

	cases := []struct {
		mutate     func(*ops.HealthDeps)
		name       string
		wantReason string
		wantStatus int
	}{
		{name: "ready", mutate: func(*ops.HealthDeps) {}, wantStatus: http.StatusOK},
		{
			name:       "poller not ready",
			mutate:     func(deps *ops.HealthDeps) { deps.PollerReady = func() bool { return false } },
			wantStatus: http.StatusServiceUnavailable,
			wantReason: "poller",
		},
		{
			name:       "poller check disabled",
			mutate:     func(deps *ops.HealthDeps) { deps.PollerReady = nil },
			wantStatus: http.StatusOK,
		},
		{
			name:       "database down",
			mutate:     func(deps *ops.HealthDeps) { deps.PingDB = func(context.Context) error { return dbErr } },
			wantStatus: http.StatusServiceUnavailable,
			wantReason: "db",
		},
		{
			name:       "tick is stale",
			mutate:     func(deps *ops.HealthDeps) { deps.LastTickAt = func() time.Time { return time.Time{} } },
			wantStatus: http.StatusServiceUnavailable,
			wantReason: "tick",
		},
		{
			name: "database failure wins over the poller",
			mutate: func(deps *ops.HealthDeps) {
				deps.PingDB = func(context.Context) error { return dbErr }
				deps.PollerReady = func() bool { return false }
			},
			wantStatus: http.StatusServiceUnavailable,
			wantReason: "db",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			deps := healthyDeps(now)
			tc.mutate(&deps)

			status, body := probe(t, deps, "/readyz")
			if status != tc.wantStatus {
				t.Fatalf("status = %d, want %d", status, tc.wantStatus)
			}

			if body.Reason != tc.wantReason {
				t.Fatalf("reason = %q, want %q", body.Reason, tc.wantReason)
			}
		})
	}
}

func TestHealthHandlerRouting(t *testing.T) {
	now := time.Date(2026, time.December, 1, 9, 0, 0, 0, time.UTC)
	srv := ops.NewHealthServer(listenZero, healthyDeps(now), newTestLogger(t))
	handler := srv.Handler()

	t.Run("unknown path is not found", func(t *testing.T) {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/nope", nil))

		if recorder.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want %d", recorder.Code, http.StatusNotFound)
		}
	})

	t.Run("non GET method is not allowed", func(t *testing.T) {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/readyz", nil))

		if recorder.Code != http.StatusMethodNotAllowed {
			t.Fatalf("status = %d, want %d", recorder.Code, http.StatusMethodNotAllowed)
		}
	})
}

func TestHealthServerRunServesBothPaths(t *testing.T) {
	now := time.Date(2026, time.December, 1, 9, 0, 0, 0, time.UTC)
	srv := ops.NewHealthServer(listenZero, healthyDeps(now), newTestLogger(t))

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)

	go func() {
		done <- srv.Run(ctx)
	}()

	addr := waitForAddr(t, srv)

	defer func() {
		cancel()

		if err := <-done; err != nil {
			t.Errorf("Run: %v", err)
		}
	}()

	for _, path := range []string{"/healthz", "/readyz"} {
		status := getStatus(t, "http://"+addr+path)
		if status != http.StatusOK {
			t.Fatalf("%s status = %d, want %d", path, status, http.StatusOK)
		}
	}
}

func TestHealthServerRunReturnsBindError(t *testing.T) {
	now := time.Date(2026, time.December, 1, 9, 0, 0, 0, time.UTC)
	srv := ops.NewHealthServer(listenZero, healthyDeps(now), newTestLogger(t))

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)

	go func() {
		done <- srv.Run(ctx)
	}()

	addr := waitForAddr(t, srv)

	second := ops.NewHealthServer(addr, healthyDeps(now), newTestLogger(t))

	secondCtx, secondCancel := context.WithTimeout(context.Background(), testRequestTimeout)
	defer secondCancel()

	if err := second.Run(secondCtx); err == nil {
		t.Fatal("second Run on the same address succeeded")
	}

	cancel()

	if err := <-done; err != nil {
		t.Fatalf("first Run: %v", err)
	}
}

func TestHealthServerRunReturnsNilWhenCancelledBeforeBind(t *testing.T) {
	now := time.Date(2026, time.December, 1, 9, 0, 0, 0, time.UTC)
	srv := ops.NewHealthServer(listenByName, healthyDeps(now), newTestLogger(t))

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := srv.Run(ctx); err != nil {
		t.Fatalf("Run: %v", err)
	}
}

func healthyDeps(now time.Time) ops.HealthDeps {
	return ops.HealthDeps{
		PingDB:      func(context.Context) error { return nil },
		LastTickAt:  func() time.Time { return now.Add(-time.Second) },
		PollerReady: func() bool { return true },
		Clock:       func() time.Time { return now },
		MaxTickAge:  testMaxTickAge,
	}
}

func newTestLogger(t *testing.T) *slog.Logger {
	t.Helper()

	logger, err := ops.NewLogger(io.Discard, "error")
	if err != nil {
		t.Fatalf("NewLogger: %v", err)
	}

	return logger
}

func probe(t *testing.T, deps ops.HealthDeps, path string) (int, healthBody) {
	t.Helper()

	srv := ops.NewHealthServer(listenZero, deps, newTestLogger(t))
	recorder := httptest.NewRecorder()
	srv.Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))

	body := healthBody{}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("%s body is not JSON: %v", path, err)
	}

	return recorder.Code, body
}

func waitForAddr(t *testing.T, srv *ops.HealthServer) string {
	t.Helper()

	deadline := time.Now().Add(testBindWait)

	for time.Now().Before(deadline) {
		if addr := srv.Addr(); addr != listenZero {
			return addr
		}

		time.Sleep(time.Millisecond)
	}

	t.Fatalf("health server did not bind within %s", testBindWait)

	return ""
}

func getStatus(t *testing.T, url string) int {
	t.Helper()

	requestCtx, cancel := context.WithTimeout(t.Context(), testRequestTimeout)
	defer cancel()

	request, err := http.NewRequestWithContext(requestCtx, http.MethodGet, url, nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}

	_, _ = io.Copy(io.Discard, response.Body)

	if err := response.Body.Close(); err != nil {
		t.Fatalf("close body: %v", err)
	}

	return response.StatusCode
}
