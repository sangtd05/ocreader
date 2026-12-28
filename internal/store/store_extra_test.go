package store

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func eachBackend(t *testing.T, fn func(t *testing.T, dsn string)) {
	t.Helper()
	for _, tc := range testDSN(t) {
		t.Run(tc.name, func(t *testing.T) {
			fn(t, tc.dsn)
		})
	}
}

func openMulti(t *testing.T, dsn string) *Multi {
	t.Helper()
	multi, err := NewMulti(dsn)
	if err != nil {
		t.Fatalf("NewMulti: %v", err)
	}
	t.Cleanup(func() { multi.Close() })
	return multi
}

func uniqueUser(prefix string) string {
	return prefix + "-" + time.Now().Format("150405.000000000")
}

func userPrefix(key string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(key)))
	return "u_" + hex.EncodeToString(sum[:8]) + "_"
}

func TestStoreDSNHandling(t *testing.T) {
	if _, err := NewMulti(""); err == nil {
		t.Fatal("expected error for empty dsn")
	}
	if _, err := NewMulti("redis://localhost/0"); err == nil || !strings.Contains(err.Error(), "unsupported database scheme") {
		t.Fatalf("unexpected unsupported scheme result: %v", err)
	}
	if _, err := NewMulti("sqlite://"); err == nil || !strings.Contains(err.Error(), "path missing") {
		t.Fatalf("unexpected sqlite empty path result: %v", err)
	}
	if _, err := NewMulti("mysql://user:pass@localhost"); err == nil || !strings.Contains(err.Error(), "database name missing") {
		t.Fatalf("unexpected mysql missing db result: %v", err)
	}
	if _, err := NewMulti("sqlite:///proc/ocreader-nope/x.db"); err == nil {
		t.Fatal("expected error for unwritable sqlite path")
	}

	dir := t.TempDir()
	path := filepath.Join(dir, "deep", "nested", "ocreader.db")
	multi := openMulti(t, "sqlite://"+path)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("sqlite file not created: %v", err)
	}
	var mode string
	if err := multi.raw.QueryRow("pragma journal_mode").Scan(&mode); err != nil {
		t.Fatalf("journal_mode: %v", err)
	}
	if strings.ToLower(mode) != "wal" {
		t.Fatalf("expected wal journal mode, got %q", mode)
	}
	var busy int
	if err := multi.raw.QueryRow("pragma busy_timeout").Scan(&busy); err != nil {
		t.Fatalf("busy_timeout: %v", err)
	}
	if busy != 5000 {
		t.Fatalf("expected busy_timeout 5000, got %d", busy)
	}

	mem := openMulti(t, "sqlite://:memory:")
	st, err := mem.ForUser(uniqueUser("mem"))
	if err != nil {
		t.Fatalf("memory ForUser: %v", err)
	}
	if _, err := st.SyncBooks([]BookInput{{Key: "m1", Filename: "m.epub", Size: 1, Mtime: 1}}); err != nil {
		t.Fatalf("memory SyncBooks: %v", err)
	}
}

