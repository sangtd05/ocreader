package store

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"
)

type Multi struct {
	raw    *sql.DB
	users  *prefixDB
	d      dialect
	mu     sync.Mutex
	stores map[string]*Store
}

func NewMulti(connStr string) (*Multi, error) {
	raw, d, err := openDB(connStr)
	if err != nil {
		return nil, err
	}
	users := newPrefixDB(raw, "", d)
	if _, err := users.Exec(userTableStatement(d)); err != nil {
		raw.Close()
		return nil, err
	}
	return &Multi{raw: raw, users: users, d: d, stores: make(map[string]*Store)}, nil
}

func (m *Multi) ForUser(userKey string) (*Store, error) {
	key := strings.TrimSpace(userKey)
	if key == "" {
		return nil, errors.New("empty user key")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if s, ok := m.stores[key]; ok {
		return s, nil
	}
	sum := sha256.Sum256([]byte(key))
	prefix := "u_" + hex.EncodeToString(sum[:8]) + "_"
	cols := []string{"user_key", "prefix", "created_at"}
	if _, err := m.users.Exec(
		m.d.insertIgnore("ocreader_users", cols),
		key, prefix, time.Now().UTC(),
	); err != nil {
		return nil, err
	}
	if err := EnsureUserSchema(m.raw, m.d, prefix); err != nil {
		return nil, err
	}
	s := &Store{db: newPrefixDB(m.raw, prefix, m.d)}
	m.stores[key] = s
	return s, nil
}

func (m *Multi) Close() error {
	return m.raw.Close()
}

type Store struct {
	db *prefixDB
}

type Book struct {
	ID          int64    `json:"id"`
	Key         string   `json:"key"`
	Title       string   `json:"title"`
	Author      string   `json:"author"`
	Authors     []string `json:"authors"`
	Series      string   `json:"series"`
	SeriesIndex *float64 `json:"series_index"`
	Publisher   string   `json:"publisher"`
	Language    string   `json:"language"`
	Description string   `json:"description"`
	ISBN        string   `json:"isbn"`
	PublishedAt string   `json:"published_at"`
	Tags        []string `json:"tags"`
	Rating      *int     `json:"rating"`
	Extracted   bool     `json:"extracted"`
	Filename    string   `json:"filename"`
	HasCover    bool     `json:"has_cover"`
	SizeBytes   int64    `json:"size_bytes"`
	Mtime       int64    `json:"mtime"`
	Progress    float64  `json:"progress"`
	Chapter     string   `json:"chapter"`
	CFI         string   `json:"cfi"`
	UpdatedAt   int64    `json:"updated_at"`
}

type BookInput struct {
	Key      string `json:"key"`
	Filename string `json:"filename"`
	Size     int64  `json:"size"`
	Mtime    int64  `json:"mtime"`
}

type Progress struct {
	CFI        string  `json:"cfi"`
	Percentage float64 `json:"percentage"`
	Chapter    string  `json:"chapter"`
	Page       string  `json:"page"`
	UpdatedAt  int64   `json:"updated_at"`
}

type Bookmark struct {
	ID         string  `json:"id"`
	Key        string  `json:"key"`
	CFI        string  `json:"cfi"`
	Percentage float64 `json:"percentage"`
	Label      string  `json:"label"`
	CreatedAt  int64   `json:"created_at"`
}

type Annotation struct {
	ID        string `json:"id"`
	Key       string `json:"key"`
	CFI       string `json:"cfi"`
	Text      string `json:"text"`
	Note      string `json:"note"`
	Color     string `json:"color"`
	CreatedAt int64  `json:"created_at"`
	UpdatedAt int64  `json:"updated_at"`
}

type ReaderState struct {
	Progress    *Progress    `json:"progress"`
	Bookmarks   []Bookmark   `json:"bookmarks"`
	Annotations []Annotation `json:"annotations"`
}

type MetaUpdate struct {
	Key         string          `json:"key"`
	Title       *string         `json:"title"`
	Author      *string         `json:"author"`
	Authors     *[]string       `json:"authors"`
	Series      *string         `json:"series"`
	SeriesIndex *float64        `json:"series_index"`
	Publisher   *string         `json:"publisher"`
	Language    *string         `json:"language"`
	Description *string         `json:"description"`
	ISBN        *string         `json:"isbn"`
	PublishedAt *string         `json:"published_at"`
	Tags        *[]string       `json:"tags"`
	Rating      json.RawMessage `json:"rating"`
	Cover       *string         `json:"cover"`
}

func newID() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		now := time.Now().UnixNano()
		for i := range buf {
			buf[i] = byte(now >> (i * 4))
		}
	}
	return hex.EncodeToString(buf)
}

