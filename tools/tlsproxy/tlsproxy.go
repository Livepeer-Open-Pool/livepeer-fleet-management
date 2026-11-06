// Package tlsproxy is the local stack's stand-in for the HTTPS reverse proxy
// an operator puts in front of livepeer/node: it terminates TLS on the node's
// public address and passes everything to the node.
package tlsproxy

import (
	"net/http"
	"net/http/httputil"
	"net/url"
)

// Handler passes every request to upstream, streaming answers as they come,
// since trickle readers wait on segments while they are written.
func Handler(upstream *url.URL) http.Handler {
	return &httputil.ReverseProxy{
		FlushInterval: -1,
		Rewrite: func(req *httputil.ProxyRequest) {
			req.SetURL(upstream)
			req.Out.Host = req.In.Host // the node builds no URLs from it, but keep what the client asked for
			req.SetXForwarded()
		},
	}
}
