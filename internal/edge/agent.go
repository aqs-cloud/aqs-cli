package edge

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/hashicorp/yamux"
)

// Options configures Run.
type Options struct {
	ConnectURL    string   // wss://connect.rw1.aqscloud.online/v1/connect
	Token         string   // hfec_...
	Version       string   // "aqs/x.y.z"
	Allow         []string // extra allowed targets: host:port, host, or CIDR; loopback always allowed
	Sessions      int      // default 2
	Log           func(format string, args ...any)
	OnState       func(State)
	OnAssignments func([]Assignment)
	OnStream      func(StreamEvent)
}

// State is reported through Options.OnState whenever it changes.
type State struct {
	ConnectorID string
	Connected   int // live sessions
	LastError   string
}

// StreamEvent reports one finished dial stream (or a refused one).
// BytesIn is bytes received from Hubedge and written to the target;
// BytesOut is bytes read from the target and sent back to Hubedge.
type StreamEvent struct {
	At                        time.Time
	ProxyID, OriginID, Target string
	BytesIn, BytesOut         int64
	Duration                  time.Duration
	Err                       string
}

// Fatal errors: Run returns them (possibly wrapped with the server message;
// test with errors.Is) without retrying.
var (
	ErrUnauthorized = errors.New("connector token rejected (unauthorized)")
	ErrDisabled     = errors.New("connector is disabled")
)

// Tunables (vars so tests can shrink them).
var (
	backoffMin       = time.Second
	backoffMax       = 30 * time.Second
	handshakeTimeout = 15 * time.Second
	dialTimeout      = 5 * time.Second
	keepAlive        = 20 * time.Second
)

// agentID is random per process; every session of this process shares it.
var agentID = func() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}()

type agent struct {
	opts  Options
	allow *Allowlist

	mu    sync.Mutex
	state State
}

// Run keeps opts.Sessions sessions to Hubedge alive, reconnecting each with
// backoff 1s→30s plus jitter. It returns ErrUnauthorized or ErrDisabled at
// once (no retry), and nil when ctx is cancelled.
func Run(ctx context.Context, opts Options) error {
	if opts.ConnectURL == "" {
		return errors.New("edge: connect URL is required")
	}
	if opts.Token == "" {
		return errors.New("edge: connector token is required")
	}
	if opts.Sessions <= 0 {
		opts.Sessions = 2
	}
	if opts.Version == "" {
		opts.Version = "aqs/dev"
	} else if !strings.HasPrefix(opts.Version, "aqs/") {
		opts.Version = "aqs/" + opts.Version
	}
	allow, err := ParseAllow(opts.Allow)
	if err != nil {
		return err
	}
	a := &agent{opts: opts, allow: allow}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	fatal := make(chan error, opts.Sessions)
	var wg sync.WaitGroup
	for i := 0; i < opts.Sessions; i++ {
		wg.Add(1)
		go func(slot int) {
			defer wg.Done()
			if err := a.loop(ctx, slot); err != nil {
				fatal <- err
				cancel()
			}
		}(i)
	}
	wg.Wait()
	select {
	case err := <-fatal:
		return err
	default:
		return nil
	}
}

func (a *agent) logf(format string, args ...any) {
	if a.opts.Log != nil {
		a.opts.Log(format, args...)
	}
}

func (a *agent) update(fn func(*State)) {
	a.mu.Lock()
	fn(&a.state)
	s := a.state
	if a.opts.OnState != nil {
		a.opts.OnState(s) // under the lock so callers see states in order
	}
	a.mu.Unlock()
}

func (a *agent) assignments(list []Assignment) {
	if a.opts.OnAssignments != nil {
		a.opts.OnAssignments(list)
	}
}

// loop runs one session slot until ctx ends or a fatal error.
func (a *agent) loop(ctx context.Context, slot int) error {
	backoff := backoffMin
	for {
		authed, err := a.session(ctx, slot)
		if ctx.Err() != nil {
			return nil
		}
		if errors.Is(err, ErrUnauthorized) || errors.Is(err, ErrDisabled) {
			a.update(func(s *State) { s.LastError = err.Error() })
			return err
		}
		if err != nil {
			a.logf("edge: session %d: %v", slot+1, err)
			a.update(func(s *State) { s.LastError = err.Error() })
		}
		if authed {
			backoff = backoffMin
		}
		wait := backoff + jitter(backoff/4)
		if backoff *= 2; backoff > backoffMax {
			backoff = backoffMax
		}
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			t.Stop()
			return nil
		case <-t.C:
		}
	}
}

