package store

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strings"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"
)

var tablePattern = regexp.MustCompile(`\b(bookmarks|annotations|progress|settings|books)\b`)

type prefixDB struct {
	db     *sql.DB
	prefix string
}

func newPrefixDB(db *sql.DB, prefix string) *prefixDB {
	return &prefixDB{db: db, prefix: prefix}
}

func (p *prefixDB) query(q string) string {
	if p.prefix == "" {
		return q
	}
	return tablePattern.ReplaceAllStringFunc(q, func(name string) string {
		return p.prefix + name
	})
}

func (p *prefixDB) Exec(q string, args ...any) (sql.Result, error) {
	return p.db.ExecContext(context.Background(), p.query(q), args...)
}

func (p *prefixDB) Query(q string, args ...any) (*sql.Rows, error) {
	return p.db.QueryContext(context.Background(), p.query(q), args...)
}

func (p *prefixDB) QueryRow(q string, args ...any) *sql.Row {
	return p.db.QueryRowContext(context.Background(), p.query(q), args...)
}

func (p *prefixDB) Begin() (*prefixTx, error) {
	tx, err := p.db.Begin()
	if err != nil {
		return nil, err
	}
	return &prefixTx{tx: tx, p: p}, nil
}

func (p *prefixDB) Close() error {
	if p.prefix != "" {
		return nil
	}
	return p.db.Close()
}

type prefixTx struct {
	tx *sql.Tx
	p  *prefixDB
}

func (t *prefixTx) Exec(q string, args ...any) (sql.Result, error) {
	return t.tx.ExecContext(context.Background(), t.p.query(q), args...)
}

func (t *prefixTx) Query(q string, args ...any) (*sql.Rows, error) {
	return t.tx.QueryContext(context.Background(), t.p.query(q), args...)
}

func (t *prefixTx) QueryRow(q string, args ...any) *sql.Row {
	return t.tx.QueryRowContext(context.Background(), t.p.query(q), args...)
}

func (t *prefixTx) Commit() error   { return t.tx.Commit() }
func (t *prefixTx) Rollback() error { return t.tx.Rollback() }

func parseDSN(connStr string) (string, error) {
	u, err := url.Parse(connStr)
	if err != nil {
		return "", fmt.Errorf("parse mysql url: %w", err)
	}
	if u.Scheme != "mysql" && u.Scheme != "mariadb" {
		return "", fmt.Errorf("unsupported mysql scheme %q", u.Scheme)
	}
	host := u.Host
	if host == "" {
		host = "localhost:3306"
	} else if _, _, err := net.SplitHostPort(host); err != nil {
		h := strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
		host = net.JoinHostPort(h, "3306")
	}
	dbName := strings.TrimPrefix(u.Path, "/")
	if dbName == "" {
		return "", fmt.Errorf("mysql database name missing")
	}
	cfg, err := mysqldriver.ParseDSN(fmt.Sprintf("u:p@tcp(%s)/%s?%s", host, dbName, u.Query().Encode()))
	if err != nil {
		return "", fmt.Errorf("parse mysql options: %w", err)
	}
	cfg.User = ""
	cfg.Passwd = ""
	if u.User != nil {
		cfg.User = u.User.Username()
		if pass, ok := u.User.Password(); ok {
			cfg.Passwd = pass
		}
	}
	cfg.Net = "tcp"
	cfg.Addr = host
	cfg.DBName = dbName
	cfg.ParseTime = true
	cfg.Loc = time.UTC
	cfg.MultiStatements = false
	return cfg.FormatDSN(), nil
}

func OpenRaw(connStr string) (*sql.DB, error) {
	dsn, err := parseDSN(connStr)
	if err != nil {
		return nil, err
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, err
	}
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func EnsureUserSchema(raw *sql.DB, prefix string) error {
	if prefix == "" {
		return fmt.Errorf("user schema prefix required")
	}
	p := newPrefixDB(raw, prefix)
	statements := []string{
		`create table if not exists books (
			id bigint not null auto_increment primary key,
			book_key varchar(512) not null,
			title varchar(512) not null default '',
			author varchar(512) not null default '',
			authors json null,
			series varchar(512) not null default '',
			series_index double null,
			publisher varchar(512) not null default '',
			language varchar(64) not null default '',
			description mediumtext null,
			isbn varchar(128) not null default '',
			published_at varchar(64) not null default '',
			tags json null,
			rating tinyint null,
			meta_extracted tinyint not null default 0,
			filename varchar(512) not null default '',
			cover longblob null,
			cover_mime varchar(100) not null default '',
			size_bytes bigint not null default 0,
			mtime bigint not null default 0,
			created_at datetime(6) not null,
			updated_at datetime(6) not null,
			unique key idx_books_book_key (book_key)
		) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_unicode_ci`,
		`create table if not exists progress (
			book_key varchar(512) not null primary key,
			cfi text not null,
			percentage double not null default 0,
			chapter varchar(512) not null default '',
			page varchar(64) not null default '',
			updated_at datetime(6) not null
		) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_unicode_ci`,
		`create table if not exists bookmarks (
			id varchar(64) not null primary key,
			book_key varchar(512) not null,
			cfi text not null,
			percentage double not null default 0,
			label varchar(512) not null default '',
			created_at datetime(6) not null,
			key idx_bookmarks_book_key (book_key)
		) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_unicode_ci`,
		`create table if not exists annotations (
			id varchar(64) not null primary key,
			book_key varchar(512) not null,
			cfi text not null,
			text text not null,
			note text not null,
			color varchar(32) not null default 'yellow',
			created_at datetime(6) not null,
			updated_at datetime(6) not null,
			key idx_annotations_book_key (book_key)
		) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_unicode_ci`,
		"create table if not exists settings (`key` varchar(191) not null primary key, val json) engine=InnoDB default charset=utf8mb4 collate=utf8mb4_unicode_ci",
	}
	for _, stmt := range statements {
		if _, err := p.Exec(stmt); err != nil {
			return err
		}
	}
	extra := []struct{ name, ddl string }{
		{"authors", "json null"},
		{"series", "varchar(512) not null default ''"},
		{"series_index", "double null"},
		{"publisher", "varchar(512) not null default ''"},
		{"language", "varchar(64) not null default ''"},
		{"description", "mediumtext null"},
		{"isbn", "varchar(128) not null default ''"},
		{"published_at", "varchar(64) not null default ''"},
		{"tags", "json null"},
		{"rating", "tinyint null"},
		{"meta_extracted", "tinyint not null default 0"},
	}
	for _, col := range extra {
		var n int
		if err := raw.QueryRow(
			`select count(*) from information_schema.columns where table_schema = database() and table_name = ? and column_name = ?`,
			prefix+"books", col.name,
		).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			continue
		}
		if _, err := raw.Exec("alter table `" + prefix + "books` add column `" + col.name + "` " + col.ddl); err != nil {
			return err
		}
	}
	return nil
}
