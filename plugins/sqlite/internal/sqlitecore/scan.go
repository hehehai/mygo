package sqlitecore

import (
	"errors"

	"github.com/egoist/mygo/native"
)

// Scan is the row-at-a-time equivalent of Conn.Run(sql, args, true).
// Use the generated codecs on both sides of the existing Conn_Run call.
// Only split the decoding of Outcome: read the header here and decode
// Values into a single reusable row, not a result-sized []Value.
func Scan(conn Conn, sql string, args []Value, visit func([]Value, int) error) error {
	c, ok := conn.(*_Conn)
	if !ok {
		return errors.New("sqlite: expected a native connection")
	}
	e := native.NewEncoder()
	e.String(sql)
	_enc_slice_Value(e, args)
	e.Bool(true)
	d, err := c.NativeObject().Call("Conn_Run", 0, e)
	if err != nil {
		return err
	}
	defer d.Close() // also on early return or panic; check Err before visiting
	d.Int()         // Changes
	d.Int()         // LastInsertID
	width := len(_dec_slice_string(d))
	n := d.Len()
	if err := d.Err(); err != nil || n == 0 {
		return err
	}
	if width == 0 || n%width != 0 {
		return errors.New("sqlite: malformed row data")
	}
	row := make([]Value, width)
	for range n / width {
		for i := range row {
			row[i] = _dec_Value(d)
		}
		if err := d.Err(); err != nil {
			return err
		}
		if err := visit(row, n/width); err != nil {
			return err
		}
	}
	return nil
}
