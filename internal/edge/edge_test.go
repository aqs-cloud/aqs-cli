package edge

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/hashicorp/yamux"
)

func TestMain(m *testing.M) {
	backoffMin = 10 * time.Millisecond
	backoffMax = 50 * time.Millisecond
	dialTimeout = 300 * time.Millisecond
	os.Exit(m.Run())
}

// fakeEdge is a minimal Hubedge: hello, authenticate, then yamux Client.
type fakeEdge struct {
	srv      *httptest.Server
	sessions chan *yamux.Session
	mu       sync.Mutex
	auths    []authenticateMsg
	agents   []string // User-Agent headers
}

func newFakeEdge(t *testing.T) *fakeEdge {
	f := &fakeEdge{sessions: make(chan *yamux.Session, 16)}
	up := websocket.Upgrader{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		_ = ws.WriteJSON(helloMsg{Type: "hello", Protocol: 1, Server: "hubedge/test"})
		var auth authenticateMsg
		if err := ws.ReadJSON(&auth); err != nil {
			ws.Close()
			return
		}
		f.mu.Lock()
		f.auths = append(f.auths, auth)
		f.agents = append(f.agents, r.Header.Get("User-Agent"))
		f.mu.Unlock()
		switch auth.Token {
		case "hfec_bad":
			_ = ws.WriteJSON(controlMsg{Type: "error", Code: "unauthorized", Message: "unknown token"})
			ws.Close()
			return
		case "hfec_off":
			_ = ws.WriteJSON(controlMsg{Type: "error", Code: "disabled", Message: "connector disabled"})
			ws.Close()
			return
		}
		_ = ws.WriteJSON(controlMsg{Type: "authenticated", ConnectorID: "edc_test", SessionID: "s1",
			Assignments: []Assignment{{ProxyID: "edp_1", OriginID: "edo_1", Target: "127.0.0.1:3000", Scheme: "http"}}})
		sess, err := yamux.Client(newWSConn(ws), nil)
		if err != nil {
			ws.Close()
			return
		}
		f.sessions <- sess
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeEdge) url() string { return "ws" + strings.TrimPrefix(f.srv.URL, "http") + "/v1/connect" }

func (f *fakeEdge) next(t *testing.T) *yamux.Session {
	t.Helper()
	select {
	case s := <-f.sessions:
		t.Cleanup(func() { s.Close() })
		return s
	case <-time.After(5 * time.Second):
		t.Fatal("no session")
		return nil
	}
}

func startRun(t *testing.T, opts Options) (cancel func(), done chan error) {
	t.Helper()
	ctx, c := context.WithCancel(context.Background())
	done = make(chan error, 1)
	go func() { done <- Run(ctx, opts) }()
	t.Cleanup(func() {
		c()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("Run after cancel: %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Error("Run did not stop on cancel")
		}
	})
	return c, done
}

func openStream(t *testing.T, s *yamux.Session, h streamHeader) (net.Conn, streamReply) {
	t.Helper()
	st, err := s.OpenStream()
	if err != nil {
		t.Fatal(err)
	}
	if err := writeLine(st, h); err != nil {
		t.Fatal(err)
	}
	var r streamReply
	_ = st.SetReadDeadline(time.Now().Add(5 * time.Second))
	if err := readLine(st, &r); err != nil {
		t.Fatal(err)
	}
	_ = st.SetReadDeadline(time.Time{})
	return st, r
}

func echoServer(t *testing.T) string {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() { defer c.Close(); _, _ = io.Copy(c, c) }()
		}
	}()
	return ln.Addr().String()
}

func TestHandshakeDialAndBytes(t *testing.T) {
	f := newFakeEdge(t)
	events := make(chan StreamEvent, 4)
	assigned := make(chan []Assignment, 4)
	startRun(t, Options{ConnectURL: f.url(), Token: "hfec_good", Version: "aqs/1.2.3", Sessions: 1,
		OnStream: func(e StreamEvent) { events <- e }, OnAssignments: func(a []Assignment) { assigned <- a }})
	s := f.next(t)

	f.mu.Lock()
	auth, ua := f.auths[0], f.agents[0]
	f.mu.Unlock()
	if auth.Type != "authenticate" || auth.Token != "hfec_good" || auth.Version != "aqs/1.2.3" ||
		auth.OS == "" || auth.Arch == "" || len(auth.AgentID) != 32 || ua != "aqs/1.2.3" {
		t.Fatalf("bad authenticate %+v ua=%q", auth, ua)
	}
	if a := <-assigned; len(a) != 1 || a[0].OriginID != "edo_1" {
		t.Fatalf("initial assignments %+v", a)
	}

	addr := echoServer(t)
	st, r := openStream(t, s, streamHeader{Type: "dial", Address: addr, ProxyID: "edp_1", OriginID: "edo_1"})
	if r.Type != "connected" {
		t.Fatalf("reply %+v", r)
	}
	if _, err := st.Write([]byte("hello edge")); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 10)
	if _, err := io.ReadFull(st, buf); err != nil || string(buf) != "hello edge" {
		t.Fatalf("echo %q %v", buf, err)
	}
	st.Close()
	select {
	case e := <-events:
		if e.ProxyID != "edp_1" || e.Target != addr || e.BytesIn != 10 || e.BytesOut != 10 || e.Err != "" {
			t.Fatalf("event %+v", e)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no stream event")
	}

	// assignments push and ping
	_, r = openStream(t, s, streamHeader{Type: "assignments", Assignments: []Assignment{{OriginID: "edo_2"}}})
	if r.Type != "ok" {
		t.Fatalf("assignments reply %+v", r)
	}
	if a := <-assigned; len(a) != 1 || a[0].OriginID != "edo_2" {
		t.Fatalf("pushed assignments %+v", a)
	}
	if _, r = openStream(t, s, streamHeader{Type: "ping"}); r.Type != "pong" {
		t.Fatalf("ping reply %+v", r)
	}
	if _, r = openStream(t, s, streamHeader{Type: "bogus"}); r.Type != "error" {
		t.Fatalf("unknown reply %+v", r)
	}
}

