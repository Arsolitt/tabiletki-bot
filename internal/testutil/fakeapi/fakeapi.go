package fakeapi

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mymmrac/telego"
)

const (
	Token = "123456:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

	firstMessageID = 1000
	botID          = 123456
	updateWait     = 100 * time.Millisecond

	methodGetMe                  = "getMe"
	methodSetMyCommands          = "setMyCommands"
	methodSendMessage            = "sendMessage"
	methodEditMessageText        = "editMessageText"
	methodEditMessageReplyMarkup = "editMessageReplyMarkup"
	methodAnswerCallbackQuery    = "answerCallbackQuery"
	methodGetUpdates             = "getUpdates"

	keyChatID    = "chat_id"
	keyText      = "text"
	keyMessageID = "message_id"
	keyOffset    = "offset"

	chatPrivate = "private"

	contentTypeHeader = "Content-Type"
	contentTypeJSON   = "application/json"
	unauthorized      = "Unauthorized"
)

type Call struct {
	Body   map[string]any
	Method string
}

type ScriptedError struct {
	Method      string
	Description string
	Code        int
	RetryAfter  int
}

type Server struct {
	updateSignal  chan struct{}
	httpServer    *httptest.Server
	client        *http.Client
	calls         []Call
	scripted      []ScriptedError
	updates       []telego.Update
	mu            sync.Mutex
	nextMessageID int64
}

type apiResponse struct {
	Result any  `json:"result,omitempty"`
	Ok     bool `json:"ok"`
}

type apiError struct {
	Parameters  *errorParameters `json:"parameters,omitempty"`
	Description string           `json:"description"`
	ErrorCode   int              `json:"error_code"`
	Ok          bool             `json:"ok"`
}

type errorParameters struct {
	RetryAfter int `json:"retry_after"`
}

func New(t *testing.T) *Server {
	t.Helper()

	s := &Server{
		client:        &http.Client{},
		nextMessageID: firstMessageID,
		updateSignal:  make(chan struct{}),
	}
	s.httpServer = httptest.NewServer(http.HandlerFunc(s.handle))
	t.Cleanup(s.httpServer.Close)

	return s
}

func (s *Server) URL() string {
	return s.httpServer.URL
}

func (s *Server) Client() *http.Client {
	return s.client
}

func (s *Server) Bot(t *testing.T) *telego.Bot {
	t.Helper()

	bot, err := telego.NewBot(Token,
		telego.WithAPIServer(s.URL()),
		telego.WithHTTPClient(s.client),
		telego.WithDiscardLogger(),
	)
	if err != nil {
		t.Fatalf("fakeapi: create bot: %v", err)
	}

	return bot
}

func (s *Server) Calls() []Call {
	s.mu.Lock()
	defer s.mu.Unlock()

	return cloneCalls(s.calls)
}

func (s *Server) CallsTo(method string) []Call {
	s.mu.Lock()
	defer s.mu.Unlock()

	matching := slices.DeleteFunc(slices.Clone(s.calls), func(call Call) bool {
		return call.Method != method
	})

	return cloneCalls(matching)
}

func (s *Server) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.calls = nil
	s.scripted = nil
	s.updates = nil
	s.nextMessageID = firstMessageID
	close(s.updateSignal)
	s.updateSignal = make(chan struct{})
}

func (s *Server) FailNext(err ScriptedError) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.scripted = append(s.scripted, err)
}

func (s *Server) PushUpdate(update telego.Update) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.updates = append(s.updates, update)
	close(s.updateSignal)
	s.updateSignal = make(chan struct{})
}

func (s *Server) handle(w http.ResponseWriter, r *http.Request) {
	token, method, found := parsePath(r.URL.Path)
	if !found || token != Token || r.Method != http.MethodPost {
		writeError(w, http.StatusUnauthorized, unauthorized, 0)
		return
	}

	body := readBody(r)
	s.record(method, body)

	if scripted, queued := s.takeScripted(method); queued {
		writeError(w, scripted.Code, scripted.Description, scripted.RetryAfter)
		return
	}

	s.respond(r.Context(), w, method, body)
}

