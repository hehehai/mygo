package sqlite

import (
	"context"
	"errors"

	"github.com/egoist/mygo/plugins/sqlite/internal/sqlitecore"
)

// Row is valid only during its Scan or ScanSnapshot callback. Its storage
// is reused; retain individual values instead. Columns are zero-based.
type Row struct {
	values []sqlitecore.Value
	// Total is the number of rows returned by this statement.
	Total int
}

// Len returns the number of columns.
func (r Row) Len() int { return len(r.values) }

// Value returns a value as in Query, including nil for NULL.
func (r Row) Value(i int) any { return goValue(r.values[i]) }

// Int64 reads an INTEGER, returning false for any other storage class.
func (r Row) Int64(i int) (int64, bool) {
	return r.values[i].Int, r.values[i].Type == sqlitecore.Integer
}

// Float64 reads a REAL, returning false for any other storage class.
func (r Row) Float64(i int) (float64, bool) {
	return r.values[i].Real, r.values[i].Type == sqlitecore.Real
}

// Text reads TEXT, returning false for any other storage class.
func (r Row) Text(i int) (string, bool) {
	return r.values[i].Text, r.values[i].Type == sqlitecore.Text
}

// Blob reads a BLOB, returning false for any other storage class. An empty
// BLOB may be nil with true. The bytes belong to the caller.
func (r Row) Blob(i int) ([]byte, bool) {
	return r.values[i].Blob, r.values[i].Type == sqlitecore.Blob
}

// Scan runs one statement as Query does, but decodes the native reply one
// row at a time. Bound large queries: the native module still returns one
// complete reply per statement. Returning an error stops decoding, not SQL
// already executed (including writes with RETURNING). The callback runs
// synchronously under the connection gate. Do not call back into d or wait
// for another operation on d. Cancellation cannot interrupt the callback.
func (d *DB) Scan(ctx context.Context, s Statement, visit func(Row) error) error {
	return d.operation(ctx, func(func()) error {
		if visit == nil {
			return errors.New("sqlite: Scan requires a callback")
		}
		return d.scan(ctx, s, visit)
	})
}

// ScanSnapshot is like ReadSnapshot, decoding each result as in Scan. It
// calls next after each successful scan (even if empty) for the next query,
// or nil to finish. Both callbacks run under the gate, as in Scan.
func (d *DB) ScanSnapshot(ctx context.Context, first Statement, visit func(Row) error, next func() (*Statement, error)) error {
	if visit == nil || next == nil {
		return errors.New("sqlite: ScanSnapshot requires both callbacks")
	}
	return d.snapshot(ctx, first, func(s Statement) (*Statement, error) {
		if err := d.scan(ctx, s, visit); err != nil {
			return nil, err
		}
		return next()
	})
}

func (d *DB) scan(ctx context.Context, s Statement, visit func(Row) error) error {
	args, err := arguments(s.SQL, s.Args)
	if err != nil {
		return err
	}
	var stopped error
	err = sqlitecore.Scan(d.conn, s.SQL, args, func(values []sqlitecore.Value, total int) error {
		if err := d.canceled(ctx); err != nil {
			return err
		}
		stopped = visit(Row{values, total})
		return stopped
	})
	if stopped != nil {
		return stopped // don't translate callback errors as native errors
	}
	if err != nil {
		return sqliteError(err)
	}
	return d.canceled(ctx)
}

func (d *DB) canceled(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if d.life.Err() != nil {
		return ErrClosed
	}
	return nil
}
