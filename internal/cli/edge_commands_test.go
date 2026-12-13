package cli

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"aqs-cli/internal/edge"
)

const edgeTestBase = "/api/v1/projects/gpj_web/edge"
const edgeTestToken = "hfec_abcd1234_SECRETsecretSECRETsecretSECRETsecret0123"

func edgeTestProxy(id, label, protocol string) map[string]any {
	proxy := map[string]any{
		"id": id, "projectId": "gpj_web", "regionId": "reg_kgl1", "name": label, "label": label,
		"protocol": protocol, "status": "active", "pausedReason": nil, "revision": 1, "lastSyncError": nil,
		"publicTcpPort": nil, "expiresAt": nil, "quick": false, "createdAt": "2026-12-12T08:00:00Z",
		"hosts": []map[string]any{{"id": "edh_1", "hostname": label + ".edge.rw1.aqscloud.online", "kind": "managed", "status": "active"}},
		"origins": []map[string]any{{"id": "edo_1", "kind": "connector", "name": "", "tier": "primary", "weight": 100, "enabled": true, "drain": false,
			"config": map[string]any{"connectorId": "edc_1", "target": "127.0.0.1:3000", "scheme": "http"}}},
	}
	if protocol == "http" {
		proxy["publicUrl"] = "https://" + label + ".edge.rw1.aqscloud.online"
	} else {
		proxy["publicTcpPort"] = 40123
		proxy["publicTcpAddress"] = "tcp.rw1.aqscloud.online:40123"
		proxy["hosts"] = []map[string]any{}
	}
	return proxy
}

func setupEdgeTest(t *testing.T) rtTestEnv {
	t.Helper()
	env := setupRealtimeTest(t)
	origRun, origCtx, origPoll, origNow := edgeAgentRun, edgeRunContext, edgePollInterval, edgeNow
	t.Cleanup(func() { edgeAgentRun, edgeRunContext, edgePollInterval, edgeNow = origRun, origCtx, origPoll, origNow })
	edgePollInterval = time.Millisecond
	edgeNow = func() time.Time { return time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC) }
	t.Setenv("AQS_EDGE_TOKEN", "")
	t.Setenv("AQS_EDGE_CONNECT_URL", "")
	env.dash.ok("GET", "/api/v1/global-projects", map[string]any{"enabled": true, "items": []map[string]any{{
		"id": "gpj_web", "kind": "global", "name": "web", "status": "active",
		"regions": []map[string]any{{"id": "reg_kgl1", "name": "Kigali"}},
	}}})
	env.dash.ok("GET", edgeTestBase+"/proxies", map[string]any{"proxies": []map[string]any{
		edgeTestProxy("edp_aaaaaaaaaaaaaaaaaaaaaaaa", "demo", "http"),
		edgeTestProxy("edp_bbbbbbbbbbbbbbbbbbbbbbbb", "ssh-box", "tcp"),
	}})
	env.dash.ok("GET", edgeTestBase+"/connectors", map[string]any{"connectors": []map[string]any{
		{"id": "edc_office", "name": "office-pc", "regionId": "reg_kgl1", "enabled": true, "sessions": []any{}},
	}})
	return env
}

// ---------------------------------------------------------------------------
// Parsing and request bodies
// ---------------------------------------------------------------------------

