package tunnel

import (
	"bufio"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/quic-go/quic-go"
)

// The handshake on a QUIC tunnel: the agent opens the first stream and writes
// its credential on one line, followed by " switch" when it is moving from a
// tunnel it holds over TCP; the relay answers "OK" or "REFUSED <status>
// <reason>" on one line and closes the stream. Every later stream is the
// relay's, carrying one forwarded request. A relay that does not know the
// word takes the line for a credential it does not know, and refuses it.
const (
	handshakeLimit = 4 << 10 // the longest line either side reads
	answerOK       = "OK"
	answerRefused  = "REFUSED"
	askSwitch      = " switch"
)

// QUICListener accepts agents' tunnels over QUIC.
type QUICListener struct {
	ln        *quic.Listener
	transport *quic.Transport
}

// Pending is an agent that has presented its credential and waits to be
// admitted or refused. Check Credential the way the WebSocket path checks its
// bearer token.
type Pending struct {
	Credential string
	Switch     bool // the agent holds a tunnel over TCP and asks to move from it
	conn       *quic.Conn
	control    *quic.Stream
}

// QUIC's defaults are shorter than TCP's: no reset from the peer's kernel
// tells a QUIC agent that its relay died, so it learns it from the idle
// timeout, or sooner from the restarted relay's stateless reset.
const (
	DefaultQUICKeepAliveInterval = 5 * time.Second
	DefaultQUICKeepAliveTimeout  = 10 * time.Second
)

func (o Options) quic() *quic.Config {
	interval, timeout := o.KeepAliveInterval, o.KeepAliveTimeout
	if interval == 0 {
		interval = DefaultQUICKeepAliveInterval
	}
	if timeout == 0 {
		timeout = DefaultQUICKeepAliveTimeout
	}
	return &quic.Config{
		KeepAlivePeriod:      interval,
		MaxIdleTimeout:       interval + timeout, // as on TCP: a silent peer is gone after both
		HandshakeIdleTimeout: handshakeTimeout,
	}
}

// withALPN returns a copy of tlsConf offering only this tunnel's protocol.
func withALPN(tlsConf *tls.Config) *tls.Config {
	c := tlsConf.Clone()
	c.NextProtos = []string{Protocol}
	return c
}

// ListenQUIC listens for tunnels on the UDP address addr, with tlsConf's
// certificate. QUIC always runs TLS, so the agent always checks the relay.
//
// Its stateless reset key comes from the certificate's private key, so it is
// the same after a restart: a relay that crashed and came back resets the
// tunnels its earlier self held as soon as their agents send anything, and
// they dial again at once rather than after the idle timeout.
func ListenQUIC(addr string, tlsConf *tls.Config, opts Options) (*QUICListener, error) {
	conn, err := net.ListenPacket("udp", addr)
	if err != nil {
		return nil, err
	}
	transport := &quic.Transport{Conn: conn, StatelessResetKey: resetKey(tlsConf)}
	ln, err := transport.Listen(withALPN(tlsConf), opts.quic())
	if err != nil {
		_ = transport.Close()
		_ = conn.Close()
		return nil, err
	}
	return &QUICListener{ln: ln, transport: transport}, nil
}

// resetKey derives a stateless reset key from the first certificate's private
// key, or returns nil when there is none to derive it from.
func resetKey(tlsConf *tls.Config) *quic.StatelessResetKey {
	if len(tlsConf.Certificates) == 0 {
		return nil
	}
	der, err := x509.MarshalPKCS8PrivateKey(tlsConf.Certificates[0].PrivateKey)
	if err != nil {
		return nil
	}
	mac := hmac.New(sha256.New, der)
	mac.Write([]byte("lfm-tunnel stateless reset key"))
	var key quic.StatelessResetKey
	copy(key[:], mac.Sum(nil))
	return &key
}

// Accept waits for the next agent and reads its credential. An agent that
// sends no credential within the handshake timeout is dropped, and Accept
// goes on to the next.
func (l *QUICListener) Accept(ctx context.Context) (*Pending, error) {
	for {
		conn, err := l.ln.Accept(ctx)
		if err != nil {
			return nil, err
		}
		p, err := readCredential(ctx, conn)
		if err != nil {
			_ = conn.CloseWithError(0, "no credential")
			continue
		}
		return p, nil
	}
}

func readCredential(ctx context.Context, conn *quic.Conn) (*Pending, error) {
	ctx, cancel := context.WithTimeout(ctx, handshakeTimeout)
	defer cancel()
	control, err := conn.AcceptStream(ctx)
	if err != nil {
		return nil, err
	}
	_ = control.SetReadDeadline(time.Now().Add(handshakeTimeout))
	line, err := readLine(control)
	if err != nil {
		return nil, err
	}
	_ = control.SetReadDeadline(time.Time{})
	credential, moving := strings.CutSuffix(line, askSwitch)
	return &Pending{Credential: credential, Switch: moving, conn: conn, control: control}, nil
}

