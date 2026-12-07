//go:build e2e

package e2e

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// WSMessage is one frame the worker wrote to the fake API websocket.
type WSMessage struct {
	At        time.Time
	Type      string // "activity-logs", "fetch-status", ...
	Namespace string
	Name      string // fetch-status only
	// For activity-logs frames built by SendMessage these are the Event's Type ("Normal" /
	// "Error") and Message. For forwarded Kubernetes events they are the k8s event fields.
	EventType    string
	EventMessage string
	Data         any
	Raw          string
}

// WSSession is one websocket connection. Every handler opens its own connection on entry and
// closes it on return (connection.WebsocketConn / CloseWebsocketConn), so a closed session is
// a reliable "handler finished" signal.
type WSSession struct {
	ID       int
	Room     string
	OpenedAt time.Time
	ClosedAt time.Time
	Closed   bool
	Messages []WSMessage
}

// HasEvent reports whether an activity-logs frame with exactly this message was sent.
func (s WSSession) HasEvent(msg string) bool {
	for _, m := range s.Messages {
		if m.Type == "activity-logs" && m.EventMessage == msg {
			return true
		}
	}
	return false
}

// ErrorEvents returns activity-logs frames SendMessage marked as Type=Error.
func (s WSSession) ErrorEvents() []string {
	var out []string
	for _, m := range s.Messages {
		if m.Type == "activity-logs" && m.EventType == "Error" {
			out = append(out, m.EventMessage)
		}
	}
	return out
}

// WSRecorder is a stand-in for the 01cloud API's /ws-server endpoint. It also records any
// other HTTP request (API_LOCAL_URL points here as well).
type WSRecorder struct {
	srv    *httptest.Server
	secret string

	mu       sync.Mutex
	sessions []*WSSession
	conns    map[*websocket.Conn]struct{}
	requests []string
	rejected int
}

func NewWSRecorder(secret string) (*WSRecorder, error) {
	if secret == "" {
		return nil, fmt.Errorf("empty API secret")
	}
	r := &WSRecorder{secret: secret, conns: map[*websocket.Conn]struct{}{}}
	mux := http.NewServeMux()
	mux.HandleFunc("/ws-server", r.serveWS)
	mux.HandleFunc("/", func(w http.ResponseWriter, req *http.Request) {
		r.mu.Lock()
		r.requests = append(r.requests, req.Method+" "+req.URL.String())
		r.mu.Unlock()
		w.WriteHeader(http.StatusOK)
	})
	r.srv = httptest.NewServer(mux)
	return r, nil
}

func (r *WSRecorder) WSURL() string   { return "ws" + strings.TrimPrefix(r.srv.URL, "http") }
func (r *WSRecorder) HTTPURL() string { return r.srv.URL }

var upgrader = websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}

func (r *WSRecorder) serveWS(w http.ResponseWriter, req *http.Request) {
	if req.URL.Query().Get("token") != r.secret {
		r.mu.Lock()
		r.rejected++
		r.mu.Unlock()
		http.Error(w, "bad token", http.StatusUnauthorized)
		return
	}
	conn, err := upgrader.Upgrade(w, req, nil)
	if err != nil {
		return
	}
	r.mu.Lock()
	s := &WSSession{ID: len(r.sessions) + 1, Room: req.URL.Query().Get("room"), OpenedAt: time.Now()}
	r.sessions = append(r.sessions, s)
	r.conns[conn] = struct{}{}
	r.mu.Unlock()

	defer func() {
		_ = conn.Close()
		r.mu.Lock()
		s.Closed, s.ClosedAt = true, time.Now()
		delete(r.conns, conn)
		r.mu.Unlock()
	}()
	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		m := parseWSMessage(data)
		r.mu.Lock()
		s.Messages = append(s.Messages, m)
		r.mu.Unlock()
	}
}

func parseWSMessage(data []byte) WSMessage {
	m := WSMessage{At: time.Now(), Raw: string(data)}
	var frame struct {
		Type      string `json:"type"`
		Namespace string `json:"namespace"`
		Name      string `json:"name"`
		Data      any    `json:"data"`
	}
	if err := json.Unmarshal(data, &frame); err != nil {
		return m
	}
	m.Type, m.Namespace, m.Name, m.Data = frame.Type, frame.Namespace, frame.Name, frame.Data
	if d, ok := frame.Data.(map[string]any); ok {
		m.EventType, _ = d["type"].(string)
		m.EventMessage, _ = d["message"].(string)
	}
	return m
}

// Sessions returns copies of all sessions for room opened at or after since.
func (r *WSRecorder) Sessions(room string, since time.Time) []WSSession {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []WSSession
	for _, s := range r.sessions {
		if s.Room != room || s.OpenedAt.Before(since) {
			continue
		}
		c := *s
		c.Messages = append([]WSMessage(nil), s.Messages...)
		out = append(out, c)
	}
	return out
}

// Summary renders sessions for diagnostics.
func (r *WSRecorder) Summary(room string, since time.Time) string {
	var b strings.Builder
	for _, s := range r.Sessions(room, since) {
		fmt.Fprintf(&b, "  session #%d room=%s opened=%s closed=%v\n", s.ID, s.Room, s.OpenedAt.Format("15:04:05.000"), s.Closed)
		for _, m := range s.Messages {
			switch m.Type {
			case "activity-logs":
				fmt.Fprintf(&b, "    %s activity-logs [%s] %s\n", m.At.Format("15:04:05.000"), m.EventType, m.EventMessage)
			case "fetch-status":
				fmt.Fprintf(&b, "    %s fetch-status %s=%v\n", m.At.Format("15:04:05.000"), m.Name, m.Data)
			default:
				fmt.Fprintf(&b, "    %s %s\n", m.At.Format("15:04:05.000"), m.Raw)
			}
		}
	}
	r.mu.Lock()
	fmt.Fprintf(&b, "  rejected ws handshakes: %d; other HTTP requests: %v\n", r.rejected, r.requests)
	r.mu.Unlock()
	return b.String()
}

func (r *WSRecorder) Close() {
	r.mu.Lock()
	for c := range r.conns {
		_ = c.Close()
	}
	r.mu.Unlock()
	r.srv.Close()
}