func TestEdgeNormalizeTarget(t *testing.T) {
	cases := map[string]string{"3000": "127.0.0.1:3000", ":8080": "127.0.0.1:8080", "192.168.1.5:80": "192.168.1.5:80", "localhost:5173": "localhost:5173", "[::1]:22": "[::1]:22"}
	for in, want := range cases {
		got, err := normalizeEdgeTarget(in)
		if err != nil || got != want {
			t.Fatalf("normalizeEdgeTarget(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "0", "70000", "http://localhost:3000", "abc"} {
		if _, err := normalizeEdgeTarget(bad); err == nil {
			t.Fatalf("normalizeEdgeTarget(%q) accepted", bad)
		}
	}
}

func TestEdgeParseQuickOptions(t *testing.T) {
	opts, f, err := parseEdgeQuickOptions("http", []string{"3000", "--allow", "10.0.0.0/8,db:5432", "--allow=nas", "--https-origin", "-p", "web", "--expires", "8h"})
	if err != nil {
		t.Fatalf("parse error = %v", err)
	}
	want := edgeQuickOptions{Protocol: "http", Target: "127.0.0.1:3000", HTTPSOrigin: true, Allow: []string{"10.0.0.0/8", "db:5432", "nas"}, Expires: "8h"}
	if !reflect.DeepEqual(opts, want) || *f.project != "web" {
		t.Fatalf("opts = %+v project=%q", opts, *f.project)
	}
	for _, args := range [][]string{
		{"3000", "--no-warning"},
		{"3000", "--expires", "3d"},
		{},
		{"3000", "4000"},
	} {
		if _, _, err := parseEdgeQuickOptions("http", args); err == nil {
			t.Fatalf("parseEdgeQuickOptions(%q) accepted", args)
		}
	}
	if _, _, err := parseEdgeQuickOptions("http", []string{"3000", "--no-warning"}); err == nil || !strings.Contains(err.Error(), "warning page") {
		t.Fatalf("--no-warning error = %v", err)
	}
	for _, args := range [][]string{{"3000", "--label", "demo"}, {"3000", "--label=demo"}, {"-label", "demo", "3000"}} {
		if _, _, err := parseEdgeQuickOptions("http", args); err == nil || !strings.Contains(err.Error(), "addresses are picked automatically") {
			t.Fatalf("parseEdgeQuickOptions(%q) error = %v", args, err)
		}
	}
	if _, _, err := parseEdgeQuickOptions("tcp", []string{"22", "--https-origin"}); err == nil {
		t.Fatal("tcp --https-origin accepted")
	}
}

func edgeBodyJSON(t *testing.T, value any) map[string]any {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	_ = json.Unmarshal(encoded, &out)
	return out
}

func TestEdgeQuickRequestBodies(t *testing.T) {
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	httpInput, err := buildEdgeQuickInput(edgeQuickOptions{Protocol: "http", Target: "127.0.0.1:3000", Expires: "1h"}, "reg_kgl1", now)
	if err != nil {
		t.Fatal(err)
	}
	wantHTTP := map[string]any{
		"regionId": "reg_kgl1", "protocol": "http", "quick": true, "quickConnector": true,
		"expiresAt": "2026-12-12T11:00:00Z",
		"origins": []any{map[string]any{"kind": "connector", "tier": "primary", "weight": float64(100),
			"config": map[string]any{"type": "connector", "connectorId": "", "target": "127.0.0.1:3000", "scheme": "http", "tlsVerify": false}}},
	}
	if got := edgeBodyJSON(t, httpInput); !reflect.DeepEqual(got, wantHTTP) {
		t.Fatalf("http body = %#v\nwant %#v", got, wantHTTP)
	}
	httpsInput, _ := buildEdgeQuickInput(edgeQuickOptions{Protocol: "http", Target: "127.0.0.1:8443", HTTPSOrigin: true, Expires: "never"}, "reg_kgl1", now)
	got := edgeBodyJSON(t, httpsInput)
	if _, has := got["expiresAt"]; has {
		t.Fatalf("never should omit expiresAt: %#v", got)
	}
	if _, has := got["label"]; has {
		t.Fatalf("label should never be sent: %#v", got)
	}
	if scheme := got["origins"].([]any)[0].(map[string]any)["config"].(map[string]any)["scheme"]; scheme != "https" {
		t.Fatalf("https origin scheme = %v", scheme)
	}
	tcpInput, _ := buildEdgeQuickInput(edgeQuickOptions{Protocol: "tcp", Target: "127.0.0.1:22"}, "reg_kgl1", now)
	got = edgeBodyJSON(t, tcpInput)
	origin := got["origins"].([]any)[0].(map[string]any)
	if got["protocol"] != "tcp" || got["quick"] != true || got["quickConnector"] != true || origin["config"].(map[string]any)["scheme"] != "tcp" {
		t.Fatalf("tcp body = %#v", got)
	}
}

func TestEdgeCreateRequestBodies(t *testing.T) {
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	opts, _, err := parseEdgeCreateOptions([]string{"--origin", "http://1.2.3.4:8080"})
	if err != nil {
		t.Fatal(err)
	}
	input, err := buildEdgeCreateInput(opts, "reg_kgl1", "", now)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"regionId": "reg_kgl1", "protocol": "http",
		"origins": []any{map[string]any{"kind": "address", "tier": "primary", "weight": float64(100),
			"config": map[string]any{"type": "address", "scheme": "http", "host": "1.2.3.4", "port": float64(8080), "tlsVerify": false}}},
	}
	if got := edgeBodyJSON(t, input); !reflect.DeepEqual(got, want) {
		t.Fatalf("address body = %#v\nwant %#v", got, want)
	}
	opts, _, err = parseEdgeCreateOptions([]string{"--protocol", "tcp", "--connector", "office-pc", "--target", "5432"})
	if err != nil {
		t.Fatal(err)
	}
	input, _ = buildEdgeCreateInput(opts, "reg_kgl1", "edc_office", now)
	config := edgeBodyJSON(t, input)["origins"].([]any)[0].(map[string]any)["config"]
	if want := map[string]any{"type": "connector", "connectorId": "edc_office", "target": "127.0.0.1:5432", "scheme": "tcp", "tlsVerify": false}; !reflect.DeepEqual(config, want) {
		t.Fatalf("connector config = %#v", config)
	}
	for _, args := range [][]string{
		{"--label", "x"},
		{"--origin", "http://a:1", "--connector", "c", "--target", "1"},
		{"--connector", "c"},
		{"--origin", "1.2.3.4:80", "--target", "3000"},
		{"--protocol", "udp", "--origin", "1.2.3.4:80"},
	} {
		if _, _, err := parseEdgeCreateOptions(args); err == nil {
			t.Fatalf("parseEdgeCreateOptions(%q) accepted", args)
		}
	}
	if _, _, err := parseEdgeCreateOptions([]string{"--label", "api", "--origin", "http://1.2.3.4:8080"}); err == nil || !strings.Contains(err.Error(), "addresses are picked automatically") {
		t.Fatalf("create --label error = %v", err)
	}
	if _, err := parseEdgeAddressOrigin("http://1.2.3.4:22", "tcp"); err == nil {
		t.Fatal("http origin accepted for tcp proxy")
	}
	if cfg, err := parseEdgeAddressOrigin("1.2.3.4:22", "tcp"); err != nil || cfg["scheme"] != "tcp" || cfg["port"] != 22 {
		t.Fatalf("tcp origin = %v, %v", cfg, err)
	}
}

func TestEdgeAgentAllowAddsRemoteTarget(t *testing.T) {
	if got := edgeAgentAllow("127.0.0.1:3000", []string{"x"}); !reflect.DeepEqual(got, []string{"x"}) {
		t.Fatalf("loopback allow = %q", got)
	}
	if got := edgeAgentAllow("192.168.1.5:80", nil); !reflect.DeepEqual(got, []string{"192.168.1.5:80"}) {
		t.Fatalf("remote allow = %q", got)
	}
}

func TestEdgeParseRunOptions(t *testing.T) {
	t.Setenv("AQS_EDGE_TOKEN", "")
	t.Setenv("AQS_EDGE_CONNECT_URL", "")
	if _, err := parseEdgeRunOptions(nil); err == nil {
		t.Fatal("missing token accepted")
	}
	if _, err := parseEdgeRunOptions([]string{"--token", "nope"}); err == nil {
		t.Fatal("bad token accepted")
	}
	opts, err := parseEdgeRunOptions([]string{"--token", edgeTestToken, "--allow", "10.0.0.5:80"})
	if err != nil || opts.ConnectURL != edgeDefaultConnectURL || !reflect.DeepEqual(opts.Allow, []string{"10.0.0.5:80"}) {
		t.Fatalf("opts = %+v, %v", opts, err)
	}
	t.Setenv("AQS_EDGE_TOKEN", edgeTestToken)
	t.Setenv("AQS_EDGE_CONNECT_URL", "wss://connect.example.test/v1/connect")
	opts, err = parseEdgeRunOptions(nil)
	if err != nil || opts.Token != edgeTestToken || opts.ConnectURL != "wss://connect.example.test/v1/connect" {
		t.Fatalf("env opts = %+v, %v", opts, err)
	}
	if _, err := parseEdgeRunOptions([]string{"--connect-url", "https://x"}); err == nil {
		t.Fatal("https connect url accepted")
	}
}

// ---------------------------------------------------------------------------
// Label-or-id resolution against a fake Dashboard
// ---------------------------------------------------------------------------

func TestEdgeResolveProxyByLabelOrID(t *testing.T) {
	env := setupEdgeTest(t)
	for _, ref := range []string{"demo", "DEMO", "edp_aaaaaaaaaaaaaaaaaaaaaaaa"} {
		proxy, err := resolveEdgeProxy("hf_test_token", "gpj_web", ref)
		if err != nil || proxy.ID != "edp_aaaaaaaaaaaaaaaaaaaaaaaa" {
			t.Fatalf("resolve(%q) = %s, %v", ref, proxy.ID, err)
		}
	}
	if _, err := resolveEdgeProxy("hf_test_token", "gpj_web", "dmeo"); err == nil || !strings.Contains(err.Error(), "Did you mean 'demo'") {
		t.Fatalf("typo error = %v", err)
	}
	env.dash.ok("POST", edgeTestBase+"/proxies/edp_bbbbbbbbbbbbbbbbbbbbbbbb/pause", map[string]any{"proxy": map[string]any{"id": "edp_bbbbbbbbbbbbbbbbbbbbbbbb", "status": "paused", "pausedReason": "user"}})
	mustRun(t, "edge", "pause", "ssh-box")
	if len(env.dash.find("POST", edgeTestBase+"/proxies/edp_bbbbbbbbbbbbbbbbbbbbbbbb/pause")) != 1 {
		t.Fatalf("pause not sent: %s", env.dash.allRaw())
	}
	if !strings.Contains(env.out.String(), "paused:user") {
		t.Fatalf("pause output = %q", env.out.String())
	}
}

func TestEdgeListAndGet(t *testing.T) {
	env := setupEdgeTest(t)
	env.dash.ok("GET", edgeTestBase+"/proxies/edp_bbbbbbbbbbbbbbbbbbbbbbbb", map[string]any{"proxy": edgeTestProxy("edp_bbbbbbbbbbbbbbbbbbbbbbbb", "ssh-box", "tcp")})
	mustRun(t, "edge", "list", "--project", "web")
	out := env.out.String()
	if !strings.Contains(out, "https://demo.edge.rw1.aqscloud.online") || !strings.Contains(out, "tcp.rw1.aqscloud.online:40123") {
		t.Fatalf("list output = %q", out)
	}
	mustRun(t, "edge", "get", "ssh-box")
	if !strings.Contains(env.out.String(), "URL       tcp.rw1.aqscloud.online:40123") {
		t.Fatalf("get output = %q", env.out.String())
	}
}

func TestEdgeDeleteNeedsYesNoninteractive(t *testing.T) {
	env := setupEdgeTest(t)
	if err := run([]string{"edge", "delete", "demo"}); err == nil || !strings.Contains(err.Error(), "--yes") {
		t.Fatalf("delete without --yes error = %v", err)
	}
	env.dash.ok("DELETE", edgeTestBase+"/proxies/edp_aaaaaaaaaaaaaaaaaaaaaaaa/delete", map[string]any{"deleted": true})
	mustRun(t, "edge", "delete", "demo", "--yes")
	if len(env.dash.find("DELETE", edgeTestBase+"/proxies/edp_aaaaaaaaaaaaaaaaaaaaaaaa/delete")) != 1 {
		t.Fatal("delete not sent")
	}
}

// ---------------------------------------------------------------------------
// Quick flow and token handling
// ---------------------------------------------------------------------------

func installEdgeQuickCreate(env rtTestEnv, protocol string) {
	proxy := edgeTestProxy("edp_qqqqqqqqqqqqqqqqqqqqqqqq", "quick-1", protocol)
	proxy["quick"] = true
	env.dash.ok("POST", edgeTestBase+"/proxies/create", map[string]any{
		"proxy": proxy,
		"connector": map[string]any{
			"connector": map[string]any{"id": "edc_quick", "name": "quick", "connectUrl": "wss://connect.example.test/v1/connect"},
			"token":     edgeTestToken,
		},
	})
	env.dash.ok("DELETE", edgeTestBase+"/proxies/edp_qqqqqqqqqqqqqqqqqqqqqqqq/delete", map[string]any{"deleted": true})
}

func stubEdgeAgent(t *testing.T, got *edge.Options) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	edgeRunContext = func() (context.Context, context.CancelFunc) { return ctx, cancel }
	edgeAgentRun = func(_ context.Context, opts edge.Options) error {
		*got = opts
		opts.OnState(edge.State{ConnectorID: "edc_quick", Connected: 2})
		opts.OnStream(edge.StreamEvent{At: time.Date(2026, 12, 12, 10, 1, 2, 0, time.UTC), Target: "127.0.0.1:3000", BytesIn: 512, BytesOut: 2048, Duration: 120 * time.Millisecond})
		opts.OnStream(edge.StreamEvent{Target: "127.0.0.1:3000", Err: "connection refused"})
		cancel() // Ctrl-C
		return context.Canceled
	}
}

