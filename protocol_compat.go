//go:build !mygo_nocompat

package mygo

import (
	"net/http"

	"github.com/egoist/mygo/protocol"
)

// Protocol is package protocol's, by its name before beta.17 (#4249), for
// the modules ActNow's apps share (actnowkit's feedbackui), built against
// it: it links net/http into package mygo, as before. New code calls
// package protocol. The tag mygo_nocompat leaves it out.
//
// Deprecated: use package protocol.
var Protocol = &ProtocolModule{}

// ProtocolModule is package protocol's functions as methods.
//
// Deprecated: use package protocol.
type ProtocolModule struct{}

// Handle is protocol.Handle.
func (*ProtocolModule) Handle(scheme string, handler http.Handler) error {
	return protocol.Handle(scheme, handler)
}

// HandleFunc is protocol.HandleFunc.
func (*ProtocolModule) HandleFunc(scheme string, fn func(http.ResponseWriter, *http.Request)) error {
	return protocol.HandleFunc(scheme, fn)
}

// Unhandle is protocol.Unhandle.
func (*ProtocolModule) Unhandle(scheme string) { protocol.Unhandle(scheme) }

// IsHandled is protocol.IsHandled.
func (*ProtocolModule) IsHandled(scheme string) bool { return protocol.IsHandled(scheme) }