func TestStoreMetadataValidation(t *testing.T) {
	eachBackend(t, func(t *testing.T, dsn string) {
		multi := openMulti(t, dsn)
		st, err := multi.ForUser(uniqueUser("meta"))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := st.SyncBooks([]BookInput{{Key: "k1", Filename: "f.epub", Size: 5, Mtime: 10}}); err != nil {
			t.Fatal(err)
		}

		if _, _, err := st.UpdateMetadata(MetaUpdate{Key: "  "}); err == nil {
			t.Fatal("expected error for empty key")
		}
		badRating := json.RawMessage(`"abc"`)
		if _, _, err := st.UpdateMetadata(MetaUpdate{Key: "k1", Rating: badRating}); err == nil {
			t.Fatal("expected error for invalid rating")
		}
		badCover := "not-a-data-url"
		if _, _, err := st.UpdateMetadata(MetaUpdate{Key: "k1", Cover: &badCover}); err == nil {
			t.Fatal("expected error for invalid cover")
		}
		notImage := "data:text/plain;base64,QUJD"
		if _, _, err := st.UpdateMetadata(MetaUpdate{Key: "k1", Cover: &notImage}); err == nil {
			t.Fatal("expected error for non-image cover")
		}
		brokenB64 := "data:image/png;base64,!!!"
		if _, _, err := st.UpdateMetadata(MetaUpdate{Key: "k1", Cover: &brokenB64}); err == nil {
			t.Fatal("expected error for invalid cover base64")
		}

		nullRating := json.RawMessage(`null`)
		book, found, err := st.UpdateMetadata(MetaUpdate{Key: "k1", Rating: nullRating})
		if err != nil || !found || book.Rating != nil {
			t.Fatalf("null rating mismatch: book=%+v found=%v err=%v", book, found, err)
		}
		zeroRating := json.RawMessage(`0`)
		book, _, err = st.UpdateMetadata(MetaUpdate{Key: "k1", Rating: zeroRating})
		if err != nil || book.Rating != nil {
			t.Fatalf("zero rating mismatch: book=%+v err=%v", book, err)
		}
		highRating := json.RawMessage(`9`)
		book, _, err = st.UpdateMetadata(MetaUpdate{Key: "k1", Rating: highRating})
		if err != nil || book.Rating == nil || *book.Rating != 5 {
			t.Fatalf("clamped rating mismatch: book=%+v err=%v", book, err)
		}

		zeroIdx := 0.0
		book, _, err = st.UpdateMetadata(MetaUpdate{Key: "k1", SeriesIndex: &zeroIdx})
		if err != nil || book.SeriesIndex != nil {
			t.Fatalf("zero series index mismatch: book=%+v err=%v", book, err)
		}
		negIdx := -1.0
		book, _, err = st.UpdateMetadata(MetaUpdate{Key: "k1", SeriesIndex: &negIdx})
		if err != nil || book.SeriesIndex != nil {
			t.Fatalf("negative series index mismatch: book=%+v err=%v", book, err)
		}
		validIdx := 3.25
		book, _, err = st.UpdateMetadata(MetaUpdate{Key: "k1", SeriesIndex: &validIdx})
		if err != nil || book.SeriesIndex == nil || *book.SeriesIndex != validIdx {
			t.Fatalf("series index mismatch: book=%+v err=%v", book, err)
		}

		singleAuthor := "Only One"
		multiAuthors := []string{"First", "Second"}
		book, _, err = st.UpdateMetadata(MetaUpdate{Key: "k1", Author: &singleAuthor, Authors: &multiAuthors})
		if err != nil {
			t.Fatalf("author+authors update: %v", err)
		}
		if book.Author != "First, Second" || len(book.Authors) != 2 {
			t.Fatalf("authors should win over author: %+v", book)
		}

		longTitle := strings.Repeat("x", 600)
		book, _, err = st.UpdateMetadata(MetaUpdate{Key: "k1", Title: &longTitle})
		if err != nil || len(book.Title) != 512 {
			t.Fatalf("title truncation mismatch: len=%d err=%v", len(book.Title), err)
		}

		missing, found, err := st.UpdateMetadata(MetaUpdate{Key: "nope", Rating: highRating})
		if err != nil || found || missing != nil {
			t.Fatalf("missing key result: book=%v found=%v err=%v", missing, found, err)
		}

		books, err := st.ListBooks()
		if err != nil {
			t.Fatal(err)
		}
		if len(books) != 1 || books[0].HasCover {
			t.Fatalf("invalid covers should not persist: %+v", books)
		}
	})
}

