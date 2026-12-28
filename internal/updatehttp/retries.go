package updatehttp

import "time"

// SetRetries sets how long Get waits before each try after the first, for
// a test of a package using Get, and returns what puts them back.
func SetRetries(r []time.Duration) (restore func()) {
	old := httpRetries
	httpRetries = r
	return func() { httpRetries = old }
}
