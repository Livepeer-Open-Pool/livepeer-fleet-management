// Command tlsproxy terminates TLS for the local stack's node, on the address
// that stands for the node's public HTTPS address, and passes every request
// to the node.
package main

import (
	"flag"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"time"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/tools/tlsproxy"
)

func main() {
	listen := flag.String("listen", ":8443", "address to serve HTTPS on")
	cert := flag.String("cert", "", "the certificate file")
	key := flag.String("key", "", "the key file")
	upstream := flag.String("upstream", "http://node:8935", "the node's address")
	flag.Parse()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("component", "tlsproxy")
	target, err := url.Parse(*upstream)
	if err != nil || target.Host == "" {
		logger.Error("bad upstream", "event", "stop", "upstream", *upstream)
		os.Exit(2)
	}
	server := &http.Server{Addr: *listen, Handler: tlsproxy.Handler(target), ReadHeaderTimeout: 10 * time.Second}
	logger.Info("listening", "event", "start", "listen", *listen, "upstream", *upstream)
	if err := server.ListenAndServeTLS(*cert, *key); err != nil {
		logger.Error("stopped", "event", "stop", "error", err.Error())
		os.Exit(1)
	}
}
