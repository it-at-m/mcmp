// Package testdb is a fake database/sql driver for tests.
//
// It lives in a normal package (not in _test.go files) because the fake has to be
// shared across module boundaries: the processor and spec tests of this module and
// the adapter tests (mcmp-eai-db-oracle, ...) run the same pipeline and must not
// need a real database. Production code never imports it.
//
// Typical use:
//
//	testdb.Register(t, "db01", &testdb.Conn{
//		Columns: []string{"VERSION"},
//		Rows:    map[string][][]driver.Value{"SELECT version": {{"10.11.6"}}},
//	})
//	// A Spec/Dialect with DriverName = testdb.DriverName and DSN = "db01" now
//	// connects to the fake.
package testdb

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"sync"
)

// DriverName is the name the fake driver registers itself under. Pass it as
// Dialect.DriverName (or to sql.Open) to route a connection to a registered Conn.
const DriverName = "testdb"

var conns sync.Map // dsn -> *Conn

// Cleaner is the part of *testing.T (or *testing.B) that Register uses. Taking the
// interface instead of *testing.T keeps the testing package out of every binary
// that links this package.
type Cleaner interface {
	Helper()
	Cleanup(func())
}

// Conn describes the answers one fake connection gives.
type Conn struct {
	// Columns names the columns of every result set of this connection.
	Columns []string
	// QueryColumns overrides Columns for the queries it names. Resolution flows
	// (e.g. Oracle) run result sets of different shapes on one connection, which a
	// single Columns slice cannot express.
	QueryColumns map[string][]string
	// Rows maps a query to its rows. A query without an entry fails, so a stale
	// query string after a refactor does not silently produce an empty result.
	Rows map[string][][]driver.Value
	// PingErr makes PingContext fail and simulates an unreachable server.
	PingErr error
	// NextErr is returned by rows.Next instead of io.EOF after the last row and
	// therefore exercises the rows.Err() path of the caller.
	NextErr error
}

// Register binds dsn to conn for the duration of the test and unbinds it
// afterwards. An unregistered DSN fails with an error that names the DSN.
func Register(t Cleaner, dsn string, conn *Conn) {
	t.Helper()
	conns.Store(dsn, conn)
	t.Cleanup(func() { conns.Delete(dsn) })
}

// Open opens dsn through the fake driver. It complements Register for tests that
// call an exported helper such as processor.QueryRows directly.
func Open(dsn string) (*sql.DB, error) {
	return sql.Open(DriverName, dsn)
}

func init() { sql.Register(DriverName, fakeDriver{}) }

type fakeDriver struct{}

func (fakeDriver) Open(dsn string) (driver.Conn, error) {
	v, ok := conns.Load(dsn)
	if !ok {
		return nil, fmt.Errorf("testdb: no connection registered for dsn %q", dsn)
	}
	return &fakeConn{Conn: v.(*Conn)}, nil
}

// fakeConn embeds the description so Ping and the query lookup need no forwarding.
type fakeConn struct{ *Conn }

func (c *fakeConn) Prepare(query string) (driver.Stmt, error) {
	return &fakeStmt{conn: c, query: query}, nil
}

func (c *fakeConn) Close() error { return nil }

func (c *fakeConn) Begin() (driver.Tx, error) {
	return nil, errors.New("testdb: transactions are not supported")
}

// Ping is used by the processor's fail-fast check.
func (c *fakeConn) Ping(context.Context) error { return c.PingErr }

func (c *fakeConn) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	values, ok := c.Rows[query]
	if !ok {
		return nil, fmt.Errorf("testdb: unexpected query %q", query)
	}
	columns := c.Columns
	if override, ok := c.QueryColumns[query]; ok {
		columns = override
	}
	return &fakeRows{columns: columns, values: values, nextErr: c.NextErr}, nil
}

type fakeStmt struct {
	conn  *fakeConn
	query string
}

func (s *fakeStmt) Close() error  { return nil }
func (s *fakeStmt) NumInput() int { return -1 }

func (s *fakeStmt) Exec([]driver.Value) (driver.Result, error) {
	return nil, errors.New("testdb: exec is not supported")
}

func (s *fakeStmt) Query([]driver.Value) (driver.Rows, error) {
	return s.conn.QueryContext(context.Background(), s.query, nil)
}

type fakeRows struct {
	columns []string
	values  [][]driver.Value
	nextErr error
	pos     int
}

func (r *fakeRows) Columns() []string { return r.columns }
func (r *fakeRows) Close() error      { return nil }

func (r *fakeRows) Next(dest []driver.Value) error {
	if r.pos >= len(r.values) {
		if r.nextErr != nil {
			return r.nextErr
		}
		return io.EOF
	}
	copy(dest, r.values[r.pos])
	r.pos++
	return nil
}