// Addr is the address the listener is on.
func (l *QUICListener) Addr() net.Addr { return l.ln.Addr() }

// Close stops listening, and ends the tunnels it accepted.
func (l *QUICListener) Close() error {
	err := l.ln.Close()
	if cerr := l.transport.Close(); err == nil {
		err = cerr
	}
	if cerr := l.transport.Conn.Close(); err == nil && !errors.Is(cerr, net.ErrClosed) {
		err = cerr
	}
	return err
}

// Remote is the agent's address, for logs.
func (p *Pending) Remote() string { return p.conn.RemoteAddr().String() }

// Admit accepts the agent's tunnel.
func (p *Pending) Admit() (Session, error) {
	if _, err := io.WriteString(p.control, answerOK+"\n"); err != nil {
		_ = p.conn.CloseWithError(0, "")
		return nil, err
	}
	_ = p.control.Close()
	return quicSession{p.conn}, nil
}

// Refuse turns the agent away with an HTTP-like status and a reason.
func (p *Pending) Refuse(status int, message string) {
	_, _ = fmt.Fprintf(p.control, "%s %d %s\n", answerRefused, status, strings.ReplaceAll(message, "\n", " "))
	_ = p.control.Close()
	// Close the connection only once the agent has read the answer and closed
	// its side of the stream, or after a second: closing at once can lose it.
	_ = p.control.SetReadDeadline(time.Now().Add(time.Second))
	_, _ = io.Copy(io.Discard, p.control)
	_ = p.conn.CloseWithError(0, "refused")
}

// DialQUIC opens a tunnel to the UDP address addr, presenting credential,
// and checking the relay against tlsConf.
func DialQUIC(ctx context.Context, addr string, tlsConf *tls.Config, credential string, opts Options) (Session, error) {
	conn, err := quic.DialAddr(ctx, addr, withALPN(tlsConf), opts.quic())
	if err != nil {
		return nil, err
	}
	line := credential
	if opts.Switch {
		line += askSwitch
	}
	answer, err := handshake(ctx, conn, line)
	if err != nil {
		_ = conn.CloseWithError(0, "")
		return nil, err
	}
	if answer == answerOK {
		return quicSession{conn}, nil
	}
	_ = conn.CloseWithError(0, "")
	return nil, refusedFrom(answer)
}

func handshake(ctx context.Context, conn *quic.Conn, line string) (string, error) {
	control, err := conn.OpenStreamSync(ctx)
	if err != nil {
		return "", err
	}
	defer control.Close()
	if _, err := io.WriteString(control, line+"\n"); err != nil {
		return "", err
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = control.SetReadDeadline(deadline)
	} else {
		_ = control.SetReadDeadline(time.Now().Add(handshakeTimeout))
	}
	return readLine(control)
}

func refusedFrom(answer string) error {
	rest, ok := strings.CutPrefix(answer, answerRefused+" ")
	if !ok {
		return fmt.Errorf("the relay answered the tunnel handshake with %q", answer)
	}
	code, reason, _ := strings.Cut(rest, " ")
	status, err := strconv.Atoi(code)
	if err != nil {
		return fmt.Errorf("the relay answered the tunnel handshake with %q", answer)
	}
	return &Refused{Status: status, Message: reason}
}

func readLine(r io.Reader) (string, error) {
	line, err := bufio.NewReaderSize(io.LimitReader(r, handshakeLimit), 256).ReadString('\n')
	if err != nil && !(errors.Is(err, io.EOF) && line != "") {
		return "", err
	}
	return strings.TrimSpace(line), nil
}

// quicSession adapts a QUIC connection to Session.
type quicSession struct{ conn *quic.Conn }

func (s quicSession) Accept() (net.Conn, error) {
	stream, err := s.conn.AcceptStream(context.Background())
	if err != nil {
		return nil, err
	}
	return streamConn{stream, s.conn}, nil
}

func (s quicSession) Open(ctx context.Context) (net.Conn, error) {
	stream, err := s.conn.OpenStreamSync(ctx)
	if err != nil {
		return nil, err
	}
	return streamConn{stream, s.conn}, nil
}

func (s quicSession) Close() error          { return s.conn.CloseWithError(0, "") }
func (s quicSession) Addr() net.Addr        { return s.conn.LocalAddr() }
func (s quicSession) Done() <-chan struct{} { return s.conn.Context().Done() }

// streamConn adapts a QUIC stream to net.Conn. CloseWrite ends what this side
// sends; Close ends both directions.
type streamConn struct {
	*quic.Stream
	conn *quic.Conn
}

func (c streamConn) CloseWrite() error { return c.Stream.Close() }

func (c streamConn) Close() error {
	c.Stream.CancelRead(0)
	return c.Stream.Close()
}

func (c streamConn) LocalAddr() net.Addr  { return c.conn.LocalAddr() }
func (c streamConn) RemoteAddr() net.Addr { return c.conn.RemoteAddr() }
