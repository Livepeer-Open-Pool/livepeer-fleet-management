package runtime

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"strings"

	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/providers/tracing"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/providers/tunnel"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/service"
	"github.com/Livepeer-Open-Pool/livepeer-fleet-management/fleet/internal/relay/types"
)

// Reasons the relay gives a server it turns away.
const (
	unknownCredential = "unknown server credential"
	sessionsBound     = "sessions are bound to the server's tunnel; move when none is"
)

// Tunnels accepts servers' tunnels, over a WebSocket on TCP or over QUIC, and
// keeps each server in the fleet while its tunnel is open.
type Tunnels struct {
	Fleet   *service.Fleet // whose catalog says which credentials are good
	NodeTLS string         // the node's TLS proxy, host:port; the only place the fallback reaches
	Log     *slog.Logger
}

// join puts a server whose tunnel just opened into the fleet until the
// tunnel ends, or until the catalog drops the credential it opened it with,
// when the fleet closes the tunnel.
//
// A tunnel the server opened to move from the one it holds takes that one's
// place only while no session is bound to it.
func (t Tunnels) join(server, credentialSHA256 string, session tunnel.Session, transport, remote string, moving bool) {
	log := t.Log
	join := t.Fleet.Join
	if moving {
		join = t.Fleet.Move
	}
	disconnect, ok := join(server, credentialSHA256, session)
	if !ok && moving && t.Fleet.Busy(server) { // a session was bound while the tunnel opened
		_ = session.Close()
		log.Info("a server stays on its tunnel: a session is bound to it", "event", "tunnel_move_refused", "server_id", server,
			"remote", remote)
		return
	}
	if !ok { // the catalog changed while the tunnel opened
		_ = session.Close()
		log.Warn("refused a tunnel", "event", "tunnel_refused", "server_id", server, "transport", transport, "remote", remote)
		return
	}
	if moving {
		log.Info("a server moved to a new tunnel", "event", "tunnel_moved", "server_id", server, "transport", transport)
	}
	go t.serveAgentStreams(server, session)
	log.Info("server connected", "event", "server_connected", "server_id", server, "transport", transport, "remote", remote)
	go func() {
		<-session.Done()
		disconnect()
		log.Info("server disconnected", "event", "server_disconnected", "server_id", server, "transport", transport)
	}()
}

// Handler accepts servers' tunnels at /tunnel, over a WebSocket on TCP. A
// server presents its credential as a bearer token.
func (t Tunnels) Handler() http.Handler {
	log := t.Log
	mux := http.NewServeMux()
	mux.HandleFunc("GET /tunnel", func(w http.ResponseWriter, r *http.Request) {
		credential, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		server, hash, ok := t.Fleet.Authorize(credential)
		if !ok {
			log.Warn("refused a tunnel", "event", "tunnel_refused", "transport", "websocket", "remote", r.RemoteAddr)
			fail(w, http.StatusUnauthorized, unknownCredential)
			return
		}
		session, err := tunnel.Accept(w, r, tunnel.Options{})
		if err != nil {
			log.Warn("a tunnel failed to open", "event", "tunnel_failed", "server_id", server, "error", err)
			return
		}
		t.join(server, hash, session, "websocket", r.RemoteAddr, false)
	})
	return mux
}

// ServeQUIC admits servers' tunnels over QUIC until ctx ends or ln closes.
// A server presents its credential in the tunnel's handshake.
func (t Tunnels) ServeQUIC(ctx context.Context, ln *tunnel.QUICListener) {
	log := t.Log
	for {
		pending, err := ln.Accept(ctx)
		if err != nil {
			return // the listener closed, or ctx ended
		}
		go func() {
			server, hash, ok := t.Fleet.Authorize(pending.Credential)
			if !ok {
				log.Warn("refused a tunnel", "event", "tunnel_refused", "transport", "quic", "remote", pending.Remote())
				pending.Refuse(http.StatusUnauthorized, unknownCredential)
				return
			}
			if pending.Switch && t.Fleet.Busy(server) {
				log.Info("a server stays on its tunnel: a session is bound to it", "event", "tunnel_move_refused", "server_id", server,
					"remote", pending.Remote())
				pending.Refuse(http.StatusConflict, sessionsBound)
				return
			}
			session, err := pending.Admit()
			if err != nil {
				log.Warn("a tunnel failed to open", "event", "tunnel_failed", "server_id", server, "error", err)
				return
			}
			t.join(server, hash, session, "quic", pending.Remote(), pending.Switch)
		}()
	}
}

// tunneled serves a deployment its servers serve: each request goes to the
// server its session is bound to, over that server's tunnel, with its path
// unchanged so the agent can tell the deployment. A request whose session
// the node's reserved has not opened yet opens it, and a single-shot
// session ends once its request is answered.
func tunneled(fleet *service.Fleet, sessions *service.Sessions, log *slog.Logger) http.Handler {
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
			// The agent continues the trace from the relay's span.
			tracing.Inject(req.Out.Header, req.In.Context())
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			log.Warn("the server did not answer", "event", "proxy_failed", "deployment_id", r.PathValue("deployment"),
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
		deployment := r.PathValue("deployment")
		server, _, err := sessions.Bind(deployment, session, r.Header.Get("Livepeer-Session-Token"))
		if errors.Is(err, service.ErrEnded) {
			log.Warn("a request for a session the relay ended when it restarted", "event", "session_ended_request",
				"deployment_id", deployment, "session_id", session)
			fail(w, http.StatusGone, err.Error())
			return
		}
		if errors.Is(err, service.ErrNoServer) || errors.Is(err, service.ErrFull) {
			log.Warn("no server for a session", "event", "session_unplaced", "deployment_id", deployment, "session_id", session, "error", err)
			fail(w, http.StatusServiceUnavailable, err.Error())
			return
		}
		proxy.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), serverKey{}, server)))
		// A single-shot session is this one request.
		if d, ok := fleet.Deployment(deployment); ok && d.Mode == types.SingleShot {
			sessions.Answered(deployment, session)
		}
	})
}

type serverKey struct{}

func serverOf(ctx context.Context) string {
	s, _ := ctx.Value(serverKey{}).(string)
	return s
}
