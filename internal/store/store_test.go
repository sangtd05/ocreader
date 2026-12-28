package store

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testDSN(t *testing.T) []struct {
	name string
	dsn  string
} {
	t.Helper()
	dir := t.TempDir()
	cases := []struct {
		name string
		dsn  string
	}{
		{"sqlite", "sqlite://" + filepath.Join(dir, "nested", "ocreader.db")},
		{"sqlite-file-uri", "file:" + filepath.Join(dir, "fileuri.db")},
	}
	if v := os.Getenv("OCREADER_TEST_POSTGRES"); v != "" {
		cases = append(cases, struct {
			name string
			dsn  string
		}{"postgres", v})
		if strings.HasPrefix(v, "postgres://") {
			cases = append(cases, struct {
				name string
				dsn  string
			}{"postgresql-alias", "postgresql://" + strings.TrimPrefix(v, "postgres://")})
		}
	}
	if v := os.Getenv("OCREADER_TEST_MYSQL"); v != "" {
		cases = append(cases, struct {
			name string
			dsn  string
		}{"mysql", v})
		if strings.HasPrefix(v, "mysql://") {
			cases = append(cases, struct {
				name string
				dsn  string
			}{"mariadb-alias", "mariadb://" + strings.TrimPrefix(v, "mysql://")})
		}
	}
	return cases
}

func TestStoreBackends(t *testing.T) {
	for _, tc := range testDSN(t) {
		t.Run(tc.name, func(t *testing.T) {
			runStoreFlow(t, tc.dsn)
		})
	}
}

