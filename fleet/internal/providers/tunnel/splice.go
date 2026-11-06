package tunnel

import (
	"io"
	"net"
)

// Splice copies a to b and b to a until both directions end, closing each
// side's write half as its source ends, and reports the bytes each way. The
// relay and the agent use it to carry a connection to the node's public
// address through a tunnel.
func Splice(a, b net.Conn) (aToB, bToA int64) {
	done := make(chan struct{})
	go func() {
		aToB, _ = io.Copy(b, a)
		closeWrite(b)
		close(done)
	}()
	bToA, _ = io.Copy(a, b)
	closeWrite(a)
	<-done
	return aToB, bToA
}

func closeWrite(c net.Conn) {
	if cw, ok := c.(interface{ CloseWrite() error }); ok {
		_ = cw.CloseWrite()
		return
	}
	_ = c.Close() // a yamux stream's Close ends only what it sends
}