func TestNotAllowedAndAllow(t *testing.T) {
	f := newFakeEdge(t)
	startRun(t, Options{ConnectURL: f.url(), Token: "hfec_good", Sessions: 1})
	s := f.next(t)
	if _, r := openStream(t, s, streamHeader{Type: "dial", Address: "192.168.77.10:80"}); r.Type != "error" || r.Code != "not_allowed" {
		t.Fatalf("want not_allowed, got %+v", r)
	}

	f2 := newFakeEdge(t)
	startRun(t, Options{ConnectURL: f2.url(), Token: "hfec_good", Sessions: 1, Allow: []string{"192.168.0.0/16"}})
	s2 := f2.next(t)
	// Allowed: the agent tries to dial (and fails: refused/timeout), it does not refuse.
	if _, r := openStream(t, s2, streamHeader{Type: "dial", Address: "192.168.77.10:80"}); r.Type == "error" && r.Code == "not_allowed" {
		t.Fatalf("allowed target refused: %+v", r)
	}
}

func TestUnauthorizedStopsRun(t *testing.T) {
	f := newFakeEdge(t)
	for token, want := range map[string]error{"hfec_bad": ErrUnauthorized, "hfec_off": ErrDisabled} {
		done := make(chan error, 1)
		go func() { done <- Run(context.Background(), Options{ConnectURL: f.url(), Token: token}) }()
		select {
		case err := <-done:
			if !errors.Is(err, want) {
				t.Fatalf("%s: got %v want %v", token, err, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("%s: Run kept retrying", token)
		}
	}
}

func TestReconnectAfterDrop(t *testing.T) {
	f := newFakeEdge(t)
	startRun(t, Options{ConnectURL: f.url(), Token: "hfec_good", Sessions: 1})
	s := f.next(t)
	s.Close()
	s2 := f.next(t)
	if _, r := openStream(t, s2, streamHeader{Type: "ping"}); r.Type != "pong" {
		t.Fatalf("after reconnect: %+v", r)
	}
}

func TestTwoSessionsKept(t *testing.T) {
	f := newFakeEdge(t)
	var mu sync.Mutex
	var last State
	startRun(t, Options{ConnectURL: f.url(), Token: "hfec_good", OnState: func(s State) { mu.Lock(); last = s; mu.Unlock() }})
	f.next(t)
	f.next(t)
	deadline := time.Now().Add(5 * time.Second)
	for {
		mu.Lock()
		s := last
		mu.Unlock()
		if s.Connected == 2 && s.ConnectorID == "edc_test" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("state %+v", s)
		}
		time.Sleep(10 * time.Millisecond)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.auths[0].AgentID != f.auths[1].AgentID {
		t.Fatal("sessions must share agentId")
	}
	select {
	case <-f.sessions:
		t.Fatal("more than 2 sessions")
	case <-time.After(100 * time.Millisecond):
	}
}

func TestAllowlist(t *testing.T) {
	a, err := ParseAllow([]string{"10.0.0.0/8", "db.internal:5432", "nas.lan", "192.168.1.5"})
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]bool{
		"127.0.0.1:3000": true, "127.9.9.9:1": true, "[::1]:80": true, "localhost:8080": true, "LOCALHOST:1": true,
		"0.0.0.0:80": false, "[::]:80": false, "192.168.1.6:80": false, "example.com:443": false, "127.0.0.1": false,
		"10.2.3.4:22": true, "db.internal:5432": true, "db.internal:5433": false, "nas.lan:445": true,
		"192.168.1.5:9": true,
	}
	for addr, want := range cases {
		if got := a.Allowed(addr); got != want {
			t.Errorf("Allowed(%q) = %v, want %v", addr, got, want)
		}
	}
	empty, _ := ParseAllow(nil)
	if empty.Allowed("192.168.1.5:9") || !empty.Allowed("127.0.0.1:1") {
		t.Error("default allowlist must be loopback only")
	}
	for _, bad := range []string{"0.0.0.0/0", "0.0.0.0", "nope/33", "a b"} {
		if _, err := ParseAllow([]string{bad}); err == nil {
			t.Errorf("ParseAllow(%q) should fail", bad)
		}
	}
}