func runStoreFlow(t *testing.T, dsn string) {
	multi, err := NewMulti(dsn)
	if err != nil {
		t.Fatalf("NewMulti: %v", err)
	}
	defer multi.Close()

	userKey := "tester-" + time.Now().Format("150405.000000")
	st, err := multi.ForUser(userKey)
	if err != nil {
		t.Fatalf("ForUser: %v", err)
	}
	again, err := multi.ForUser(userKey)
	if err != nil {
		t.Fatalf("ForUser second: %v", err)
	}
	if again != st {
		t.Fatal("ForUser did not cache store")
	}

	cover := base64.StdEncoding.EncodeToString([]byte{0x89, 'P', 'N', 'G'})
	books, err := st.SyncBooks([]BookInput{
		{Key: "b1", Filename: "one.epub", Size: 100, Mtime: 111},
		{Key: "b2", Filename: "two.epub", Size: 200, Mtime: 222},
	})
	if err != nil {
		t.Fatalf("SyncBooks: %v", err)
	}
	if len(books) != 2 {
		t.Fatalf("expected 2 books, got %d", len(books))
	}

	books, err = st.SyncBooks([]BookInput{
		{Key: "b1", Filename: "one-v2.epub", Size: 101, Mtime: 112},
	})
	if err != nil {
		t.Fatalf("SyncBooks trim: %v", err)
	}
	if len(books) != 1 || books[0].Key != "b1" || books[0].Filename != "one-v2.epub" {
		t.Fatalf("unexpected books after trim: %+v", books)
	}

	title := "Sample Title"
	author := "Jane Doe"
	authors := []string{"Jane Doe", "John Roe"}
	series := "Series X"
	index := 2.5
	publisher := "Pub"
	language := "en"
	desc := "A description"
	isbn := "9780000000000"
	published := "2020-01-01"
	tags := []string{"scifi", "classic"}
	rating := json.RawMessage("4")
	coverURL := "data:image/png;base64," + cover

	updated, found, err := st.UpdateMetadata(MetaUpdate{
		Key: "b1", Title: &title, Author: &author, Authors: &authors, Series: &series,
		SeriesIndex: &index, Publisher: &publisher, Language: &language, Description: &desc,
		ISBN: &isbn, PublishedAt: &published, Tags: &tags, Rating: rating, Cover: &coverURL,
	})
	if err != nil {
		t.Fatalf("UpdateMetadata: %v", err)
	}
	if !found || updated == nil {
		t.Fatal("updated book not found")
	}
	if updated.Title != title || updated.Author != "Jane Doe, John Roe" || updated.Series != series ||
		updated.SeriesIndex == nil || *updated.SeriesIndex != index || updated.Publisher != publisher ||
		updated.Language != language || updated.Description != desc || updated.ISBN != isbn ||
		updated.PublishedAt != published || len(updated.Tags) != 2 || updated.Rating == nil ||
		*updated.Rating != 4 || !updated.HasCover || !updated.Extracted {
		t.Fatalf("metadata mismatch: %+v", updated)
	}
	if len(updated.Authors) != 2 || updated.Authors[0] != "Jane Doe" || updated.Authors[1] != "John Roe" {
		t.Fatalf("authors mismatch: %+v", updated.Authors)
	}

	books, err = st.ListBooks()
	if err != nil {
		t.Fatalf("ListBooks: %v", err)
	}
	if len(books) != 1 || books[0].ID != updated.ID {
		t.Fatalf("ListBooks mismatch: %+v", books)
	}

	data, mime, err := st.GetCover(updated.ID)
	if err != nil {
		t.Fatalf("GetCover: %v", err)
	}
	if mime != "image/png" || len(data) != 4 || data[1] != 'P' {
		t.Fatalf("cover mismatch: %q %v", mime, data)
	}

	prog, err := st.SaveProgress("b1", 0.5, "epubcfi(/6/2)", "Chapter 1", "10")
	if err != nil {
		t.Fatalf("SaveProgress: %v", err)
	}
	if prog.Percentage != 0.5 || prog.UpdatedAt == 0 {
		t.Fatalf("progress mismatch: %+v", prog)
	}
	if prog2, err := st.SaveProgress("b1", 0.75, "epubcfi(/6/4)", "Chapter 2", "20"); err != nil || prog2.Percentage != 0.75 {
		t.Fatalf("SaveProgress update: %+v err=%v", prog2, err)
	}

	mark, err := st.AddBookmark("b1", "epubcfi(/6/4!/4)", "mark", 0.75)
	if err != nil {
		t.Fatalf("AddBookmark: %v", err)
	}
	ann, err := st.AddAnnotation("b1", "epubcfi(/6/4!/6)", "highlight text", "note", "")
	if err != nil {
		t.Fatalf("AddAnnotation: %v", err)
	}
	newNote := "edited note"
	newColor := "blue"
	ann2, err := st.UpdateAnnotation(ann.ID, &newNote, &newColor)
	if err != nil {
		t.Fatalf("UpdateAnnotation: %v", err)
	}
	if ann2.Note != newNote || ann2.Color != newColor || ann2.CreatedAt != ann.CreatedAt {
		t.Fatalf("annotation mismatch: %+v", ann2)
	}

	state, err := st.GetReader("b1")
	if err != nil {
		t.Fatalf("GetReader: %v", err)
	}
	if state.Progress == nil || state.Progress.Percentage != 0.75 || state.Progress.Chapter != "Chapter 2" {
		t.Fatalf("reader progress mismatch: %+v", state.Progress)
	}
	if len(state.Bookmarks) != 1 || state.Bookmarks[0].ID != mark.ID || state.Bookmarks[0].CreatedAt == 0 {
		t.Fatalf("reader bookmarks mismatch: %+v", state.Bookmarks)
	}
	if len(state.Annotations) != 1 || state.Annotations[0].Note != newNote {
		t.Fatalf("reader annotations mismatch: %+v", state.Annotations)
	}

	settings := map[string]json.RawMessage{
		"theme":    json.RawMessage(`"dark"`),
		"fontSize": json.RawMessage(`18`),
	}
	if err := st.UpdateSettings(settings); err != nil {
		t.Fatalf("UpdateSettings: %v", err)
	}
	if err := st.UpdateSettings(map[string]json.RawMessage{"theme": json.RawMessage(`"light"`)}); err != nil {
		t.Fatalf("UpdateSettings update: %v", err)
	}
	got, err := st.GetSettings()
	if err != nil {
		t.Fatalf("GetSettings: %v", err)
	}
	if string(got["theme"]) != `"light"` || string(got["fontSize"]) != `18` {
		t.Fatalf("settings mismatch: %v", got)
	}

	if err := multi.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	multi, err = NewMulti(dsn)
	if err != nil {
		t.Fatalf("NewMulti reopen: %v", err)
	}
	defer multi.Close()
	st, err = multi.ForUser(userKey)
	if err != nil {
		t.Fatalf("ForUser reopen: %v", err)
	}
	books, err = st.ListBooks()
	if err != nil {
		t.Fatalf("ListBooks reopen: %v", err)
	}
	if len(books) != 1 || books[0].Title != title || !books[0].HasCover || books[0].Progress != 0.75 {
		t.Fatalf("reopened book mismatch: %+v", books)
	}
	if _, mime, err := st.GetCover(books[0].ID); err != nil || mime != "image/png" {
		t.Fatalf("reopened cover: %v %v", mime, err)
	}
	got, err = st.GetSettings()
	if err != nil {
		t.Fatalf("GetSettings reopen: %v", err)
	}
	if string(got["theme"]) != `"light"` || string(got["fontSize"]) != `18` {
		t.Fatalf("reopened settings mismatch: %v", got)
	}

	if err := st.DeleteBookmark(mark.ID); err != nil {
		t.Fatalf("DeleteBookmark: %v", err)
	}
	if err := st.DeleteAnnotation(ann.ID); err != nil {
		t.Fatalf("DeleteAnnotation: %v", err)
	}
	state, err = st.GetReader("b1")
	if err != nil {
		t.Fatalf("GetReader after delete: %v", err)
	}
	if len(state.Bookmarks) != 0 || len(state.Annotations) != 0 {
		t.Fatalf("expected deleted state, got %+v", state)
	}

	if err := st.DeleteBook("b1"); err != nil {
		t.Fatalf("DeleteBook: %v", err)
	}
	books, err = st.ListBooks()
	if err != nil {
		t.Fatalf("ListBooks after delete: %v", err)
	}
	if len(books) != 0 {
		t.Fatalf("expected no books, got %+v", books)
	}
	state, err = st.GetReader("b1")
	if err != nil {
		t.Fatalf("GetReader after delete book: %v", err)
	}
	if state.Progress != nil {
		t.Fatalf("expected progress removed, got %+v", state.Progress)
	}
}