func TestStoreUnicodeAndTags(t *testing.T) {
	eachBackend(t, func(t *testing.T, dsn string) {
		multi := openMulti(t, dsn)
		user := uniqueUser("unicode")
		st, err := multi.ForUser(user)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := st.SyncBooks([]BookInput{{Key: "u1", Filename: "Truyện.epub", Size: 9, Mtime: 9}}); err != nil {
			t.Fatal(err)
		}
		title := "Truyện Kiều – Nguyễn Du 📚"
		authors := []string{"Nguyễn Du", "Nguyễn Du", " Hồ Xuân Hương "}
		tags := []string{"Trinh thám", "trinh thám", "中文", "", "  "}
		desc := strings.TrimSpace(strings.Repeat("Đoạn văn tiếng Việt có dấu. ", 800))
		book, _, err := st.UpdateMetadata(MetaUpdate{
			Key: "u1", Title: &title, Authors: &authors, Tags: &tags, Description: &desc,
		})
		if err != nil {
			t.Fatal(err)
		}
		if book.Title != title || len(book.Authors) != 2 || book.Description != desc {
			t.Fatalf("unicode book mismatch: title_ok=%v authors=%d desc_len=%d want_desc_len=%d",
				book.Title == title, len(book.Authors), len(book.Description), len(desc))
		}
		expectedTags := []string{"Trinh thám", "中文"}
		if len(book.Tags) != len(expectedTags) {
			t.Fatalf("tags mismatch: %+v", book.Tags)
		}
		for i := range expectedTags {
			if book.Tags[i] != expectedTags[i] {
				t.Fatalf("tag %d mismatch: %+v", i, book.Tags)
			}
		}

		settings := map[string]json.RawMessage{
			"giao diện": json.RawMessage(`"sáng"`),
			"ngôn ngữ":  json.RawMessage(`"vi"`),
		}
		if err := st.UpdateSettings(settings); err != nil {
			t.Fatal(err)
		}
		got, err := st.GetSettings()
		if err != nil {
			t.Fatal(err)
		}
		if string(got["giao diện"]) != `"sáng"` || string(got["ngôn ngữ"]) != `"vi"` {
			t.Fatalf("unicode settings mismatch: %v", got)
		}

		reopened := openMulti(t, dsn)
		st2, err := reopened.ForUser(user)
		if err != nil {
			t.Fatal(err)
		}
		books, err := st2.ListBooks()
		if err != nil {
			t.Fatal(err)
		}
		if len(books) != 1 || books[0].Title != title || books[0].Description != desc || len(books[0].Tags) != 2 {
			t.Fatalf("unicode book after reopen mismatch: %+v", books)
		}
	})
}

func TestStoreMultiUserIsolation(t *testing.T) {
	eachBackend(t, func(t *testing.T, dsn string) {
		multi := openMulti(t, dsn)
		userA := uniqueUser("alice")
		userB := uniqueUser("bob")
		a, err := multi.ForUser(userA)
		if err != nil {
			t.Fatal(err)
		}
		b, err := multi.ForUser(userB)
		if err != nil {
			t.Fatal(err)
		}
		if a == b {
			t.Fatal("different users must get different stores")
		}
		if _, err := a.SyncBooks([]BookInput{{Key: "shared", Filename: "a.epub", Size: 1, Mtime: 1}}); err != nil {
			t.Fatal(err)
		}
		if _, err := b.SyncBooks([]BookInput{{Key: "shared", Filename: "b.epub", Size: 2, Mtime: 2}}); err != nil {
			t.Fatal(err)
		}
		titleA := "Book A"
		titleB := "Book B"
		if _, _, err := a.UpdateMetadata(MetaUpdate{Key: "shared", Title: &titleA}); err != nil {
			t.Fatal(err)
		}
		if _, _, err := b.UpdateMetadata(MetaUpdate{Key: "shared", Title: &titleB}); err != nil {
			t.Fatal(err)
		}
		if err := a.UpdateSettings(map[string]json.RawMessage{"theme": json.RawMessage(`"a"`)}); err != nil {
			t.Fatal(err)
		}
		if err := b.UpdateSettings(map[string]json.RawMessage{"theme": json.RawMessage(`"b"`)}); err != nil {
			t.Fatal(err)
		}

		booksA, err := a.ListBooks()
		if err != nil {
			t.Fatal(err)
		}
		booksB, err := b.ListBooks()
		if err != nil {
			t.Fatal(err)
		}
		if len(booksA) != 1 || booksA[0].Title != titleA || booksA[0].Progress != 0 {
			t.Fatalf("user A books mismatch: %+v", booksA)
		}
		if len(booksB) != 1 || booksB[0].Title != titleB || booksB[0].Progress != 0 {
			t.Fatalf("user B books mismatch: %+v", booksB)
		}
		setA, err := a.GetSettings()
		if err != nil {
			t.Fatal(err)
		}
		setB, err := b.GetSettings()
		if err != nil {
			t.Fatal(err)
		}
		if string(setA["theme"]) != `"a"` || string(setB["theme"]) != `"b"` {
			t.Fatalf("settings leak: a=%v b=%v", setA, setB)
		}

		for _, user := range []string{userA, userB} {
			var n int
			if err := multi.users.QueryRow("select count(*) from ocreader_users where user_key = ?", user).Scan(&n); err != nil {
				t.Fatalf("count users: %v", err)
			}
			if n != 1 {
				t.Fatalf("expected 1 user row for %s, got %d", user, n)
			}
		}
		for _, user := range []string{userA, userB} {
			table := userPrefix(user) + "books"
			if _, err := multi.raw.Exec("select count(*) from " + table); err != nil {
				t.Fatalf("expected table %s: %v", table, err)
			}
		}
	})
}