func jitter(max time.Duration) time.Duration {
	if max <= 0 {
		return 0
	}
	n, err := rand.Int(rand.Reader, big.NewInt(int64(max)))
	if err != nil {
		return 0
	}
	return time.Duration(n.Int64())
}

// session runs one WebSocket+yamux session. authed reports whether the
// handshake succeeded (backoff then restarts from the minimum).
func (a *agent) session(ctx context.Context, slot int) (authed bool, err error) {
	dialer := websocket.Dialer{
		Proxy:            http.ProxyFromEnvironment,
		HandshakeTimeout: handshakeTimeout,
	}
	hdr := http.Header{"User-Agent": {a.opts.Version}}
	ws, resp, err := dialer.DialContext(ctx, a.opts.ConnectURL, hdr)
	if err != nil {
		if resp != nil {
			return false, fmt.Errorf("connect: %v (HTTP %d)", err, resp.StatusCode)
		}
		return false, fmt.Errorf("connect: %w", err)
	}
	defer ws.Close()

	stop := context.AfterFunc(ctx, func() { _ = ws.Close() })
	defer stop()

	_ = ws.SetReadDeadline(time.Now().Add(handshakeTimeout))
	var hello helloMsg
	if err := ws.ReadJSON(&hello); err != nil {
		return false, fmt.Errorf("read hello: %w", err)
	}
	if hello.Type != "hello" {
		return false, fmt.Errorf("unexpected first message %q", hello.Type)
	}
	if hello.Protocol != protocolVersion {
		return false, fmt.Errorf("server speaks protocol %d, this aqs speaks %d (update aqs)", hello.Protocol, protocolVersion)
	}
	host, _ := os.Hostname()
	_ = ws.SetWriteDeadline(time.Now().Add(handshakeTimeout))
	if err := ws.WriteJSON(authenticateMsg{
		Type: "authenticate", Token: a.opts.Token, Version: a.opts.Version,
		OS: runtime.GOOS, Arch: runtime.GOARCH, Hostname: host, AgentID: agentID,
	}); err != nil {
		return false, fmt.Errorf("send authenticate: %w", err)
	}
	var reply controlMsg
	if err := ws.ReadJSON(&reply); err != nil {
		return false, fmt.Errorf("read authentication reply: %w", err)
	}
	switch reply.Type {
	case "authenticated":
	case "error":
		switch reply.Code {
		case "unauthorized":
			return false, wrapMsg(ErrUnauthorized, reply.Message)
		case "disabled":
			return false, wrapMsg(ErrDisabled, reply.Message)
		}
		return false, fmt.Errorf("server refused session: %s: %s", reply.Code, reply.Message)
	default:
		return false, fmt.Errorf("unexpected authentication reply %q", reply.Type)
	}
	_ = ws.SetReadDeadline(time.Time{})
	_ = ws.SetWriteDeadline(time.Time{})

	cfg := yamux.DefaultConfig()
	cfg.KeepAliveInterval = keepAlive
	cfg.ConnectionWriteTimeout = 15 * time.Second
	cfg.LogOutput = io.Discard
	sess, err := yamux.Server(newWSConn(ws), cfg)
	if err != nil {
		return true, fmt.Errorf("yamux: %w", err)
	}
	defer sess.Close()
	stopSess := context.AfterFunc(ctx, func() { _ = sess.Close() })
	defer stopSess()

	a.logf("edge: session %d connected as %s (session %s)", slot+1, reply.ConnectorID, reply.SessionID)
	a.update(func(s *State) {
		s.ConnectorID = reply.ConnectorID
		s.Connected++
		s.LastError = ""
	})
	defer a.update(func(s *State) { s.Connected-- })
	a.assignments(reply.Assignments)

	var wg sync.WaitGroup
	defer wg.Wait()
	sctx, scancel := context.WithCancel(ctx) // ends this session's streams
	defer scancel()
	for {
		st, err := sess.AcceptStream()
		if err != nil {
			if ctx.Err() != nil {
				return true, nil
			}
			return true, errors.New("session closed by server")
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			a.handleStream(sctx, st)
		}()
	}
}