func TestEdgeHTTPQuickFlowDeletesOnInterrupt(t *testing.T) {
	env := setupEdgeTest(t)
	installEdgeQuickCreate(env, "http")
	var agentOpts edge.Options
	stubEdgeAgent(t, &agentOpts)
	mustRun(t, "edge", "http", "3000")

	created := env.dash.find("POST", edgeTestBase+"/proxies/create")
	if len(created) != 1 || created[0].Body["quick"] != true || created[0].Body["regionId"] != "reg_kgl1" || created[0].Body["label"] != nil {
		t.Fatalf("create = %+v", created)
	}
	if agentOpts.Token != edgeTestToken || agentOpts.ConnectURL != "wss://connect.example.test/v1/connect" {
		t.Fatalf("agent opts token/url = %q %q", agentOpts.Token, agentOpts.ConnectURL)
	}
	if len(env.dash.find("DELETE", edgeTestBase+"/proxies/edp_qqqqqqqqqqqqqqqqqqqqqqqq/delete")) != 1 {
		t.Fatalf("quick proxy not deleted: %s", env.dash.allRaw())
	}
	out := env.out.String()
	if !strings.Contains(out, "https://quick-1.edge.rw1.aqscloud.online  →  127.0.0.1:3000") || !strings.Contains(out, "error: connection refused") || !strings.Contains(out, "120ms") {
		t.Fatalf("output = %q", out)
	}
	if strings.Contains(out+env.errOut.String(), edgeTestToken) {
		t.Fatal("connector token printed")
	}
}

