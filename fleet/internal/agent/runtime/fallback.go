package runtime

import (
	"context"
	"log/slog"
	"net"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/providers/tunnel"
)

// ServeNodeFallback serves the agent's fallback listener until ctx ends: on a
// server whose network cannot reach the node's public address, the node's
// hostname resolves to this listener, and each connection goes through the
// tunnel, TLS untouched, to the node's TLS proxy. The listener is on the
// server's own network; nothing outside it reaches it.
func ServeNodeFallback(ctx context.Context, l net.Listener, open func(context.Context) (net.Conn, error), log *slog.Logger) {
	go func() {
		<-ctx.Done()
		_ = l.Close()
	}()
	for {
		c, err := l.Accept()
		if err != nil {
			return
		}
		go func() {
			defer c.Close()
			stream, err := open(ctx)
			if err != nil {
				log.Warn("could not reach the node through the tunnel", "event", "fallback_failed", "error", err)
				return
			}
			defer stream.Close()
			toNode, fromNode := tunnel.Splice(c, stream)
			log.Info("carried a connection to the node through the tunnel", "event", "node_fallback",
				"bytes_to_node", toNode, "bytes_from_node", fromNode)
		}()
	}
}
