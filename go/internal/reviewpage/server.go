package reviewpage

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"html"
	"net"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

// TokenHeader carries the session's token on every request that writes.
const TokenHeader = "X-Relatex-Token"

// maxBody bounds an answer's size.
const maxBody = 1 << 20

// Server serves one session's page on a loopback address: it refuses another host or origin (a page
// elsewhere cannot drive it through the browser), and a write without the token the page carries.
type Server struct {
	session *Session
	token   string
	port    string
}

// NewServer makes the server of a session for the port it listens on.
func NewServer(session *Session, port int) (*Server, error) {
	token := make([]byte, 16)
	if _, err := rand.Read(token); err != nil {
		return nil, err
	}
	return &Server{session: session, token: hex.EncodeToString(token), port: strconv.Itoa(port)}, nil
}

// Listen opens a loopback listener: 127.0.0.1 and the port (0 picks a free one).
func Listen(port int) (net.Listener, error) {
	return net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
}

// Handler is the server's routes behind the host, origin and token guards.
func (s *Server) Handler() http.Handler {
	routes := http.NewServeMux()
	routes.HandleFunc("GET /{$}", s.page)
	routes.HandleFunc("GET /state", s.state)
	routes.HandleFunc("GET /img/{index}", s.image)
	routes.HandleFunc("POST /answer", s.answer)
	routes.HandleFunc("POST /bulk", s.bulk)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if reason := s.refusal(r); reason != "" {
			http.Error(w, reason, http.StatusForbidden)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Frame-Options", "DENY")
		routes.ServeHTTP(w, r)
	})
}

// refusal is why a request is refused, "" when it may proceed: a host that is not this loopback
// address (DNS rebinding), an origin of another page, a write without the token.
func (s *Server) refusal(r *http.Request) string {
	allowed := []string{"127.0.0.1:" + s.port, "localhost:" + s.port}
	if !slices.Contains(allowed, r.Host) {
		return "this page answers only on 127.0.0.1:" + s.port
	}
	if origin := r.Header.Get("Origin"); origin != "" && !slices.Contains([]string{"http://" + allowed[0], "http://" + allowed[1]}, origin) {
		return "requests from another page are refused"
	}
	if r.Method != http.MethodGet && r.Header.Get(TokenHeader) != s.token {
		return "a write needs the page's token"
	}
	return ""
}

func (s *Server) page(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src 'self'")
	_, _ = w.Write([]byte(strings.Replace(pageHTML, "{{TOKEN}}", html.EscapeString(s.token), 1)))
}

// stateView is what the page renders: the header and the queue.
type stateView struct {
	Status Status  `json:"status"`
	Cards  []*Card `json:"cards"`
}

func (s *Server) state(w http.ResponseWriter, _ *http.Request) {
	s.session.mu.Lock()
	view := stateView{Status: s.session.status(), Cards: s.session.queue()}
	body, err := json.Marshal(view)
	s.session.mu.Unlock()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(body)
}

func (s *Server) image(w http.ResponseWriter, r *http.Request) {
	index, err := strconv.Atoi(r.PathValue("index"))
	if err != nil || index < 0 || index >= len(s.session.images) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
	image := s.session.images[index]
	data, err := os.ReadFile(image.path)
	sum := sha256.Sum256(data)
	if err != nil || hex.EncodeToString(sum[:]) != image.digest {
		http.Error(w, "Picture changed. Restart the review.", http.StatusConflict)
		return
	}
	http.ServeContent(w, r, image.path, time.Time{}, bytes.NewReader(data))
}

func (s *Server) answer(w http.ResponseWriter, r *http.Request) {
	var answer Answer
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&answer); err != nil {
		http.Error(w, "an answer is JSON: "+err.Error(), http.StatusBadRequest)
		return
	}
	if err := s.session.Apply(answer); err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	s.state(w, r)
}

func (s *Server) bulk(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Kind string `json:"kind"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&request); err != nil || !slices.Contains(s.session.poolNames(), request.Kind) {
		http.Error(w, errors.New("a bulk accept names one of the page's sample pools").Error(), http.StatusBadRequest)
		return
	}
	if _, err := s.session.Bulk(request.Kind); err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	s.state(w, r)
}