func (s *Server) respond(ctx context.Context, w http.ResponseWriter, method string, body map[string]any) {
	switch method {
	case methodGetMe:
		writeResult(w, botIdentity())
	case methodSetMyCommands:
		writeResult(w, true)
	case methodSendMessage:
		writeResult(w, s.sentMessage(body))
	case methodEditMessageText:
		writeResult(w, editedMessage(body, true))
	case methodEditMessageReplyMarkup:
		writeResult(w, editedMessage(body, false))
	case methodAnswerCallbackQuery:
		writeResult(w, true)
	case methodGetUpdates:
		writeResult(w, s.waitUpdates(ctx, bodyOffset(body)))
	default:
		writeError(w, http.StatusBadRequest, "Bad Request: fake api: unsupported method "+method, 0)
	}
}

func (s *Server) sentMessage(body map[string]any) map[string]any {
	s.mu.Lock()
	messageID := s.nextMessageID
	s.nextMessageID++
	s.mu.Unlock()

	return messagePayload(body, messageID, true)
}

func (s *Server) record(method string, body map[string]any) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.calls = append(s.calls, Call{Method: method, Body: body})
}

func (s *Server) takeScripted(method string) (ScriptedError, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i, scripted := range s.scripted {
		if scripted.Method == method {
			s.scripted = slices.Delete(s.scripted, i, i+1)
			return scripted, true
		}
	}

	return ScriptedError{}, false
}

func (s *Server) waitUpdates(ctx context.Context, offset float64) []telego.Update {
	timer := time.NewTimer(updateWait)
	defer timer.Stop()

	for {
		if updates := s.takeUpdate(offset); len(updates) > 0 {
			return updates
		}

		select {
		case <-ctx.Done():
			return []telego.Update{}
		case <-timer.C:
			return []telego.Update{}
		case <-s.updateChannel():
		}
	}
}

func (s *Server) takeUpdate(offset float64) []telego.Update {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i, update := range s.updates {
		if float64(update.UpdateID) >= offset {
			s.updates = slices.Delete(s.updates, i, i+1)
			return []telego.Update{update}
		}
	}

	return []telego.Update{}
}

func (s *Server) updateChannel() <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.updateSignal
}

func parsePath(path string) (string, string, bool) {
	rest, found := strings.CutPrefix(path, "/bot")
	if !found {
		return "", "", false
	}

	token, method, found := strings.Cut(rest, "/")
	if !found || token == "" || method == "" {
		return "", "", false
	}

	return token, method, true
}

func readBody(r *http.Request) map[string]any {
	body := map[string]any{}
	_ = json.NewDecoder(r.Body).Decode(&body)

	return body
}

func botIdentity() map[string]any {
	return map[string]any{
		"id":         botID,
		"is_bot":     true,
		"first_name": "TabiletkiBot",
		"username":   "tabiletki_test_bot",
	}
}

func messagePayload(body map[string]any, messageID any, withText bool) map[string]any {
	payload := map[string]any{
		keyMessageID: messageID,
		"date":       time.Now().Unix(),
		"chat": map[string]any{
			"id":   body[keyChatID],
			"type": chatPrivate,
		},
	}

	if withText {
		payload[keyText] = bodyText(body)
	}

	return payload
}

func editedMessage(body map[string]any, withText bool) map[string]any {
	return messagePayload(body, body[keyMessageID], withText)
}

func bodyText(body map[string]any) string {
	text, _ := body[keyText].(string)

	return text
}

func bodyOffset(body map[string]any) float64 {
	offset, _ := body[keyOffset].(float64)

	return offset
}

func cloneCalls(calls []Call) []Call {
	cloned := make([]Call, len(calls))
	for i, call := range calls {
		body := make(map[string]any, len(call.Body))
		maps.Copy(body, call.Body)
		cloned[i] = Call{Method: call.Method, Body: body}
	}

	return cloned
}

func writeResult(w http.ResponseWriter, result any) {
	writeJSON(w, http.StatusOK, apiResponse{Ok: true, Result: result})
}

func writeError(w http.ResponseWriter, status int, description string, retryAfter int) {
	payload := apiError{Ok: false, ErrorCode: status, Description: description}
	if retryAfter > 0 {
		payload.Parameters = &errorParameters{RetryAfter: retryAfter}
	}

	writeJSON(w, status, payload)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	data, err := json.Marshal(payload)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	w.Header().Set(contentTypeHeader, contentTypeJSON)
	w.WriteHeader(status)
	_, _ = w.Write(data)
}
