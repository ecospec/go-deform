// Package fakedb is an in-memory database/sql driver that answers every query
// with the same deterministic result set. It lets all libraries in the
// benchmark run the full database/sql round trip without a database server,
// so the numbers isolate library overhead (query building, argument handling,
// row mapping) from network and server time.
//
// The DSN selects the result shape: "rows=1000;cols=id,name,balance".
// Column names are configurable because libraries map columns differently
// (by position, by name, or by "table.column" aliases).
package fakedb

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"io"
	"strconv"
	"strings"
)

func init() { sql.Register("fakedb", Driver{}) }

type Driver struct{}

func (Driver) Open(dsn string) (driver.Conn, error) {
	c := &conn{cols: []string{"id", "name", "balance"}, rows: 1}
	for part := range strings.SplitSeq(dsn, ";") {
		key, val, _ := strings.Cut(part, "=")
		switch key {
		case "rows":
			n, err := strconv.Atoi(val)
			if err != nil {
				return nil, err
			}
			c.rows = n
		case "cols":
			c.cols = strings.Split(val, ",")
		case "":
		default:
			return nil, fmt.Errorf("fakedb: unknown DSN key %q", key)
		}
	}
	if len(c.cols) != 3 {
		return nil, fmt.Errorf("fakedb: exactly 3 columns (int64, string, int64) are supported")
	}
	return c, nil
}

type conn struct {
	cols []string
	rows int
}

func (c *conn) Prepare(query string) (driver.Stmt, error) { return &stmt{c}, nil }
func (c *conn) PrepareContext(context.Context, string) (driver.Stmt, error) {
	return &stmt{c}, nil
}
func (c *conn) Close() error              { return nil }
func (c *conn) Begin() (driver.Tx, error) { return tx{}, nil }
func (c *conn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	return tx{}, nil
}

// QueryContext and ExecContext skip the prepare step, like real drivers do.
func (c *conn) QueryContext(_ context.Context, _ string, args []driver.NamedValue) (driver.Rows, error) {
	return &rows{cols: c.cols, n: c.rows}, nil
}
func (c *conn) ExecContext(context.Context, string, []driver.NamedValue) (driver.Result, error) {
	return driver.RowsAffected(1), nil
}

// CheckNamedValue accepts every argument as-is so no library pays for
// driver-specific conversions the others skip.
func (c *conn) CheckNamedValue(*driver.NamedValue) error { return nil }

type stmt struct{ c *conn }

func (s *stmt) Close() error                               { return nil }
func (s *stmt) NumInput() int                              { return -1 }
func (s *stmt) Exec([]driver.Value) (driver.Result, error) { return driver.RowsAffected(1), nil }
func (s *stmt) Query([]driver.Value) (driver.Rows, error) {
	return &rows{cols: s.c.cols, n: s.c.rows}, nil
}
func (s *stmt) ExecContext(context.Context, []driver.NamedValue) (driver.Result, error) {
	return driver.RowsAffected(1), nil
}
func (s *stmt) QueryContext(context.Context, []driver.NamedValue) (driver.Rows, error) {
	return &rows{cols: s.c.cols, n: s.c.rows}, nil
}
func (s *stmt) CheckNamedValue(*driver.NamedValue) error { return nil }

type tx struct{}

func (tx) Commit() error   { return nil }
func (tx) Rollback() error { return nil }

type rows struct {
	cols []string
	n, i int
}

func (r *rows) Columns() []string { return r.cols }
func (r *rows) Close() error      { return nil }
func (r *rows) Next(dest []driver.Value) error {
	if r.i >= r.n {
		return io.EOF
	}
	r.i++
	dest[0] = int64(r.i)
	dest[1] = "alice"
	dest[2] = int64(r.i * 100)
	return nil
}

// Open returns a *sql.DB backed by fakedb with the given shape.
func Open(rowCount int, cols ...string) *sql.DB {
	dsn := "rows=" + strconv.Itoa(rowCount)
	if len(cols) > 0 {
		dsn += ";cols=" + strings.Join(cols, ",")
	}
	db, err := sql.Open("fakedb", dsn)
	if err != nil {
		panic(err)
	}
	db.SetMaxIdleConns(4)
	return db
}