func parseJSONStrings(raw sql.NullString) []string {
	if !raw.Valid || strings.TrimSpace(raw.String) == "" {
		return []string{}
	}
	var out []string
	if err := json.Unmarshal([]byte(raw.String), &out); err != nil {
		return []string{}
	}
	if out == nil {
		return []string{}
	}
	return out
}

func cleanStrings(in []string, maxItems, maxLen int) []string {
	out := make([]string, 0, len(in))
	seen := map[string]struct{}{}
	for _, v := range in {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		if len(v) > maxLen {
			v = v[:maxLen]
		}
		key := strings.ToLower(v)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, v)
		if len(out) >= maxItems {
			break
		}
	}
	return out
}

func (s *Store) ListBooks() ([]Book, error) {
	rows, err := s.db.Query(`
		select b.id, b.book_key, b.title, b.author, b.authors, b.series, b.series_index,
			b.publisher, b.language, b.description, b.isbn, b.published_at, b.tags, b.rating,
			b.meta_extracted, b.filename,
			case when b.cover is not null and length(b.cover) > 0 then 1 else 0 end,
			b.size_bytes, b.mtime, b.updated_at, p.updated_at,
			coalesce(p.percentage, 0), coalesce(p.chapter, ''), coalesce(p.cfi, '')
		from books b
		left join progress p on p.book_key = b.book_key
		order by lower(b.title), b.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	books := make([]Book, 0)
	for rows.Next() {
		var b Book
		var authorsRaw, tagsRaw sql.NullString
		var series, publisher, language, description, isbn, publishedAt sql.NullString
		var seriesIndex sql.NullFloat64
		var rating sql.NullInt64
		var has int
		var updated dbTime
		var progressUpdated dbNullTime
		if err := rows.Scan(&b.ID, &b.Key, &b.Title, &b.Author, &authorsRaw, &series, &seriesIndex,
			&publisher, &language, &description, &isbn, &publishedAt, &tagsRaw, &rating,
			&b.Extracted, &b.Filename, &has, &b.SizeBytes, &b.Mtime, &updated, &progressUpdated,
			&b.Progress, &b.Chapter, &b.CFI); err != nil {
			return nil, err
		}
		b.Authors = parseJSONStrings(authorsRaw)
		if len(b.Authors) == 0 && strings.TrimSpace(b.Author) != "" {
			b.Authors = []string{strings.TrimSpace(b.Author)}
		}
		b.Author = strings.Join(b.Authors, ", ")
		if series.Valid {
			b.Series = series.String
		}
		if seriesIndex.Valid && seriesIndex.Float64 > 0 {
			v := seriesIndex.Float64
			b.SeriesIndex = &v
		}
		if publisher.Valid {
			b.Publisher = publisher.String
		}
		if language.Valid {
			b.Language = language.String
		}
		if description.Valid {
			b.Description = description.String
		}
		if isbn.Valid {
			b.ISBN = isbn.String
		}
		if publishedAt.Valid {
			b.PublishedAt = publishedAt.String
		}
		b.Tags = parseJSONStrings(tagsRaw)
		if rating.Valid {
			v := int(rating.Int64)
			b.Rating = &v
		}
		b.HasCover = has > 0
		updatedAt := updated.Time
		if progressUpdated.Valid && progressUpdated.Time.After(updatedAt) {
			updatedAt = progressUpdated.Time
		}
		b.UpdatedAt = updatedAt.Unix()
		books = append(books, b)
	}
	return books, rows.Err()
}

func (s *Store) SyncBooks(inputs []BookInput) ([]Book, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	now := time.Now().UTC()
	known := make(map[string]struct{}, len(inputs))
	upsert := s.db.d.upsert(
		"books",
		[]string{"book_key", "filename", "size_bytes", "mtime", "created_at", "updated_at"},
		[]string{"book_key"},
		[]string{"filename", "size_bytes", "mtime", "updated_at"},
	)
	for _, in := range inputs {
		key := strings.TrimSpace(in.Key)
		if key == "" {
			continue
		}
		known[key] = struct{}{}
		filename := strings.TrimSpace(in.Filename)
		if len(filename) > 512 {
			filename = filename[:512]
		}
		if _, err := tx.Exec(upsert, key, filename, in.Size, in.Mtime, now, now); err != nil {
			return nil, err
		}
	}
	rows, err := tx.Query(`select book_key from books`)
	if err != nil {
		return nil, err
	}
	var existing []string
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			rows.Close()
			return nil, err
		}
		existing = append(existing, key)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, key := range existing {
		if _, ok := known[key]; ok {
			continue
		}
		for _, table := range []string{"books", "progress", "bookmarks", "annotations"} {
			if _, err := tx.Exec("delete from "+table+" where book_key = ?", key); err != nil {
				return nil, err
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.ListBooks()
}

func parseDataURL(raw string) ([]byte, string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, "", nil
	}
	if !strings.HasPrefix(raw, "data:") {
		return nil, "", errors.New("invalid cover data url")
	}
	idx := strings.Index(raw, "base64,")
	if idx < 0 {
		return nil, "", errors.New("invalid cover encoding")
	}
	mime := strings.TrimPrefix(raw[:idx], "data:")
	if semi := strings.Index(mime, ";"); semi >= 0 {
		mime = mime[:semi]
	}
	if !strings.HasPrefix(mime, "image/") {
		return nil, "", errors.New("cover must be an image")
	}
	data, err := base64.StdEncoding.DecodeString(raw[idx+len("base64,"):])
	if err != nil {
		return nil, "", errors.New("invalid cover encoding")
	}
	if len(data) > 8<<20 {
		return nil, "", errors.New("cover too large")
	}
	return data, mime, nil
}

func (s *Store) UpdateMetadata(upd MetaUpdate) (*Book, bool, error) {
	key := strings.TrimSpace(upd.Key)
	if key == "" {
		return nil, false, errors.New("key required")
	}
	now := time.Now().UTC()
	sets := []string{"updated_at = ?", "meta_extracted = 1"}
	args := []any{now}
	if upd.Title != nil {
		title := strings.TrimSpace(*upd.Title)
		if len(title) > 512 {
			title = title[:512]
		}
		sets = append(sets, "title = ?")
		args = append(args, title)
	}
	if upd.Author != nil && upd.Authors == nil {
		author := strings.TrimSpace(*upd.Author)
		if len(author) > 512 {
			author = author[:512]
		}
		sets = append(sets, "author = ?")
		args = append(args, author)
	}
	if upd.Authors != nil {
		authors := cleanStrings(*upd.Authors, 20, 256)
		raw, _ := json.Marshal(authors)
		sets = append(sets, "authors = ?", "author = ?")
		args = append(args, string(raw), strings.Join(authors, ", "))
	}
	if upd.Series != nil {
		v := strings.TrimSpace(*upd.Series)
		if len(v) > 512 {
			v = v[:512]
		}
		sets = append(sets, "series = ?")
		args = append(args, v)
	}
	if upd.SeriesIndex != nil {
		v := *upd.SeriesIndex
		if v > 0 && v < 100000 {
			sets = append(sets, "series_index = ?")
			args = append(args, v)
		} else {
			sets = append(sets, "series_index = NULL")
		}
	}
	if upd.Publisher != nil {
		v := strings.TrimSpace(*upd.Publisher)
		if len(v) > 512 {
			v = v[:512]
		}
		sets = append(sets, "publisher = ?")
		args = append(args, v)
	}
	if upd.Language != nil {
		v := strings.TrimSpace(*upd.Language)
		if len(v) > 64 {
			v = v[:64]
		}
		sets = append(sets, "language = ?")
		args = append(args, v)
	}
	if upd.Description != nil {
		v := strings.TrimSpace(*upd.Description)
		if len(v) > 200000 {
			v = v[:200000]
		}
		sets = append(sets, "description = ?")
		args = append(args, v)
	}
	if upd.ISBN != nil {
		v := strings.TrimSpace(*upd.ISBN)
		if len(v) > 128 {
			v = v[:128]
		}
		sets = append(sets, "isbn = ?")
		args = append(args, v)
	}
	if upd.PublishedAt != nil {
		v := strings.TrimSpace(*upd.PublishedAt)
		if len(v) > 64 {
			v = v[:64]
		}
		sets = append(sets, "published_at = ?")
		args = append(args, v)
	}
	if upd.Tags != nil {
		tags := cleanStrings(*upd.Tags, 50, 128)
		raw, _ := json.Marshal(tags)
		sets = append(sets, "tags = ?")
		args = append(args, string(raw))
	}
	if len(upd.Rating) > 0 {
		trimmed := strings.TrimSpace(string(upd.Rating))
		if trimmed == "null" || trimmed == "" {
			sets = append(sets, "rating = NULL")
		} else {
			var n int
			if err := json.Unmarshal(upd.Rating, &n); err != nil {
				return nil, false, errors.New("invalid rating")
			}
			if n <= 0 {
				sets = append(sets, "rating = NULL")
			} else {
				if n > 5 {
					n = 5
				}
				sets = append(sets, "rating = ?")
				args = append(args, n)
			}
		}
	}
	if upd.Cover != nil {
		cover, mime, err := parseDataURL(*upd.Cover)
		if err != nil {
			return nil, false, err
		}
		sets = append(sets, "cover = ?", "cover_mime = ?")
		args = append(args, cover, mime)
	}
	args = append(args, key)
	if _, err := s.db.Exec("update books set "+strings.Join(sets, ", ")+" where book_key = ?", args...); err != nil {
		return nil, false, err
	}
	books, err := s.ListBooks()
	if err != nil {
		return nil, false, err
	}
	for i := range books {
		if books[i].Key == key {
			return &books[i], true, nil
		}
	}
	return nil, false, nil
}

func (s *Store) GetCover(id int64) ([]byte, string, error) {
	var data []byte
	var mime string
	err := s.db.QueryRow(`select cover, cover_mime from books where id = ?`, id).Scan(&data, &mime)
	if err == sql.ErrNoRows || len(data) == 0 {
		return nil, "", sql.ErrNoRows
	}
	return data, mime, err
}

func (s *Store) DeleteBook(key string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, table := range []string{"books", "progress", "bookmarks", "annotations"} {
		if _, err := tx.Exec("delete from "+table+" where book_key = ?", key); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) GetReader(key string) (*ReaderState, error) {
	state := &ReaderState{Bookmarks: make([]Bookmark, 0), Annotations: make([]Annotation, 0)}
	var p Progress
	var updated dbTime
	err := s.db.QueryRow(`select cfi, percentage, chapter, page, updated_at from progress where book_key = ?`, key).
		Scan(&p.CFI, &p.Percentage, &p.Chapter, &p.Page, &updated)
	if err == nil {
		p.UpdatedAt = updated.Unix()
		state.Progress = &p
	} else if err != sql.ErrNoRows {
		return nil, err
	}
	rows, err := s.db.Query(`select id, book_key, cfi, percentage, label, created_at from bookmarks where book_key = ? order by created_at desc`, key)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var b Bookmark
		var created dbTime
		if err := rows.Scan(&b.ID, &b.Key, &b.CFI, &b.Percentage, &b.Label, &created); err != nil {
			rows.Close()
			return nil, err
		}
		b.CreatedAt = created.Unix()
		state.Bookmarks = append(state.Bookmarks, b)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows, err = s.db.Query(`select id, book_key, cfi, text, note, color, created_at, updated_at from annotations where book_key = ? order by created_at desc`, key)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var a Annotation
		var created, updatedAt dbTime
		if err := rows.Scan(&a.ID, &a.Key, &a.CFI, &a.Text, &a.Note, &a.Color, &created, &updatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		a.CreatedAt = created.Unix()
		a.UpdatedAt = updatedAt.Unix()
		state.Annotations = append(state.Annotations, a)
	}
	rows.Close()
	return state, rows.Err()
}

func (s *Store) SaveProgress(key string, percent float64, cfi, chapter, page string) (*Progress, error) {
	if strings.TrimSpace(key) == "" {
		return nil, errors.New("key required")
	}
	if percent < 0 {
		percent = 0
	}
	if percent > 1 {
		percent = 1
	}
	now := time.Now().UTC()
	if _, err := s.db.Exec(
		s.db.d.upsert(
			"progress",
			[]string{"book_key", "cfi", "percentage", "chapter", "page", "updated_at"},
			[]string{"book_key"},
			[]string{"cfi", "percentage", "chapter", "page", "updated_at"},
		),
		key, cfi, percent, chapter, page, now,
	); err != nil {
		return nil, err
	}
	return &Progress{CFI: cfi, Percentage: percent, Chapter: chapter, Page: page, UpdatedAt: now.Unix()}, nil
}

func (s *Store) AddBookmark(key, cfi, label string, percent float64) (*Bookmark, error) {
	id := newID()
	now := time.Now().UTC()
	if percent < 0 {
		percent = 0
	}
	if percent > 1 {
		percent = 1
	}
	_, err := s.db.Exec(`insert into bookmarks (id, book_key, cfi, percentage, label, created_at) values (?, ?, ?, ?, ?, ?)`, id, key, cfi, percent, label, now)
	if err != nil {
		return nil, err
	}
	return &Bookmark{ID: id, Key: key, CFI: cfi, Percentage: percent, Label: label, CreatedAt: now.Unix()}, nil
}

func (s *Store) DeleteBookmark(id string) error {
	_, err := s.db.Exec(`delete from bookmarks where id = ?`, id)
	return err
}

func (s *Store) AddAnnotation(key, cfi, text, note, color string) (*Annotation, error) {
	id := newID()
	now := time.Now().UTC()
	if color == "" {
		color = "yellow"
	}
	_, err := s.db.Exec(`insert into annotations (id, book_key, cfi, text, note, color, created_at, updated_at) values (?, ?, ?, ?, ?, ?, ?, ?)`, id, key, cfi, text, note, color, now, now)
	if err != nil {
		return nil, err
	}
	return &Annotation{ID: id, Key: key, CFI: cfi, Text: text, Note: note, Color: color, CreatedAt: now.Unix(), UpdatedAt: now.Unix()}, nil
}

func (s *Store) UpdateAnnotation(id string, note, color *string) (*Annotation, error) {
	var a Annotation
	var created, updated dbTime
	err := s.db.QueryRow(`select id, book_key, cfi, text, note, color, created_at, updated_at from annotations where id = ?`, id).
		Scan(&a.ID, &a.Key, &a.CFI, &a.Text, &a.Note, &a.Color, &created, &updated)
	if err != nil {
		return nil, err
	}
	if note != nil {
		a.Note = *note
	}
	if color != nil && *color != "" {
		a.Color = *color
	}
	now := time.Now().UTC()
	if _, err := s.db.Exec(`update annotations set note = ?, color = ?, updated_at = ? where id = ?`, a.Note, a.Color, now, id); err != nil {
		return nil, err
	}
	a.CreatedAt = created.Unix()
	a.UpdatedAt = now.Unix()
	return &a, nil
}

func (s *Store) DeleteAnnotation(id string) error {
	_, err := s.db.Exec(`delete from annotations where id = ?`, id)
	return err
}

func (s *Store) GetSettings() (map[string]json.RawMessage, error) {
	out := make(map[string]json.RawMessage)
	rows, err := s.db.Query("select " + s.db.d.quoteIdent("key") + ", val from settings")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var key string
		var raw []byte
		if err := rows.Scan(&key, &raw); err != nil {
			return nil, err
		}
		if json.Valid(raw) {
			out[key] = append(json.RawMessage(nil), raw...)
		}
	}
	return out, rows.Err()
}

func (s *Store) UpdateSettings(values map[string]json.RawMessage) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt := s.db.d.upsert(
		"settings",
		[]string{s.db.d.quoteIdent("key"), "val"},
		[]string{s.db.d.quoteIdent("key")},
		[]string{"val"},
	)
	for key, raw := range values {
		if !json.Valid(raw) {
			return errors.New("invalid json for " + key)
		}
		if _, err := tx.Exec(stmt, key, string(raw)); err != nil {
			return err
		}
	}
	return tx.Commit()
}
