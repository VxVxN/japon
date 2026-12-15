package web

import (
	"log"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

// upgrader configures the HTTP -> websocket upgrade. CheckOrigin allows any
// origin: this is a local learning tool, not a multi-tenant service.
var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 4096,
	CheckOrigin:     func(*http.Request) bool { return true },
}

// wsConn adapts a gorilla/websocket connection to the conn interface used by
// Session. All writes go through a single writer goroutine fed by sendCh so
// concurrent flow output never interleaves into partial frames.
type wsConn struct {
	c      *websocket.Conn
	sendCh chan wsMessage
	close  func() error
}

const (
	writeWait    = 10 * time.Second
	pongWait     = 60 * time.Second
	pingInterval = 30 * time.Second
)

func newWSConn(c *websocket.Conn) *wsConn {
	w := &wsConn{c: c, sendCh: make(chan wsMessage, 64), close: c.Close}
	go w.writeLoop()
	return w
}

func (w *wsConn) read() (wsMessage, bool) {
	var m wsMessage
	if err := w.c.ReadJSON(&m); err != nil {
		return wsMessage{}, false
	}
	return m, true
}

func (w *wsConn) send(m wsMessage) error {
	select {
	case w.sendCh <- m:
		return nil
	default:
		// The browser stopped reading; drop the frame instead of blocking
		// the session goroutine forever.
		return websocket.ErrCloseSent
	}
}

func (w *wsConn) closeWrite() error { return w.close() }

func (w *wsConn) writeLoop() {
	ticker := time.NewTicker(pingInterval)
	defer func() {
		ticker.Stop()
		_ = w.c.Close()
	}()
	for {
		select {
		case msg, ok := <-w.sendCh:
			if !ok {
				return
			}
			_ = w.c.SetWriteDeadline(time.Now().Add(writeWait))
			if err := w.c.WriteJSON(msg); err != nil {
				return
			}
		case <-ticker.C:
			_ = w.c.SetWriteDeadline(time.Now().Add(writeWait))
			if err := w.c.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

// Server is the web front-end of the application. Create it with NewServer
// and stop it with Shutdown.
type Server struct {
	mux    *http.ServeMux
	hub    *hub
	shut   sync.Once
	server atomic.Pointer[http.Server]
}

// NewServer builds the HTTP handler tree: the page itself at "/" (served
// from the embedded static assets) and the live session at "/ws".
func NewServer() *Server {
	s := &Server{hub: newHub()}
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleIndex)
	mux.Handle("/static/", StaticHandler("/static/"))
	// Some browsers request /favicon.ico by default even when the page
	// declares an SVG icon; answer with the embedded favicon.
	mux.HandleFunc("/favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, Static(), "favicon.svg")
	})
	mux.HandleFunc("/ws", s.handleWS)
	s.mux = mux
	return s
}

// ServeHTTP lets *Server be passed directly to http.Server / httptest.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	ServeIndex(w, r)
}

func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	c, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("web: upgrade failed: %v", err)
		return
	}
	conn := newWSConn(c)

	// The client keeps a per-tab id in sessionStorage and sends it as the
	// "tab" query parameter, so after a page reload the hub can restore the
	// screen this very tab was on instead of showing the main menu.
	tab := strings.TrimSpace(r.URL.Query().Get("tab"))

	// Keep the connection alive while the session runs; the standard
	// deadline/pong machinery detects dead browsers.
	c.SetReadLimit(4096)
	_ = c.SetReadDeadline(time.Now().Add(pongWait))
	c.SetPongHandler(func(string) error {
		return c.SetReadDeadline(time.Now().Add(pongWait))
	})

	session := NewSession(conn, s.hub, tab)
	go session.Serve()

	// Pump UI actions from the browser into the session until the socket
	// dies or the session terminates.
	for {
		m, ok := conn.read()
		if !ok {
			break
		}
		if m.Type == "action" || m.Type == "restore" {
			if !session.DeliverAction(m) {
				break
			}
		}
		_ = c.SetReadDeadline(time.Now().Add(pongWait))
	}
	session.Close()
}

// Shutdown closes every live session (so their goroutines unwind) and stops
// accepting connections. Safe to call more than once.
func (s *Server) Shutdown() {
	s.shut.Do(func() {
		s.hub.closeAll()
		if srv := s.server.Load(); srv != nil {
			_ = srv.Close()
		}
	})
}

// ListenAndServe starts the server on addr and records it for Shutdown.
// http.ErrServerClosed is returned after Shutdown and is not a failure.
func (s *Server) ListenAndServe(addr string) error {
	srv := &http.Server{Addr: addr, Handler: s}
	s.server.Store(srv)
	err := srv.ListenAndServe()
	s.Shutdown()
	return err
}
