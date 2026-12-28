package store

import (
	"database/sql"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"
)

type dialect string

const (
	dialectMySQL    dialect = "mysql"
	dialectPostgres dialect = "postgres"
	dialectSQLite   dialect = "sqlite"
)

func (d dialect) placeholders(q string) string {
	if d != dialectPostgres {
		return q
	}
	var b strings.Builder
	b.Grow(len(q) + 8)
	n := 0
	inQuote := false
	for i := 0; i < len(q); i++ {
		c := q[i]
		if inQuote {
			b.WriteByte(c)
			if c == '\'' {
				if i+1 < len(q) && q[i+1] == '\'' {
					b.WriteByte('\'')
					i++
				} else {
					inQuote = false
				}
			}
			continue
		}
		if c == '\'' {
			inQuote = true
			b.WriteByte(c)
			continue
		}
		if c == '?' {
			n++
			b.WriteByte('$')
			b.WriteString(strconv.Itoa(n))
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

func (d dialect) bindArgs(args []any) []any {
	if d != dialectSQLite {
		return args
	}
	changed := false
	for _, a := range args {
		if _, ok := a.(time.Time); ok {
			changed = true
			break
		}
	}
	if !changed {
		return args
	}
	out := make([]any, len(args))
	for i, a := range args {
		if t, ok := a.(time.Time); ok {
			out[i] = t.UTC().UnixMicro()
			continue
		}
		out[i] = a
	}
	return out
}

func (d dialect) quoteIdent(name string) string {
	if d == dialectMySQL {
		return "`" + name + "`"
	}
	return `"` + name + `"`
}

func (d dialect) insertIgnore(table string, cols []string) string {
	values := "(" + strings.TrimSuffix(strings.Repeat("?, ", len(cols)), ", ") + ")"
	base := "insert into " + table + " (" + strings.Join(cols, ", ") + ") values " + values
	switch d {
	case dialectMySQL:
		return "insert ignore into " + table + " (" + strings.Join(cols, ", ") + ") values " + values
	case dialectSQLite:
		return "insert or ignore into " + table + " (" + strings.Join(cols, ", ") + ") values " + values
	default:
		return base + " on conflict do nothing"
	}
}

func (d dialect) upsert(table string, cols, conflict, update []string) string {
	values := "(" + strings.TrimSuffix(strings.Repeat("?, ", len(cols)), ", ") + ")"
	base := "insert into " + table + " (" + strings.Join(cols, ", ") + ") values " + values
	if d == dialectMySQL {
		sets := make([]string, 0, len(update))
		for _, col := range update {
			sets = append(sets, col+" = values("+col+")")
		}
		return base + " on duplicate key update " + strings.Join(sets, ", ")
	}
	sets := make([]string, 0, len(update))
	for _, col := range update {
		sets = append(sets, col+" = excluded."+col)
	}
	return base + " on conflict (" + strings.Join(conflict, ", ") + ") do update set " + strings.Join(sets, ", ")
}

func openDB(connStr string) (*sql.DB, dialect, error) {
	raw := strings.TrimSpace(connStr)
	if raw == "" {
		return nil, "", fmt.Errorf("database url required")
	}
	if strings.HasPrefix(raw, "file:") {
		db, err := openSQLite(raw, false)
		return db, dialectSQLite, err
	}
	scheme := raw
	if i := strings.Index(scheme, ":"); i >= 0 {
		scheme = scheme[:i]
	} else {
		scheme = ""
	}
	switch strings.ToLower(scheme) {
	case "mysql", "mariadb":
		dsn, err := parseDSN(raw)
		if err != nil {
			return nil, "", err
		}
		db, err := openPinged("mysql", dsn)
		return db, dialectMySQL, err
	case "postgres", "postgresql":
		db, err := openPinged("pgx", raw)
		return db, dialectPostgres, err
	case "sqlite", "sqlite3":
		path := strings.TrimPrefix(raw, scheme+":")
		path = strings.TrimPrefix(path, "//")
		if path == "" {
			return nil, "", fmt.Errorf("sqlite database path missing")
		}
		db, err := openSQLite(path, path == ":memory:")
		return db, dialectSQLite, err
	default:
		if scheme == "" {
			return nil, "", fmt.Errorf("parse database url: missing scheme in %q", raw)
		}
		return nil, "", fmt.Errorf("unsupported database scheme %q (use mysql://, postgres:// or sqlite://)", scheme)
	}
}

func openPinged(driverName, dsn string) (*sql.DB, error) {
	db, err := sql.Open(driverName, dsn)
	if err != nil {
		return nil, err
	}
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func openSQLite(target string, memory bool) (*sql.DB, error) {
	if memory {
		return openPinged("sqlite", "file::memory:?cache=shared&_pragma=busy_timeout(5000)")
	}
	if !strings.HasPrefix(target, "file:") {
		if dir := filepath.Dir(target); dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o750); err != nil {
				return nil, fmt.Errorf("create sqlite directory: %w", err)
			}
		}
		target = "file:" + target
	}
	sep := "?"
	if strings.Contains(target, "?") {
		sep = "&"
	}
	dsn := target + sep + "_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_txlock=immediate"
	return openPinged("sqlite", dsn)
}

func parseDSN(connStr string) (string, error) {
	u, err := url.Parse(connStr)
	if err != nil {
		return "", fmt.Errorf("parse mysql url: %w", err)
	}
	if strings.ToLower(u.Scheme) != "mysql" && strings.ToLower(u.Scheme) != "mariadb" {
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

type dbTime struct {
	time.Time
}

func (t *dbTime) Scan(src any) error {
	switch v := src.(type) {
	case time.Time:
		t.Time = v.UTC()
	case int64:
		t.Time = time.UnixMicro(v).UTC()
	case string:
		return t.parse(v)
	case []byte:
		return t.parse(string(v))
	default:
		return fmt.Errorf("unsupported time value %T", src)
	}
	return nil
}

func (t *dbTime) parse(s string) error {
	s = strings.TrimSpace(s)
	for _, layout := range []string{
		time.RFC3339Nano,
		"2006-01-02 15:04:05.999999999-07:00",
		"2006-01-02 15:04:05.999999999",
		"2006-01-02 15:04:05",
	} {
		if v, err := time.Parse(layout, s); err == nil {
			t.Time = v.UTC()
			return nil
		}
	}
	return fmt.Errorf("unsupported time format %q", s)
}

type dbNullTime struct {
	Time  time.Time
	Valid bool
}

func (t *dbNullTime) Scan(src any) error {
	if src == nil {
		t.Valid = false
		return nil
	}
	var v dbTime
	if err := v.Scan(src); err != nil {
		return err
	}
	t.Time = v.Time
	t.Valid = true
	return nil
}
