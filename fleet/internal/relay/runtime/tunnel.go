package runtime

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"strings"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/providers/tunnel"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/types"
)

// unknownCredential is the reason given to a server the relay does not know.
const unknownCredential = "unknown server credential"

// authorizer finds the server a credential belongs to. The relay knows only
// each credential's hash.
func authorizer(servers []types.Server) func(credential string) (types.Server, bool) {
	byHash := make(map[string]types.Server, len(servers))
	for _, s := range servers {
		byHash[s.CredentialSHA256] = s
	}
	return func(credential string) (types.Server, bool) {
		server, ok := byHash[types.HashCredential(credential)]
		return server, ok && server.Accepts(credential)
	}
}

// Tunnels accepts servers' tunnels, over a WebSocket on TCP or over QUIC, and
// keeps each server in the fleet while its tunnel is open.
type Tunnels struct {
	Servers []types.Server
	Fleet   *service.Fleet
	NodeTLS string // the node's TLS proxy, host:port; the only place the fallback reaches
	Log     *slog.Logger
}

// join puts a server whose tunnel just opened into the fleet until the
// tunnel ends.
func (t Tunnels) join(server types.Server, session tunnel.Session, transport, remote string) {
	fleet, log := t.Fleet, t.Log
	disconnect := fleet.Connect(server.ID, session)
	go t.serveAgentStreams(server, session)
	log.Info("server connected", "event", "server_connected", "server_id", server.ID, "transport", transport, "remote", remote)
	go func() {
		<-session.Done()
		disconnect()
		log.Info("server disconnected", "event", "server_disconnected", "server_id", server.ID, "transport", transport)
	}()
}

// Handler accepts servers' tunnels at /tunnel, over a WebSocket on TCP. A
// server presents its credential as a bearer token.
func (t Tunnels) Handler() http.Handler {
	authorize, log := authorizer(t.Servers), t.Log
	mux := http.NewServeMux()
	mux.HandleFunc("GET /tunnel", func(w http.ResponseWriter, r *http.Request) {
		credential, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		server, ok := authorize(credential)
		if !ok {
			log.Warn("refused a tunnel", "event", "tunnel_refused", "transport", "websocket", "remote", r.RemoteAddr)
			fail(w, http.StatusUnauthorized, unknownCredential)
			return
		}
		session, err := tunnel.Accept(w, r, tunnel.Options{})
		if err != nil {
			log.Warn("a tunnel failed to open", "event", "tunnel_failed", "server_id", server.ID, "error", err)
			return
		}
		t.join(server, session, "websocket", r.RemoteAddr)
	})
	return mux
}

// ServeQUIC admits servers' tunnels over QUIC until ctx ends or ln closes.
// A server presents its credential in the tunnel's handshake.
func (t Tunnels) ServeQUIC(ctx context.Context, ln *tunnel.QUICListener) {
	authorize, log := authorizer(t.Servers), t.Log
	for {
		pending, err := ln.Accept(ctx)
		if err != nil {
			return // the listener closed, or ctx ended
		}
		go func() {
			server, ok := authorize(pending.Credential)
			if !ok {
				log.Warn("refused a tunnel", "event", "tunnel_refused", "transport", "quic", "remote", pending.Remote())
				pending.Refuse(http.StatusUnauthorized, unknownCredential)
				return
			}
			session, err := pending.Admit()
			if err != nil {
				log.Warn("a tunnel failed to open", "event", "tunnel_failed", "server_id", server.ID, "error", err)
				return
			}
			t.join(server, session, "quic", pending.Remote())
		}()
	}
}

// tunneled serves a deployment its servers serve: each request goes to the
// server its session is bound to, over that server's tunnel, with its path
// unchanged so the agent can tell the deployment.
func tunneled(deployment string, fleet *service.Fleet, log *slog.Logger) http.Handler {
	transport := &http.Transport{
		// The host is the server's id; dial its current tunnel.
		DialContext: func(ctx context.Context, _, addr string) (net.Conn, error) {
			host, _, _ := net.SplitHostPort(addr)
			link, ok := fleet.Link(host)
			if !ok {
				return nil, service.ErrNoServer
			}
			return link.Open(ctx)
		},
		DisableKeepAlives: true, // a stream is cheap, and a dead tunnel's streams must not be reused
	}
	proxy := &httputil.ReverseProxy{
		Transport:     transport,
		FlushInterval: -1,
		Rewrite: func(req *httputil.ProxyRequest) {
			req.Out.URL.Scheme = "http"
			req.Out.URL.Host = serverOf(req.In.Context())
			req.Out.Host = req.Out.URL.Host
			for _, name := range paymentHeaders {
				req.Out.Header.Del(name)
			}
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			log.Warn("the server did not answer", "event", "proxy_failed", "deployment_id", deployment,
				"server_id", serverOf(r.Context()), "session_id", r.Header.Get("Livepeer-Session-Id"), "error", err)
			fail(w, http.StatusBadGateway, "the server did not answer")
		},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		session := r.Header.Get("Livepeer-Session-Id")
		if session == "" {
			fail(w, http.StatusBadRequest, "no Livepeer-Session-Id; requests come through the node")
			return
		}
		server, _, err := fleet.Bind(deployment, session, r.Header.Get("Livepeer-Session-Token"))
		if errors.Is(err, service.ErrNoServer) || errors.Is(err, service.ErrFull) {
			log.Warn("no server for a session", "event", "session_unplaced", "deployment_id", deployment, "session_id", session, "error", err)
			fail(w, http.StatusServiceUnavailable, err.Error())
			return
		}
		proxy.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), serverKey{}, server)))
	})
}

type serverKey struct{}

func serverOf(ctx context.Context) string {
	s, _ := ctx.Value(serverKey{}).(string)
	return s
}
