// Package logging is the one place fleet code gets a logger: JSON records on
// standard output, each naming the component that wrote it, so the local
// stack's log store and production collectors can query them by field.
package logging

import (
	"io"
	"log/slog"
)

// New returns a logger writing JSON records to w.
func New(w io.Writer, component string) *slog.Logger {
	return slog.New(slog.NewJSONHandler(w, nil)).With("component", component)
}
