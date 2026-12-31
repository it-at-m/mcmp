package testdb

import (
	"context"
	"database/sql/driver"
	"errors"
	"strings"
	"testing"
)

func TestRegister_BindsDSN(t *testing.T) {
	Register(t, "ok", &Conn{
		Columns: []string{"V"},
		Rows:    map[string][][]driver.Value{"q": {{"1"}}},
	})

	db, err := Open("ok")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()

	var v string
	if err := db.QueryRowContext(context.Background(), "q").Scan(&v); err != nil {
		t.Fatalf("Scan: %v", err)
	}
	if v != "1" {
		t.Errorf("v = %q, want 1", v)
	}
}

func TestPingError(t *testing.T) {
	Register(t, "down", &Conn{PingErr: errors.New("connection refused")})

	db, err := Open("down")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()

	if err := db.PingContext(context.Background()); err == nil {
		t.Fatal("expected the configured ping error")
	}
}

func TestUnregisteredDSNQueryAndExec(t *testing.T) {
	Register(t, "known", &Conn{Columns: []string{"V"}})

	db, err := Open("known")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()

	if _, err := db.QueryContext(context.Background(), "other"); err == nil {
		t.Fatal("expected an error for an unregistered query")
	}
	if _, err := db.ExecContext(context.Background(), "q"); err == nil {
		t.Fatal("expected an error for exec")
	}

	unknown, err := Open("missing")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer unknown.Close()

	err = unknown.PingContext(context.Background())
	if err == nil || !strings.Contains(err.Error(), `"missing"`) {
		t.Fatalf("expected an error naming the DSN, got %v", err)
	}
}

func TestNextError(t *testing.T) {
	Register(t, "broken", &Conn{
		Columns: []string{"V"},
		Rows:    map[string][][]driver.Value{"q": {{"1"}}},
		NextErr: errors.New("connection reset"),
	})

	db, err := Open("broken")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()

	rows, err := db.QueryContext(context.Background(), "q")
	if err != nil {
		t.Fatalf("QueryContext: %v", err)
	}
	defer rows.Close()

	count := 0
	for rows.Next() {
		count++
	}
	if count != 1 {
		t.Errorf("read %d rows, want 1", count)
	}
	if err := rows.Err(); err == nil {
		t.Fatal("expected rows.Err() to report NextErr")
	}
}

// QueryRow closes the rows after the first row and never asks for EOF; a real
// consumer loop does, so this path needs its own test.
func TestNextReachesEOF(t *testing.T) {
	Register(t, "multi", &Conn{
		Columns: []string{"V"},
		Rows:    map[string][][]driver.Value{"q": {{"1"}, {"2"}}},
	})

	db, err := Open("multi")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()

	rows, err := db.QueryContext(context.Background(), "q")
	if err != nil {
		t.Fatalf("QueryContext: %v", err)
	}
	defer rows.Close()

	count := 0
	for rows.Next() {
		count++
	}
	if count != 2 {
		t.Errorf("read %d rows, want 2", count)
	}
	// io.EOF after the last row is a clean end, not an error.
	if err := rows.Err(); err != nil {
		t.Fatalf("unexpected rows.Err(): %v", err)
	}
}

// One connection may serve result sets of different shapes: the Oracle resolver
// lists PDBs (4 columns) and reads v$database (1 column) on the same connection.
func TestQueryColumnsOverride(t *testing.T) {
	Register(t, "mixed", &Conn{
		Columns: []string{"A", "B"},
		QueryColumns: map[string][]string{
			"narrow": {"ONLY"},
		},
		Rows: map[string][][]driver.Value{
			"wide":   {{"a", "b"}},
			"narrow": {{"x"}},
		},
	})

	db, err := Open("mixed")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()

	// Without an override the connection-wide Columns stay in effect.
	wide, err := db.QueryContext(context.Background(), "wide")
	if err != nil {
		t.Fatalf("QueryContext(wide): %v", err)
	}
	defer wide.Close()
	if cols, err := wide.Columns(); err != nil || len(cols) != 2 {
		t.Fatalf("wide Columns() = %v, %v, want two columns", cols, err)
	}

	narrow, err := db.QueryContext(context.Background(), "narrow")
	if err != nil {
		t.Fatalf("QueryContext(narrow): %v", err)
	}
	defer narrow.Close()

	cols, err := narrow.Columns()
	if err != nil {
		t.Fatalf("Columns: %v", err)
	}
	if len(cols) != 1 || cols[0] != "ONLY" {
		t.Errorf("narrow Columns() = %v, want [ONLY]", cols)
	}

	var v string
	if !narrow.Next() {
		t.Fatal("expected a row")
	}
	// A wrong column count would make this Scan fail, which is the point of the
	// override.
	if err := narrow.Scan(&v); err != nil {
		t.Fatalf("Scan: %v", err)
	}
	if v != "x" {
		t.Errorf("v = %q, want x", v)
	}
}