func TestEdgeTCPQuickJSONNeverPrintsToken(t *testing.T) {
	env := setupEdgeTest(t)
	installEdgeQuickCreate(env, "tcp")
	var agentOpts edge.Options
	stubEdgeAgent(t, &agentOpts)
	mustRun(t, "edge", "tcp", "22", "--json")
	created := env.dash.find("POST", edgeTestBase+"/proxies/create")
	if len(created) != 1 || created[0].Body["protocol"] != "tcp" {
		t.Fatalf("create = %+v", created)
	}
	all := env.out.String() + env.errOut.String()
	if strings.Contains(all, edgeTestToken) || strings.Contains(all, "SECRETsecret") {
		t.Fatalf("token in --json output: %q", all)
	}
	lines := strings.Split(strings.TrimSpace(env.out.String()), "\n")
	var first map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &first); err != nil || first["type"] != "proxy" {
		t.Fatalf("first json line = %q (%v)", lines[0], err)
	}
	if urls := first["urls"].([]any); len(urls) != 1 || urls[0] != "tcp.rw1.aqscloud.online:40123" {
		t.Fatalf("urls = %v", first["urls"])
	}
	streams := 0
	for _, line := range lines[1:] {
		var event map[string]any
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			t.Fatalf("not json: %q", line)
		}
		if event["type"] == "stream" {
			streams++
		}
	}
	if streams != 2 {
		t.Fatalf("stream lines = %d in %q", streams, env.out.String())
	}
}

