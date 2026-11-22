// Package tunnel carries the connection a GPU server opens to its relay, over
// TCP 443: a WebSocket whose binary messages carry a yamux session. The agent
// dials; the relay accepts, then opens a stream for each request it forwards,
// and the agent serves it. A provider, because both the relay and the agent
// use it. Ported from go-livepeer's ai/runner/tunnelconn.
package tunnel

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/gorilla/websocket"
	"github.com/hashicorp/yamux"
)

// Protocol is the WebSocket subprotocol both sides must offer.
const Protocol = "lfm-tunnel/1"

// Defaults: with these, a peer that goes silent is noticed within 30 s.
const (
	DefaultKeepAliveInterval = 10 * time.Second
	DefaultKeepAliveTimeout  = 20 * time.Second
	handshakeTimeout         = 10 * time.Second
)

// Session is one tunnel.
type Session interface {
	net.Listener                                // Accept returns the next stream the peer opened
	Open(ctx context.Context) (net.Conn, error) // opens a stream to the peer
	Done() <-chan struct{}                      // closed when the tunnel ends
}

// Options tune a tunnel; zero values take the defaults.
type Options struct {
	KeepAliveInterval time.Duration // how often each side pings the other
	KeepAliveTimeout  time.Duration // how long a ping, or any write, may wait
	// Switch, on a QUIC dial, asks the relay to take this tunnel in place of
	// the one the server holds over TCP only if no session runs on that one.
	Switch bool
}

func (o Options) yamux() *yamux.Config {
	cfg := yamux.DefaultConfig()
	cfg.EnableKeepAlive = true
	cfg.KeepAliveInterval = o.KeepAliveInterval
	if cfg.KeepAliveInterval == 0 {
		cfg.KeepAliveInterval = DefaultKeepAliveInterval
	}
	cfg.ConnectionWriteTimeout = o.KeepAliveTimeout
	if cfg.ConnectionWriteTimeout == 0 {
		cfg.ConnectionWriteTimeout = DefaultKeepAliveTimeout
	}
	cfg.LogOutput = io.Discard
	return cfg
}

// Refused is the relay's answer to a dial it would not accept.
type Refused struct {
	Status  int
	Message string
}

func (r *Refused) Error() string {
	return fmt.Sprintf("relay refused the tunnel (%d): %s", r.Status, r.Message)
}

var upgrader = websocket.Upgrader{Subprotocols: []string{Protocol}, HandshakeTimeout: handshakeTimeout}

// Accept turns an HTTP request into a tunnel. Check the dialer's credential
// first: once upgraded, the connection belongs to the tunnel.
func Accept(w http.ResponseWriter, r *http.Request, opts Options) (Session, error) {
	ws, err := upgrader.Upgrade(w, r, nil) // answers the client itself on failure
	if err != nil {
		return nil, err
	}
	if ws.Subprotocol() != Protocol {
		_ = ws.WriteControl(websocket.CloseMessage,
			websocket.FormatCloseMessage(websocket.CloseProtocolError, "speak "+Protocol), time.Now().Add(time.Second))
		_ = ws.Close()
		return nil, fmt.Errorf("the peer does not speak %s", Protocol)
	}
	s, err := yamux.Server(newConn(ws), opts.yamux())
	if err != nil {
		_ = ws.Close()
		return nil, err
	}
	return session{s}, nil
}

// Dial opens a tunnel to url (ws:// or wss://), sending header with the
// upgrade request; the credential goes there.
func Dial(ctx context.Context, url string, header http.Header, opts Options) (Session, error) {
	dialer := websocket.Dialer{Subprotocols: []string{Protocol}, HandshakeTimeout: handshakeTimeout, Proxy: http.ProxyFromEnvironment}
	ws, resp, err := dialer.DialContext(ctx, url, header)
	if err != nil {
		if resp != nil && resp.StatusCode != http.StatusSwitchingProtocols {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
			resp.Body.Close()
			return nil, &Refused{Status: resp.StatusCode, Message: strings.TrimSpace(string(body))}
		}
		return nil, err
	}
	s, err := yamux.Client(newConn(ws), opts.yamux())
	if err != nil {
		_ = ws.Close()
		return nil, err
	}
	return session{s}, nil
}

// session adapts a yamux session to Session.
type session struct{ *yamux.Session }

func (s session) Accept() (net.Conn, error) { return s.Session.AcceptStream() }

func (s session) Open(ctx context.Context) (net.Conn, error) {
	type result struct {
		conn net.Conn
		err  error
	}
	done := make(chan result, 1)
	go func() {
		c, err := s.Session.OpenStream()
		done <- result{c, err}
	}()
	select {
	case r := <-done:
		return r.conn, r.err
	case <-ctx.Done():
		go func() { // a stream opened after giving up is closed, not leaked
			if r := <-done; r.conn != nil {
				r.conn.Close()
			}
		}()
		return nil, ctx.Err()
	}
}

func (s session) Done() <-chan struct{} { return s.Session.CloseChan() }
