package server

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sangtd05/ocreader/internal/store"
)

type Server struct {
	Addr    string
	Base    string
	Multi   *store.Multi
	tickets *ticketStore
}

type ticketEntry struct {
	user    string
	expires time.Time
}

type ticketStore struct {
	mu sync.Mutex
	m  map[string]ticketEntry
}

func newTicketStore() *ticketStore {
	return &ticketStore{m: make(map[string]ticketEntry)}
}

func (t *ticketStore) create(user string) string {
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		now := time.Now().UnixNano()
		for i := range buf {
			buf[i] = byte(now >> (i * 4))
		}
	}
	token := base64.RawURLEncoding.EncodeToString(buf)
	now := time.Now()
	t.mu.Lock()
	for k, v := range t.m {
		if now.After(v.expires) {
			delete(t.m, k)
		}
	}
	t.m[token] = ticketEntry{user: user, expires: now.Add(24 * time.Hour)}
	t.mu.Unlock()
	return token
}

func (t *ticketStore) user(token string) (string, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	entry, ok := t.m[token]
	if !ok || time.Now().After(entry.expires) {
		if ok {
			delete(t.m, token)
		}
		return "", false
	}
	return entry.user, true
}

func New(addr, base string, multi *store.Multi) *Server {
	return &Server{Addr: addr, Base: base, Multi: multi, tickets: newTicketStore()}
}

type storeContextKey struct{}

func (s *Server) attachStore(r *http.Request, userKey string) (*http.Request, error) {
	st, err := s.Multi.ForUser(userKey)
	if err != nil {
		return nil, err
	}
	return r.WithContext(context.WithValue(r.Context(), storeContextKey{}, st)), nil
}

func (s *Server) store(r *http.Request) *store.Store {
	st, _ := r.Context().Value(storeContextKey{}).(*store.Store)
	if st == nil {
		panic("missing user store")
	}
	return st
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func readJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	body, err := io.ReadAll(io.LimitReader(r.Body, 12<<20))
	if err != nil {
		return err
	}
	if len(strings.TrimSpace(string(body))) == 0 {
		return errors.New("empty body")
	}
	return json.Unmarshal(body, dst)
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	wrapUser := func(fn http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			key := strings.TrimSpace(r.Header.Get("X-Remote-User"))
			if key == "" {
				http.Error(w, "missing user", http.StatusUnauthorized)
				return
			}
			req, err := s.attachStore(r, key)
			if err != nil {
				log.Printf("open user store: %s", err)
				http.Error(w, "storage unavailable", http.StatusInternalServerError)
				return
			}
			fn(w, req)
		}
	}
	wrapTicket := func(fn http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			token := strings.TrimSpace(r.Header.Get("X-Reader-Ticket"))
			if token == "" {
				token = strings.TrimSpace(r.URL.Query().Get("ticket"))
			}
			user, ok := s.tickets.user(token)
			if !ok {
				http.Error(w, "invalid or expired reader ticket", http.StatusUnauthorized)
				return
			}
			req, err := s.attachStore(r, user)
			if err != nil {
				log.Printf("open ticket user store: %s", err)
				http.Error(w, "storage unavailable", http.StatusInternalServerError)
				return
			}
			fn(w, req)
		}
	}
	register := func(prefix string, wrap func(http.HandlerFunc) http.HandlerFunc) {
		mux.HandleFunc(prefix+"/api/books", wrap(s.handleBooks))
		mux.HandleFunc(prefix+"/api/books/sync", wrap(s.handleBooksSync))
		mux.HandleFunc(prefix+"/api/books/meta", wrap(s.handleBookMeta))
		mux.HandleFunc(prefix+"/api/books/{id}/cover", wrap(s.handleBookCover))
		mux.HandleFunc(prefix+"/api/reader", wrap(s.handleReader))
		mux.HandleFunc(prefix+"/api/progress", wrap(s.handleProgress))
		mux.HandleFunc(prefix+"/api/bookmarks", wrap(s.handleBookmarks))
		mux.HandleFunc(prefix+"/api/bookmarks/{id}", wrap(s.handleBookmark))
		mux.HandleFunc(prefix+"/api/annotations", wrap(s.handleAnnotations))
		mux.HandleFunc(prefix+"/api/annotations/{id}", wrap(s.handleAnnotation))
		mux.HandleFunc(prefix+"/api/settings", wrap(s.handleSettings))
	}
	register("", wrapUser)
	register("/books-reader", wrapTicket)
	mux.HandleFunc("/api/reader-ticket", wrapUser(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		user := strings.TrimSpace(r.Header.Get("X-Remote-User"))
		ticket := s.tickets.create(user)
		writeJSON(w, http.StatusOK, map[string]any{"ticket": ticket, "expires_in": 86400})
	}))
	base := strings.TrimRight(s.Base, "/")
	if base == "" {
		return mux
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == base || strings.HasPrefix(r.URL.Path, base+"/") {
			r2 := r.Clone(r.Context())
			r2.URL.Path = strings.TrimPrefix(r.URL.Path, base)
			if r2.URL.Path == "" {
				r2.URL.Path = "/"
			}
			mux.ServeHTTP(w, r2)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func (s *Server) handleBooks(w http.ResponseWriter, r *http.Request) {
	st := s.store(r)
	switch r.Method {
	case http.MethodGet:
		books, err := st.ListBooks()
		if err != nil {
			writeError(w, 500, err.Error())
			return
		}
		writeJSON(w, 200, map[string]any{"books": books})
	case http.MethodDelete:
		key := strings.TrimSpace(r.URL.Query().Get("key"))
		if key == "" {
			writeError(w, 400, "key required")
			return
		}
		if err := st.DeleteBook(key); err != nil {
			writeError(w, 500, err.Error())
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleBooksSync(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Books []store.BookInput `json:"books"`
	}
	if err := readJSON(r, &body); err != nil {
		writeError(w, 400, err.Error())
		return
	}
	if len(body.Books) > 5000 {
		writeError(w, 400, "too many books")
		return
	}
	books, err := s.store(r).SyncBooks(body.Books)
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"books": books})
}

func (s *Server) handleBookMeta(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var body store.MetaUpdate
	if err := readJSON(r, &body); err != nil {
		writeError(w, 400, err.Error())
		return
	}
	book, ok, err := s.store(r).UpdateMetadata(body)
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	if !ok {
		writeError(w, 404, "book not found")
		return
	}
	writeJSON(w, 200, map[string]any{"book": book})
}

func (s *Server) handleBookCover(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, 400, "invalid id")
		return
	}
	data, mime, err := s.store(r).GetCover(id)
	if err != nil {
		writeError(w, 404, "cover not found")
		return
	}
	if mime == "" {
		mime = "image/jpeg"
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Cache-Control", "private, max-age=86400")
	w.WriteHeader(200)
	_, _ = w.Write(data)
}

func (s *Server) handleReader(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	key := strings.TrimSpace(r.URL.Query().Get("key"))
	if key == "" {
		writeError(w, 400, "key required")
		return
	}
	state, err := s.store(r).GetReader(key)
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, state)
}