func wrapMsg(base error, msg string) error {
	if msg == "" {
		return base
	}
	return fmt.Errorf("%w: %s", base, msg)
}

func (a *agent) handleStream(ctx context.Context, st net.Conn) {
	defer st.Close()
	_ = st.SetReadDeadline(time.Now().Add(handshakeTimeout))
	var h streamHeader
	if err := readLine(st, &h); err != nil {
		return
	}
	_ = st.SetReadDeadline(time.Time{})
	switch h.Type {
	case "dial":
		a.handleDial(ctx, st, h)
	case "assignments":
		a.assignments(h.Assignments)
		_ = writeLine(st, streamReply{Type: "ok"})
	case "ping":
		_ = writeLine(st, streamReply{Type: "pong"})
	default:
		_ = writeLine(st, streamReply{Type: "error", Code: "unsupported", Message: "unknown stream type " + h.Type})
	}
}

func (a *agent) handleDial(ctx context.Context, st net.Conn, h streamHeader) {
	start := time.Now()
	ev := StreamEvent{At: start, ProxyID: h.ProxyID, OriginID: h.OriginID, Target: h.Address}
	report := func() {
		ev.Duration = time.Since(start)
		if a.opts.OnStream != nil {
			a.opts.OnStream(ev)
		}
	}
	fail := func(code, msg string) {
		_ = writeLine(st, streamReply{Type: "error", Code: code, Message: msg})
		ev.Err = code + ": " + msg
		report()
	}
	if !a.allow.Allowed(h.Address) {
		fail("not_allowed", h.Address+" is not allowed by this connector (use --allow)")
		return
	}
	d := net.Dialer{Timeout: dialTimeout}
	tc, err := d.DialContext(ctx, "tcp", h.Address)
	if err != nil {
		fail(dialCode(err), err.Error())
		return
	}
	if h.TLS {
		sni := h.ServerName
		if sni == "" {
			sni, _, _ = net.SplitHostPort(h.Address)
		}
		tlsConn := tls.Client(tc, &tls.Config{ServerName: sni, InsecureSkipVerify: !h.TLSVerify})
		hctx, cancel := context.WithTimeout(ctx, dialTimeout)
		err := tlsConn.HandshakeContext(hctx)
		cancel()
		if err != nil {
			tc.Close()
			fail(dialCode(err), "tls: "+err.Error())
			return
		}
		tc = tlsConn
	}
	defer tc.Close()
	stop := context.AfterFunc(ctx, func() { _ = tc.Close(); _ = st.Close() })
	defer stop()
	if err := writeLine(st, streamReply{Type: "connected"}); err != nil {
		ev.Err = err.Error()
		report()
		return
	}
	ev.BytesIn, ev.BytesOut, err = splice(st, tc)
	if err != nil {
		ev.Err = err.Error()
	}
	report()
}

func dialCode(err error) string {
	var ne net.Error
	if errors.Is(err, context.DeadlineExceeded) || errors.As(err, &ne) && ne.Timeout() {
		return "timeout"
	}
	return "refused"
}

type closeWriter interface{ CloseWrite() error }

// splice copies both ways until the target is done, half-closing where it can.
func splice(st, tc net.Conn) (in, out int64, err error) {
	done := make(chan struct{})
	var inErr error
	go func() {
		defer close(done)
		in, inErr = io.Copy(tc, st)
		if cw, ok := tc.(closeWriter); ok && inErr == nil {
			_ = cw.CloseWrite()
		} else {
			_ = tc.Close()
		}
	}()
	out, outErr := io.Copy(st, tc)
	_ = st.Close() // yamux: sends FIN, reads still allowed
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		_ = st.SetReadDeadline(time.Now())
		<-done
	}
	_ = tc.Close()
	for _, e := range []error{outErr, inErr} {
		if e != nil && !errors.Is(e, net.ErrClosed) && !errors.Is(e, io.EOF) &&
			!errors.Is(e, yamux.ErrStreamClosed) && !errors.Is(e, yamux.ErrTimeout) {
			return in, out, e
		}
	}
	return in, out, nil
}