func TestStoreSyncCascadeAndDuplicates(t *testing.T) {
	eachBackend(t, func(t *testing.T, dsn string) {
		multi := openMulti(t, dsn)
		st, err := multi.ForUser(uniqueUser("sync"))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := st.SyncBooks([]BookInput{
			{Key: "a", Filename: "a.epub", Size: 1, Mtime: 1},
			{Key: "b", Filename: "b.epub", Size: 2, Mtime: 2},
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := st.SaveProgress("b", 0.5, "cfi", "ch", "pg"); err != nil {
			t.Fatal(err)
		}
		mark, err := st.AddBookmark("b", "cfi", "label", 0.5)
		if err != nil {
			t.Fatal(err)
		}
		ann, err := st.AddAnnotation("b", "cfi", "text", "note", "blue")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := st.SyncBooks([]BookInput{{Key: "a", Filename: "a2.epub", Size: 3, Mtime: 3}}); err != nil {
			t.Fatal(err)
		}
		for _, table := range []string{"books", "progress", "bookmarks", "annotations"} {
			var n int
			if err := st.db.QueryRow("select count(*) from "+table+" where book_key = ?", "b").Scan(&n); err != nil {
				t.Fatalf("count %s: %v", table, err)
			}
			if n != 0 {
				t.Fatalf("expected no rows for b in %s, got %d", table, n)
			}
		}
		_ = mark
		_ = ann

		if _, err := st.SyncBooks([]BookInput{
			{Key: "dup", Filename: "first.epub", Size: 1, Mtime: 1},
			{Key: "dup", Filename: "second.epub", Size: 2, Mtime: 2},
		}); err != nil {
			t.Fatalf("duplicate keys sync: %v", err)
		}
		books, err := st.ListBooks()
		if err != nil {
			t.Fatal(err)
		}
		if len(books) != 1 || books[0].Key != "dup" || books[0].Filename != "second.epub" {
			t.Fatalf("duplicate key result mismatch: %+v", books)
		}

		if _, err := st.SyncBooks([]BookInput{}); err != nil {
			t.Fatalf("empty sync: %v", err)
		}
		books, err = st.ListBooks()
		if err != nil {
			t.Fatal(err)
		}
		if len(books) != 0 {
			t.Fatalf("expected empty library, got %+v", books)
		}
	})
}

func TestStoreLegacySchemaMigration(t *testing.T) {
	eachBackend(t, func(t *testing.T, dsn string) {
		multi := openMulti(t, dsn)
		d := multi.d
		user := uniqueUser("legacy")
		st, err := multi.ForUser(user)
		if err != nil {
			t.Fatal(err)
		}
		prefix := userPrefix(user)

		if _, err := multi.raw.Exec("drop table " + prefix + "books"); err != nil {
			t.Fatalf("drop books: %v", err)
		}
		cover := "longblob"
		ts := "datetime(6)"
		id := "bigint not null auto_increment primary key"
		suffix := ""
		switch d {
		case dialectPostgres:
			cover, ts, id = "bytea", "timestamptz", "bigint generated by default as identity primary key"
			suffix = ""
		case dialectSQLite:
			cover, ts, id = "blob", "integer", "integer primary key autoincrement"
			suffix = ""
		default:
			suffix = " engine=InnoDB default charset=utf8mb4 collate=utf8mb4_unicode_ci"
		}
		ddl := fmt.Sprintf(`create table %sbooks (
			id %s,
			book_key varchar(512) not null,
			title varchar(512) not null default '',
			author varchar(512) not null default '',
			filename varchar(512) not null default '',
			cover %s null,
			cover_mime varchar(100) not null default '',
			size_bytes bigint not null default 0,
			mtime bigint not null default 0,
			created_at %s not null,
			updated_at %s not null
		)%s`, prefix, id, cover, ts, ts, suffix)
		if _, err := multi.raw.Exec(ddl); err != nil {
			t.Fatalf("create legacy books: %v", err)
		}
		legacy := newPrefixDB(multi.raw, prefix, d)
		now := time.Now().UTC()
		if _, err := legacy.Exec(
			"insert into books (book_key, title, author, filename, size_bytes, mtime, created_at, updated_at) values (?, ?, ?, ?, ?, ?, ?, ?)",
			"old1", "Legacy Book", "Old Author", "old.epub", 42, 43, now, now,
		); err != nil {
			t.Fatalf("insert legacy row: %v", err)
		}

		if err := EnsureUserSchema(multi.raw, d, prefix); err != nil {
			t.Fatalf("EnsureUserSchema migration: %v", err)
		}
		if err := EnsureUserSchema(multi.raw, d, prefix); err != nil {
			t.Fatalf("EnsureUserSchema idempotent: %v", err)
		}

		books, err := st.ListBooks()
		if err != nil {
			t.Fatalf("ListBooks after migration: %v", err)
		}
		if len(books) != 1 || books[0].Key != "old1" || books[0].Title != "Legacy Book" || books[0].Author != "Old Author" {
			t.Fatalf("legacy row mismatch: %+v", books)
		}
		newTitle := "Migrated"
		tags := []string{"migrated"}
		rating := json.RawMessage(`3`)
		book, found, err := st.UpdateMetadata(MetaUpdate{Key: "old1", Title: &newTitle, Tags: &tags, Rating: rating})
		if err != nil || !found {
			t.Fatalf("update after migration: book=%+v found=%v err=%v", book, found, err)
		}
		if book.Title != newTitle || len(book.Tags) != 1 || book.Rating == nil || *book.Rating != 3 {
			t.Fatalf("post-migration metadata mismatch: %+v", book)
		}
		if _, err := st.SyncBooks([]BookInput{
			{Key: "old1", Filename: "old2.epub", Size: 44, Mtime: 45},
			{Key: "new1", Filename: "new.epub", Size: 46, Mtime: 47},
		}); err != nil {
			t.Fatalf("sync after migration: %v", err)
		}
	})
}

func TestStoreConcurrentAccess(t *testing.T) {
	eachBackend(t, func(t *testing.T, dsn string) {
		multi := openMulti(t, dsn)
		st, err := multi.ForUser(uniqueUser("conc"))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := st.SyncBooks([]BookInput{{Key: "c1", Filename: "c.epub", Size: 1, Mtime: 1}}); err != nil {
			t.Fatal(err)
		}
		const workers = 6
		const iterations = 12
		errs := make(chan error, workers*iterations*4)
		var wg sync.WaitGroup
		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func(w int) {
				defer wg.Done()
				for i := 0; i < iterations; i++ {
					if _, err := st.SaveProgress("c1", float64(i)/float64(iterations), fmt.Sprintf("cfi-%d-%d", w, i), "ch", "1"); err != nil {
						errs <- fmt.Errorf("worker %d progress: %w", w, err)
						return
					}
					mark, err := st.AddBookmark("c1", "cfi", "m", 0.1)
					if err != nil {
						errs <- fmt.Errorf("worker %d bookmark add: %w", w, err)
						return
					}
					if err := st.DeleteBookmark(mark.ID); err != nil {
						errs <- fmt.Errorf("worker %d bookmark del: %w", w, err)
						return
					}
					if _, err := st.ListBooks(); err != nil {
						errs <- fmt.Errorf("worker %d list: %w", w, err)
						return
					}
					if _, err := st.GetReader("c1"); err != nil {
						errs <- fmt.Errorf("worker %d reader: %w", w, err)
						return
					}
				}
			}(w)
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			t.Error(err)
		}
		if t.Failed() {
			return
		}
		state, err := st.GetReader("c1")
		if err != nil {
			t.Fatal(err)
		}
		if state.Progress == nil {
			t.Fatal("expected progress after concurrent writes")
		}
		if len(state.Bookmarks) != 0 {
			t.Fatalf("expected all bookmarks deleted, got %d", len(state.Bookmarks))
		}
	})
}

func TestStoreSQLiteTwoInstances(t *testing.T) {
	path := filepath.Join(t.TempDir(), "shared.db")
	first := openMulti(t, "sqlite://"+path)
	second := openMulti(t, "sqlite://"+path)
	user := uniqueUser("shared")
	a, err := first.ForUser(user)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.SyncBooks([]BookInput{{Key: "s1", Filename: "s.epub", Size: 1, Mtime: 1}}); err != nil {
		t.Fatal(err)
	}
	b, err := second.ForUser(user)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 40)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			store := a
			if i == 1 {
				store = b
			}
			for j := 0; j < 15; j++ {
				if _, err := store.SaveProgress("s1", 0.1, fmt.Sprintf("c%d-%d", i, j), "ch", "1"); err != nil {
					errs <- err
					return
				}
				if _, err := store.AddAnnotation("s1", "cfi", "text", "note", "yellow"); err != nil {
					errs <- err
					return
				}
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("combined sqlite write: %v", err)
	}
	state, err := b.GetReader("s1")
	if err != nil {
		t.Fatal(err)
	}
	if state.Progress == nil || len(state.Annotations) != 30 {
		t.Fatalf("unexpected combined state: progress=%+v annotations=%d", state.Progress, len(state.Annotations))
	}
}