func (s *Server) handleProgress(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Key        string  `json:"key"`
		CFI        string  `json:"cfi"`
		Percentage float64 `json:"percentage"`
		Chapter    string  `json:"chapter"`
		Page       string  `json:"page"`
	}
	if err := readJSON(r, &body); err != nil {
		writeError(w, 400, err.Error())
		return
	}
	if strings.TrimSpace(body.Key) == "" {
		writeError(w, 400, "key required")
		return
	}
	if len(body.Chapter) > 512 {
		body.Chapter = body.Chapter[:512]
	}
	if len(body.Page) > 64 {
		body.Page = body.Page[:64]
	}
	progress, err := s.store(r).SaveProgress(body.Key, body.Percentage, body.CFI, body.Chapter, body.Page)
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"progress": progress})
}

func (s *Server) handleBookmarks(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Key        string  `json:"key"`
		CFI        string  `json:"cfi"`
		Percentage float64 `json:"percentage"`
		Label      string  `json:"label"`
	}
	if err := readJSON(r, &body); err != nil {
		writeError(w, 400, err.Error())
		return
	}
	if strings.TrimSpace(body.Key) == "" || strings.TrimSpace(body.CFI) == "" {
		writeError(w, 400, "key and cfi required")
		return
	}
	if len(body.Label) > 512 {
		body.Label = body.Label[:512]
	}
	bookmark, err := s.store(r).AddBookmark(body.Key, body.CFI, body.Label, body.Percentage)
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"bookmark": bookmark})
}

func (s *Server) handleBookmark(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if err := s.store(r).DeleteBookmark(r.PathValue("id")); err != nil {
		writeError(w, 500, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAnnotations(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Key   string `json:"key"`
		CFI   string `json:"cfi"`
		Text  string `json:"text"`
		Note  string `json:"note"`
		Color string `json:"color"`
	}
	if err := readJSON(r, &body); err != nil {
		writeError(w, 400, err.Error())
		return
	}
	if strings.TrimSpace(body.Key) == "" || strings.TrimSpace(body.CFI) == "" {
		writeError(w, 400, "key and cfi required")
		return
	}
	if len(body.Text) > 10000 {
		body.Text = body.Text[:10000]
	}
	if len(body.Note) > 10000 {
		body.Note = body.Note[:10000]
	}
	a, err := s.store(r).AddAnnotation(body.Key, body.CFI, body.Text, body.Note, body.Color)
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"annotation": a})
}

func (s *Server) handleAnnotation(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	switch r.Method {
	case http.MethodPut:
		var body struct {
			Note  *string `json:"note"`
			Color *string `json:"color"`
		}
		if err := readJSON(r, &body); err != nil {
			writeError(w, 400, err.Error())
			return
		}
		a, err := s.store(r).UpdateAnnotation(id, body.Note, body.Color)
		if err != nil {
			writeError(w, 404, "annotation not found")
			return
		}
		writeJSON(w, 200, map[string]any{"annotation": a})
	case http.MethodDelete:
		if err := s.store(r).DeleteAnnotation(id); err != nil {
			writeError(w, 500, err.Error())
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	st := s.store(r)
	switch r.Method {
	case http.MethodGet:
		settings, err := st.GetSettings()
		if err != nil {
			writeError(w, 500, err.Error())
			return
		}
		writeJSON(w, 200, settings)
	case http.MethodPut:
		var values map[string]json.RawMessage
		if err := readJSON(r, &values); err != nil {
			writeError(w, 400, err.Error())
			return
		}
		if err := st.UpdateSettings(values); err != nil {
			writeError(w, 400, err.Error())
			return
		}
		settings, err := st.GetSettings()
		if err != nil {
			writeError(w, 500, err.Error())
			return
		}
		writeJSON(w, 200, settings)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (s *Server) Start() error {
	srv := &http.Server{
		Addr:              s.Addr,
		Handler:           s.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Printf("ocreader backend listening on %s", s.Addr)
	return srv.ListenAndServe()
}