func TestEdgeConnectorCreatePrintsTokenOnce(t *testing.T) {
	env := setupEdgeTest(t)
	env.dash.ok("POST", edgeTestBase+"/connectors/create", map[string]any{
		"connector": map[string]any{"id": "edc_new", "name": "laptop"},
		"token":     edgeTestToken, "command": "aqs edge run --token " + edgeTestToken,
	})
	mustRun(t, "edge", "connectors", "create", "laptop")
	body := env.dash.find("POST", edgeTestBase+"/connectors/create")[0].Body
	if body["name"] != "laptop" || body["regionId"] != "reg_kgl1" {
		t.Fatalf("create body = %v", body)
	}
	if strings.Count(env.out.String(), "aqs edge run --token "+edgeTestToken) != 1 {
		t.Fatalf("output = %q", env.out.String())
	}
	env.dash.ok("POST", edgeTestBase+"/connectors/edc_office/rotate", map[string]any{
		"connector": map[string]any{"id": "edc_office", "name": "office-pc"}, "token": edgeTestToken, "command": "aqs edge run --token " + edgeTestToken,
	})
	mark := len(env.out.String())
	mustRun(t, "edge", "connectors", "rotate", "office-pc", "--json")
	if !strings.Contains(env.out.String()[mark:], edgeTestToken) {
		t.Fatalf("rotate --json lacks token: %q", env.out.String())
	}
	mark = len(env.out.String())
	mustRun(t, "edge", "connectors", "list", "--json")
	if strings.Contains(env.out.String()[mark:], "hfec_") {
		t.Fatal("token in connectors list")
	}
}