func TestStoreEmptyAndUnknownRecords(t *testing.T) {
	eachBackend(t, func(t *testing.T, dsn string) {
		multi := openMulti(t, dsn)
		st, err := multi.ForUser(uniqueUser("empty"))
		if err != nil {
			t.Fatal(err)
		}
		state, err := st.GetReader("missing")
		if err != nil {
			t.Fatal(err)
		}
		if state.Progress != nil || state.Bookmarks == nil || state.Annotations == nil ||
			len(state.Bookmarks) != 0 || len(state.Annotations) != 0 {
			t.Fatalf("unexpected empty reader state: %+v", state)
		}
		settings, err := st.GetSettings()
		if err != nil {
			t.Fatal(err)
		}
		if len(settings) != 0 {
			t.Fatalf("expected empty settings, got %v", settings)
		}
		if err := st.DeleteBook("missing"); err != nil {
			t.Fatalf("delete unknown book: %v", err)
		}
		if err := st.DeleteBookmark("missing"); err != nil {
			t.Fatalf("delete unknown bookmark: %v", err)
		}
		if err := st.DeleteAnnotation("missing"); err != nil {
			t.Fatalf("delete unknown annotation: %v", err)
		}
		if _, err := st.SyncBooks([]BookInput{{Key: "n1", Filename: "n.epub", Size: 1, Mtime: 1}}); err != nil {
			t.Fatal(err)
		}
		books, err := st.ListBooks()
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := st.GetCover(books[0].ID); !errors.Is(err, sql.ErrNoRows) {
			t.Fatalf("expected ErrNoRows for missing cover, got %v", err)
		}
		if err := st.UpdateSettings(map[string]json.RawMessage{"bad": json.RawMessage(`{`)}); err == nil {
			t.Fatal("expected error for invalid settings json")
		}
		if err := st.UpdateSettings(map[string]json.RawMessage{"ok": json.RawMessage(`true`)}); err != nil {
			t.Fatal(err)
		}
		got, err := st.GetSettings()
		if err != nil {
			t.Fatal(err)
		}
		if string(got["ok"]) != "true" {
			t.Fatalf("settings mismatch: %v", got)
		}
		if _, err := st.SaveProgress("", 0.5, "cfi", "ch", "1"); err == nil {
			t.Fatal("expected error for empty progress key")
		}
	})
}
