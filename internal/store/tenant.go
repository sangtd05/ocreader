package store

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
)

var tablePattern = regexp.MustCompile(`\b(bookmarks|annotations|progress|settings|books)\b`)

type prefixDB struct {
	db     *sql.DB
	prefix string
	d      dialect
}

func newPrefixDB(db *sql.DB, prefix string, d dialect) *prefixDB {
	return &prefixDB{db: db, prefix: prefix, d: d}
}

func (p *prefixDB) query(q string) string {
	q = p.d.placeholders(q)
	if p.prefix == "" {
		return q
	}
	return tablePattern.ReplaceAllStringFunc(q, func(name string) string {
		return p.prefix + name
	})
}

func (p *prefixDB) Exec(q string, args ...any) (sql.Result, error) {
	return p.db.ExecContext(context.Background(), p.query(q), p.d.bindArgs(args)...)
}

func (p *prefixDB) Query(q string, args ...any) (*sql.Rows, error) {
	return p.db.QueryContext(context.Background(), p.query(q), p.d.bindArgs(args)...)
}

func (p *prefixDB) QueryRow(q string, args ...any) *sql.Row {
	return p.db.QueryRowContext(context.Background(), p.query(q), p.d.bindArgs(args)...)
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
	return t.tx.ExecContext(context.Background(), t.p.query(q), t.p.d.bindArgs(args)...)
}

func (t *prefixTx) Query(q string, args ...any) (*sql.Rows, error) {
	return t.tx.QueryContext(context.Background(), t.p.query(q), t.p.d.bindArgs(args)...)
}

func (t *prefixTx) QueryRow(q string, args ...any) *sql.Row {
	return t.tx.QueryRowContext(context.Background(), t.p.query(q), t.p.d.bindArgs(args)...)
}

func (t *prefixTx) Commit() error   { return t.tx.Commit() }
func (t *prefixTx) Rollback() error { return t.tx.Rollback() }

func OpenRaw(connStr string) (*sql.DB, error) {
	raw, _, err := openDB(connStr)
	return raw, err
}

func EnsureUserSchema(raw *sql.DB, d dialect, prefix string) error {
	if prefix == "" {
		return fmt.Errorf("user schema prefix required")
	}
	p := newPrefixDB(raw, prefix, d)
	for _, stmt := range schemaStatements(d, prefix) {
		if _, err := p.Exec(stmt); err != nil {
			return err
		}
	}
	return ensureColumns(p, d, prefix+"books")
}