func TestEdgeRunServesAssignmentsWithoutLogin(t *testing.T) {
	env := setupEdgeTest(t)
	t.Setenv("AQS_TOKEN", "")
	ctx, cancel := context.WithCancel(context.Background())
	edgeRunContext = func() (context.Context, context.CancelFunc) { return ctx, cancel }
	var got edge.Options
	edgeAgentRun = func(_ context.Context, opts edge.Options) error {
		got = opts
		opts.OnAssignments([]edge.Assignment{{ProxyID: "edp_1", Target: "127.0.0.1:3000", Scheme: "http", Hosts: []string{"demo.edge.rw1.aqscloud.online"}}})
		cancel()
		return nil
	}
	mustRun(t, "edge", "run", "--token", edgeTestToken, "--allow", "10.0.0.5:80")
	if got.Token != edgeTestToken || !reflect.DeepEqual(got.Allow, []string{"10.0.0.5:80"}) || !strings.HasPrefix(got.Version, "aqs/") {
		t.Fatalf("agent opts = %+v", got)
	}
	if !strings.Contains(env.out.String(), "demo.edge.rw1.aqscloud.online  →  127.0.0.1:3000 (http)") {
		t.Fatalf("output = %q", env.out.String())
	}
	if len(env.dash.find("GET", "/api/v1/auth/me")) != 0 {
		t.Fatal("edge run called the Dashboard")
	}
	edgeAgentRun = func(context.Context, edge.Options) error { return edge.ErrUnauthorized }
	edgeRunContext = func() (context.Context, context.CancelFunc) { return context.WithCancel(context.Background()) }
	if err := run([]string{"edge", "run", "--token", edgeTestToken}); err == nil || !strings.Contains(err.Error(), "rotate") {
		t.Fatalf("unauthorized error = %v", err)
	}
}
