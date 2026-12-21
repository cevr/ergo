// Package scriptdb is the scripted database/sql driver of the recorder.
package scriptdb

import (
	"context"
	dbsql "database/sql"
	"database/sql/driver"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
)

func init() { dbsql.Register("script", drv{}) }

// Link keeps this package in the program.
//
//ergo:wait none
func Link() {}

type fault struct{ code, Constraint, msg string }

func (e *fault) Error() string    { return e.msg }
func (e *fault) SQLState() string { return e.code }

type script struct {
	mu   sync.Mutex
	ops  []byte
	at   int
	echo bool
}

func (s *script) next() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.ops[s.at%len(s.ops)]
	s.at++
	return int(b)
}

func (c *conn) refuse(b int, code string) error {
	f := &fault{code: code, msg: fmt.Sprintf("refused %d", b)}
	if code == "23505" {
		f.Constraint = fmt.Sprintf("c%d", b)
	}
	c.broken = b%10 == 0
	return f
}

var scripts sync.Map

type drv struct{}

func (drv) Open(dsn string) (driver.Conn, error) {
	if dsn == "refuse" {
		return nil, &fault{code: "08006", msg: "no route"}
	}
	s := &script{echo: dsn == "echo"}
	if !s.echo {
		_, h, _ := strings.Cut(dsn, ":")
		ops, err := hex.DecodeString(h)
		if err != nil {
			return nil, err
		}
		s.ops = ops
	}
	got, _ := scripts.LoadOrStore(dsn, s)
	return &conn{s: got.(*script)}, nil
}

type conn struct {
	s      *script
	broken bool
}

func (c *conn) IsValid() bool                       { return !c.broken }
func (c *conn) Prepare(string) (driver.Stmt, error) { return nil, errors.New("no Prepare") }
func (c *conn) Close() error                        { return nil }
func (c *conn) Begin() (driver.Tx, error)           { return c.BeginTx(context.Background(), driver.TxOptions{}) }
func (c *conn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	if b := c.s.next(); b%7 == 0 {
		return nil, c.refuse(b, "40001")
	}
	return tx{c}, nil
}

func (c *conn) ExecContext(_ context.Context, _ string, args []driver.NamedValue) (driver.Result, error) {
	if c.s.echo {
		return driver.RowsAffected(len(args)), nil
	}
	b := c.s.next()
	if b%5 == 0 {
		return nil, c.refuse(b, "23505")
	}
	return driver.RowsAffected(b), nil
}

func (c *conn) QueryContext(_ context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
	if c.s.echo {
		r := &rows{cols: []string{"c0"}, rows: [][]driver.Value{{q}}}
		for i, a := range args {
			r.cols = append(r.cols, fmt.Sprintf("c%d", i+1))
			r.rows[0] = append(r.rows[0], a.Value)
		}
		return r, nil
	}
	b := c.s.next()
	if b%5 == 0 {
		return nil, c.refuse(b, "23505")
	}
	r := &rows{cols: []string{"n", "t"}, rows: [][]driver.Value{{int64(b), fmt.Sprintf("r%d", b)}}}
	if b%2 != 0 {
		r.rows = append(r.rows, []driver.Value{int64(b + 1), nil})
	}
	return r, nil
}

type tx struct{ c *conn }

func (t tx) Commit() error {
	if b := t.c.s.next(); b%5 == 0 {
		return t.c.refuse(b, "40001")
	}
	return nil
}
func (t tx) Rollback() error { return nil }

type rows struct {
	cols []string
	rows [][]driver.Value
	at   int
}

func (r *rows) Columns() []string { return r.cols }
func (r *rows) Close() error      { return nil }
func (r *rows) Next(dest []driver.Value) error {
	if r.at == len(r.rows) {
		return io.EOF
	}
	copy(dest, r.rows[r.at])
	r.at++
	return nil
}
