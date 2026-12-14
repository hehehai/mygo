package sqlite

import (
	"context"
	"errors"
	"math"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestScanValues(t *testing.T) {
	d := testDB(t, ":memory:")
	s := Statement{SQL: `SELECT ?, ?, ?, ?, NULL UNION ALL SELECT -1, 0.5, '', X'', NULL`, Args: []any{int64(math.MinInt64), 2.5, "文\x00字", []byte{0, 255}}}
	want := query(t, d, s.SQL, s.Args...).Values
	var got [][]any
	err := d.Scan(t.Context(), s, func(r Row) error {
		if r.Total != 2 || r.Len() != 5 {
			t.Fatalf("shape: %d x %d", r.Total, r.Len())
		}
		i, iok := r.Int64(0)
		f, fok := r.Float64(1)
		text, tok := r.Text(2)
		blob, bok := r.Blob(3)
		_, wrong := r.Int64(4)
		if !iok || !fok || !tok || !bok || wrong {
			t.Fatal("wrong storage class")
		}
		if blob == nil {
			blob = []byte{}
		}
		got = append(got, []any{i, f, text, blob, r.Value(4)})
		return nil
	})
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, %v, want %#v", got, err, want)
	}
	fail := func(Row) error { t.Fatal("unexpected callback"); return nil }
	for _, s := range []Statement{{SQL: "BEGIN"}, {SQL: "SELECT 1; SELECT 2"}, {SQL: "SELECT 1\x00"}, {SQL: "SELECT ?", Args: []any{math.NaN()}}} {
		if err := d.Scan(t.Context(), s, fail); err == nil {
			t.Fatalf("accepted %+v", s)
		}
	}
}

func TestScanSnapshot(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	path := filepath.Join(t.TempDir(), "scan.db")
	w := testDB(t, path)
	query(t, w, "PRAGMA journal_mode=WAL")
	execute(t, w, "CREATE TABLE t(v INTEGER)")
	execute(t, w, "INSERT INTO t VALUES(1),(2)")
	r, err := Open(ctx, path, OpenOptions{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	s := Statement{SQL: "SELECT v FROM t ORDER BY v"}
	end := func() (*Statement, error) { return nil, nil }
	var seen []any
	visit := func(row Row) error { seen = append(seen, row.Value(0)); return nil }
	if err := w.ScanSnapshot(ctx, s, visit, end); err == nil {
		t.Fatal("writable snapshot")
	}
	calls := 0
	err = r.ScanSnapshot(ctx, s, visit, func() (*Statement, error) {
		calls++
		switch calls {
		case 1:
			execute(t, w, "DELETE FROM t")
			return &Statement{SQL: "SELECT 1 WHERE 0"}, nil
		case 2:
			return &s, nil
		}
		return nil, nil
	})
	if err != nil || calls != 3 || !reflect.DeepEqual(seen, []any{int64(1), int64(2), int64(1), int64(2)}) {
		t.Fatalf("calls=%d rows=%v err=%v", calls, seen, err)
	}
	s.SQL = "SELECT 1 UNION ALL SELECT 2"
	stop := errors.New("stop")
	fail := func() (*Statement, error) { t.Fatal("continued"); return nil, nil }
	n := 0
	if err := r.ScanSnapshot(ctx, s, func(Row) error { n++; return stop }, fail); err != stop || n != 1 {
		t.Fatal(n, err)
	}
	c, abort := context.WithCancel(ctx)
	defer abort()
	n = 0
	if err := r.ScanSnapshot(c, s, func(Row) error { n++; abort(); return nil }, fail); !errors.Is(err, context.Canceled) || n != 1 {
		t.Fatal(n, err)
	}
	func() {
		defer func() {
			if recover() != stop {
				t.Fatal("panic lost")
			}
		}()
		_ = r.ScanSnapshot(ctx, s, func(Row) error { panic(stop) }, fail)
	}()
	if err := r.ScanSnapshot(ctx, s, visit, end); err != nil {
		t.Fatal(err)
	}
	if rows := query(t, r, "SELECT v FROM t"); len(rows.Values) != 0 {
		t.Fatal(rows)
	}
}

func TestScanClose(t *testing.T) {
	d := testDB(t, ":memory:")
	s := Statement{SQL: "SELECT 1"}
	started := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- d.Scan(t.Context(), s, func(Row) error {
			close(started)
			<-d.life.Done()
			return nil
		})
	}()
	select {
	case <-started:
	case err := <-done:
		t.Fatalf("scan ended before callback: %v", err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	if _, err := d.Query(ctx, s.SQL); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
}
