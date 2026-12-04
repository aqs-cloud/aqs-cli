package cli

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

const vpnTestNet = "/api/v1/vpn/networks/vn_office"

func vpnTestNetwork(id, name, slug string) map[string]any {
	return map[string]any{
		"id": id, "name": name, "slug": slug, "description": nil,
		"owner": map[string]any{"kind": "user", "id": "u1"},
		"cidr4": "10.90.0.0/22", "cidr6": "fd7a:90::/64", "domain": slug + ".hubfly.vpn",
		"revision": 4, "hubRevision": 4, "hubSyncState": "synced", "hubSyncError": nil,
		"hubUrl": "https://hub.vpn.test", "counts": map[string]any{"nodes": 4, "links": 2, "keys": 1},
		"createdAt": "2026-12-01T08:00:00Z",
	}
}

func vpnTestNode(id, name, ip string, roles map[string]bool, tags ...string) map[string]any {
	if tags == nil {
		tags = []string{}
	}
	return map[string]any{
		"id": id, "networkId": "vn_office", "name": name, "kind": "device", "lifetime": "permanent",
		"state": "active", "tags": tags, "ip4": ip, "ip6": "", "dnsName": name + ".office.hubfly.vpn",
		"roles":     map[string]any{"router": roles["router"], "exit": roles["exit"], "hop": roles["hop"]},
		"expiresAt": nil, "box": nil, "keys": nil, "info": nil, "lastSeenAt": nil, "createdAt": "2026-12-01T08:00:00Z",
	}
}

// setupVPNTest is setupRealtimeTest with one network ("Office", vn_office)
// that has four nodes, live state and one link.
func setupVPNTest(t *testing.T) rtTestEnv {
	t.Helper()
	env := setupRealtimeTest(t)
	origTerminal := vpnOutIsTerminal
	t.Cleanup(func() { vpnOutIsTerminal = origTerminal })
	vpnOutIsTerminal = func() bool { return false }
	env.dash.ok("GET", "/api/v1/vpn/networks", map[string]any{"networks": []map[string]any{vpnTestNetwork("vn_office", "Office", "office")}})
	env.dash.ok("GET", vpnTestNet+"/nodes", map[string]any{"nodes": []map[string]any{
		vpnTestNode("nd_laptop", "laptop", "10.90.0.2", nil, "dev"),
		vpnTestNode("nd_db", "db-1", "10.90.0.3", nil),
		vpnTestNode("nd_hop", "hop-1", "10.90.0.4", map[string]bool{"hop": true}),
		vpnTestNode("nd_exit", "exit-1", "10.90.0.5", map[string]bool{"router": true, "exit": true}),
	}})
	env.dash.ok("GET", vpnTestNet+"/live", map[string]any{"hubReachable": true, "nodes": []map[string]any{
		{"nodeId": "nd_laptop", "online": true, "since": nil, "natType": "easy", "enforcement": "kernel", "enforcementNote": nil,
			"rxBps": 2048, "txBps": 1024, "deniedPerMinute": 0,
			"peers": []map[string]any{{"nodeId": "nd_db", "path": "direct", "rxBps": 2048, "txBps": 1024}}},
		{"nodeId": "nd_db", "online": false, "since": nil, "natType": "easy", "enforcement": "kernel", "enforcementNote": nil,
			"rxBps": 0, "txBps": 0, "deniedPerMinute": 0, "peers": []map[string]any{}},
	}})
	env.dash.ok("GET", vpnTestNet+"/links", map[string]any{"links": []map[string]any{{
		"id": "ln_1", "name": "dev-to-db", "from": []map[string]any{{"kind": "node", "nodeId": "nd_laptop"}, {"kind": "tag", "tag": "ci"}},
		"to": map[string]any{"kind": "node", "nodeId": "nd_db"}, "what": map[string]any{"kind": "node", "localhost": false},
		"ports":   []map[string]any{{"protocol": "tcp", "ports": []string{"22", "5432"}}, {"protocol": "icmp"}},
		"through": []string{"nd_hop"}, "path": "auto", "expiresAt": nil, "enabled": true, "status": "active", "problems": []string{},
	}}})
	return env
}

func vpnTestNodes() []vpnNode {
	return []vpnNode{
		{ID: "nd_laptop", Name: "laptop", IP4: "10.90.0.2"},
		{ID: "nd_db", Name: "db-1", IP4: "10.90.0.3"},
		{ID: "nd_hop", Name: "hop-1", IP4: "10.90.0.4"},
		{ID: "nd_exit", Name: "exit-1", IP4: "10.90.0.5"},
	}
}

func TestVPNHelpAndUnknown(t *testing.T) {
	env := setupVPNTest(t)
	mustRun(t, "vpn", "help")
	if !strings.Contains(env.out.String(), "hubfly vpn links add <network>") {
		t.Fatalf("help = %s", env.out.String())
	}
	if err := run([]string{"vpn", "nope"}); err == nil || !strings.Contains(err.Error(), "unknown vpn command") {
		t.Fatalf("err = %v", err)
	}
}

func TestVPNNetworksListAndJSON(t *testing.T) {
	env := setupVPNTest(t)
	mustRun(t, "vpn", "networks")
	if out := env.out.String(); !strings.Contains(out, "Office") || !strings.Contains(out, "10.90.0.0/22") {
		t.Fatalf("out = %s", out)
	}
	env.out.buf.Reset()
	mustRun(t, "vpn", "networks", "--json")
	var payload struct {
		Networks []vpnNetwork `json:"networks"`
	}
	if err := json.Unmarshal([]byte(env.out.String()), &payload); err != nil || len(payload.Networks) != 1 {
		t.Fatalf("stdout is not the list as JSON: %v\n%s", err, env.out.String())
	}
}

func TestVPNNetworksCreateSendsRange(t *testing.T) {
	env := setupVPNTest(t)
	env.dash.ok("POST", "/api/v1/vpn/networks", vpnTestNetwork("vn_lab", "lab", "lab"))
	mustRun(t, "vpn", "networks", "create", "lab", "--range", "10.91.0.0/24")
	sent := env.dash.find("POST", "/api/v1/vpn/networks")
	if len(sent) != 1 || !strings.Contains(sent[0].Raw, `"name":"lab"`) || !strings.Contains(sent[0].Raw, "10.91.0.0/24") {
		t.Fatalf("sent = %+v", sent)
	}
	if err := run([]string{"vpn", "networks", "create", "lab", "--range", "nope"}); err == nil || !strings.Contains(err.Error(), "--range") {
		t.Fatalf("err = %v", err)
	}
}

func TestResolveVPNNetwork(t *testing.T) {
	env := setupVPNTest(t)
	for _, ref := range []string{"vn_office", "office", "OFFICE", "Office", ""} {
		network, err := resolveVPNNetwork("hf_test_token", "", ref)
		if err != nil || network.ID != "vn_office" {
			t.Fatalf("resolve(%q) = %+v, %v", ref, network, err)
		}
	}
	if _, err := resolveVPNNetwork("hf_test_token", "", "missing"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("err = %v", err)
	}
	env.dash.ok("GET", "/api/v1/vpn/networks", map[string]any{"networks": []map[string]any{
		vpnTestNetwork("vn_office", "Office", "office"), vpnTestNetwork("vn_lab", "Lab", "lab"),
	}})
	if _, err := resolveVPNNetwork("hf_test_token", "", ""); err == nil || !strings.Contains(err.Error(), "2 networks") {
		t.Fatalf("err = %v", err)
	}
	setTestStdin("2\n")
	rtInteractive = func() bool { return true }
	if network, err := resolveVPNNetwork("hf_test_token", "", ""); err != nil || network.ID != "vn_lab" {
		t.Fatalf("asked = %+v, %v", network, err)
	}
}

func TestResolveVPNNode(t *testing.T) {
	nodes := vpnTestNodes()
	nodes[1].DNSName = "db-1.office.hubfly.vpn"
	for ref, want := range map[string]string{"nd_db": "nd_db", "DB-1": "nd_db", "10.90.0.3": "nd_db", "db-1.office.hubfly.vpn": "nd_db", "laptop": "nd_laptop"} {
		node, err := resolveVPNNode(nodes, ref)
		if err != nil || node.ID != want {
			t.Fatalf("resolve(%q) = %+v, %v", ref, node, err)
		}
	}
	if _, err := resolveVPNNode(nodes, "ghost"); err == nil || !strings.Contains(err.Error(), "laptop") {
		t.Fatalf("err = %v", err)
	}
	nodes = append(nodes, vpnNode{ID: "nd_dup", Name: "laptop"})
	if _, err := resolveVPNNode(nodes, "laptop"); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("err = %v", err)
	}
}

func TestVPNNodesTableMergesLiveState(t *testing.T) {
	env := setupVPNTest(t)
	mustRun(t, "vpn", "nodes", "office")
	lines := strings.Split(strings.TrimSpace(env.out.String()), "\n")
	if len(lines) != 5 || !strings.HasPrefix(lines[0], "NAME") {
		t.Fatalf("out = %s", env.out.String())
	}
	for index, wants := range [][]string{{"laptop", "10.90.0.2", "online", "dev"}, {"db-1", "offline"}, {"hop-1", "unknown", "hop"}, {"exit-1", "router,exit"}} {
		for _, want := range wants {
			if !strings.Contains(lines[index+1], want) {
				t.Fatalf("line %q lacks %q", lines[index+1], want)
			}
		}
	}
	env.out.buf.Reset()
	mustRun(t, "vpn", "nodes", "--json")
	var payload map[string]json.RawMessage
	if err := json.Unmarshal([]byte(env.out.String()), &payload); err != nil || payload["nodes"] == nil || payload["live"] == nil {
		t.Fatalf("json = %v\n%s", err, env.out.String())
	}
}

func TestVPNNodesRoleConfirmsAndRecords(t *testing.T) {
	env := setupVPNTest(t)
	env.dash.ok("PATCH", vpnTestNet+"/nodes/nd_db", vpnTestNode("nd_db", "db-1", "10.90.0.3", map[string]bool{"router": true}))
	if err := run([]string{"vpn", "nodes", "role", "db-1", "--router", "on"}); err == nil || !strings.Contains(err.Error(), "--yes") {
		t.Fatalf("err = %v", err)
	}
	if err := run([]string{"vpn", "nodes", "role", "db-1", "--router", "maybe", "--yes"}); err == nil {
		t.Fatal("expected an error for --router maybe")
	}
	if len(env.dash.find("PATCH", vpnTestNet+"/nodes/nd_db")) != 0 {
		t.Fatal("patched without confirmation")
	}
	setTestStdin("y\n")
	rtInteractive = func() bool { return true }
	mustRun(t, "vpn", "nodes", "role", "office", "db-1", "--router", "on", "--hop", "off")
	sent := env.dash.find("PATCH", vpnTestNet+"/nodes/nd_db")
	if len(sent) != 1 || !strings.Contains(sent[0].Raw, `"router":true`) || !strings.Contains(sent[0].Raw, `"hop":false`) || strings.Contains(sent[0].Raw, `"exit"`) {
		t.Fatalf("sent = %+v", sent)
	}
	if out := env.out.String(); !strings.Contains(out, "becomes a router") || !strings.Contains(out, "Recorded") {
		t.Fatalf("out = %s", out)
	}
}

func TestBuildVPNKeyInput(t *testing.T) {
	input, err := buildVPNKeyInput(vpnKeyFlags{name: "ci", reusable: true, expires: "30m", kind: "box", ttl: "8h", tags: []string{"tag:CI", "ci", "web"}})
	if err != nil {
		t.Fatal(err)
	}
	if input.Name != "ci" || !input.Reusable || *input.ExpiresInSeconds != 1800 || input.NodeKind != "box_agent" ||
		input.NodeLifetime != "temporary" || *input.NodeTTLSeconds != 28800 || !reflect.DeepEqual(input.Tags, []string{"ci", "web"}) {
		t.Fatalf("input = %+v", input)
	}
	for _, flags := range []vpnKeyFlags{{kind: "router"}, {lifetime: "forever"}, {lifetime: "temporary"}, {lifetime: "permanent", ttl: "1h"}, {expires: "soon"}} {
		if _, err := buildVPNKeyInput(flags); err == nil {
			t.Fatalf("expected an error for %+v", flags)
		}
	}
}

func TestVPNKeysCreatePrintsSecretOnce(t *testing.T) {
	env := setupVPNTest(t)
	env.dash.ok("POST", vpnTestNet+"/keys", map[string]any{
		"key":    map[string]any{"id": "vk_1", "name": "ci", "displayPrefix": "hfvk_ab12cd34"},
		"secret": "hfvk_ab12cd34_secret", "hubUrl": "https://hub.vpn.test",
		"installCommand": "curl -fsSL https://hub.vpn.test/install.sh | sudo sh -s -- --key hfvk_ab12cd34_secret",
		"sdkSnippet":     "",
	})
	mustRun(t, "vpn", "keys", "create", "office", "--name", "ci", "--reusable", "--expires", "30m", "--tag", "ci")
	out := env.out.String()
	if strings.Count(out, "hfvk_ab12cd34_secret") != 2 || !strings.Contains(out, "install.sh | sudo sh -s -- --key") {
		t.Fatalf("out = %s", out)
	}
	sent := env.dash.find("POST", vpnTestNet+"/keys")
	if len(sent) != 1 || !strings.Contains(sent[0].Raw, `"reusable":true`) || !strings.Contains(sent[0].Raw, `"expiresInSeconds":1800`) || !strings.Contains(sent[0].Raw, `"tags":["ci"]`) {
		t.Fatalf("sent = %+v", sent)
	}
}

func TestParseVPNPorts(t *testing.T) {
	rules, err := parseVPNPorts([]string{"tcp:22", "tcp:5432", "udp:53", "icmp", "tcp:8000-8100", "TCP:22"})
	if err != nil {
		t.Fatal(err)
	}
	want := []vpnPortRule{{Protocol: "tcp", Ports: []string{"22", "5432", "8000-8100"}}, {Protocol: "udp", Ports: []string{"53"}}, {Protocol: "icmp"}}
	if !reflect.DeepEqual(rules, want) {
		t.Fatalf("rules = %+v", rules)
	}
	if rules, err = parseVPNPorts([]string{"tcp:22", "tcp", "ping"}); err != nil || !reflect.DeepEqual(rules, []vpnPortRule{{Protocol: "tcp"}, {Protocol: "icmp"}}) {
		t.Fatalf("rules = %+v, %v", rules, err)
	}
	for _, bad := range []string{"sctp:1", "tcp:0", "tcp:70000", "tcp:90-80", "icmp:8", "tcp:ssh"} {
		if _, err := parseVPNPorts([]string{bad}); err == nil {
			t.Fatalf("expected an error for %q", bad)
		}
	}
}

func TestBuildVPNLinkInputMapsEveryFlag(t *testing.T) {
	nodes := vpnTestNodes()
	yes, no := true, false
	seconds := 7200
	stamp := "2026-12-31T18:00:00Z"
	cases := []struct {
		name  string
		flags vpnLinkFlags
		want  vpnCreateLinkInput
	}{
		{"node", vpnLinkFlags{from: []string{"laptop", "tag:ci"}, to: "db-1"},
			vpnCreateLinkInput{From: []vpnSelector{{Kind: "node", NodeID: "nd_laptop"}, {Kind: "tag", Tag: "ci"}}, To: vpnSelector{Kind: "node", NodeID: "nd_db"},
				What: vpnWhat{Kind: "node", Localhost: &no}, Ports: []vpnPortRule{}}},
		{"node with localhost, ports, hops, until, path, name, roles",
			vpnLinkFlags{from: []string{"all"}, to: "10.90.0.3", what: "node", localhost: true, ports: []string{"tcp:22", "tcp:5432", "udp:53", "icmp"},
				through: []string{"hop-1", "nd_exit"}, path: "relay", until: "2h", name: " db ", enableRoles: true},
			vpnCreateLinkInput{Name: "db", From: []vpnSelector{{Kind: "all"}}, To: vpnSelector{Kind: "node", NodeID: "nd_db"},
				What:    vpnWhat{Kind: "node", Localhost: &yes},
				Ports:   []vpnPortRule{{Protocol: "tcp", Ports: []string{"22", "5432"}}, {Protocol: "udp", Ports: []string{"53"}}, {Protocol: "icmp"}},
				Through: []string{"nd_hop", "nd_exit"}, Path: "relay", ExpiresInSeconds: &seconds, EnableRoles: true}},
		{"internet", vpnLinkFlags{from: []string{"laptop"}, to: "exit-1", what: "internet", until: stamp},
			vpnCreateLinkInput{From: []vpnSelector{{Kind: "node", NodeID: "nd_laptop"}}, To: vpnSelector{Kind: "node", NodeID: "nd_exit"},
				What: vpnWhat{Kind: "internet"}, Ports: []vpnPortRule{}, ExpiresAt: &stamp}},
		{"ranges", vpnLinkFlags{from: []string{"tag:dev"}, to: "exit-1", what: "10.0.0.7/24, 192.168.1.0/24"},
			vpnCreateLinkInput{From: []vpnSelector{{Kind: "tag", Tag: "dev"}}, To: vpnSelector{Kind: "node", NodeID: "nd_exit"},
				What: vpnWhat{Kind: "cidrs", CIDRs: []string{"10.0.0.0/24", "192.168.1.0/24"}}, Ports: []vpnPortRule{}}},
	}
	for _, test := range cases {
		got, err := buildVPNLinkInput(test.flags, nodes)
		if err != nil {
			t.Fatalf("%s: %v", test.name, err)
		}
		gotJSON, _ := json.Marshal(got)
		wantJSON, _ := json.Marshal(test.want)
		if string(gotJSON) != string(wantJSON) {
			t.Fatalf("%s:\n got %s\nwant %s", test.name, gotJSON, wantJSON)
		}
	}
	bad := []vpnLinkFlags{
		{to: "db-1"},
		{from: []string{"laptop"}},
		{from: []string{"ghost"}, to: "db-1"},
		{from: []string{"laptop"}, to: "tag:db", what: "internet"},
		{from: []string{"laptop"}, to: "exit-1", what: "internet", localhost: true},
		{from: []string{"laptop"}, to: "exit-1", what: "10.0.0.0/33"},
		{from: []string{"laptop"}, to: "db-1", through: []string{"ghost"}},
		{from: []string{"laptop"}, to: "db-1", path: "fast"},
		{from: []string{"laptop"}, to: "db-1", until: "tomorrow"},
		{from: []string{"laptop"}, to: "db-1", ports: []string{"tcp:0"}},
	}
	for _, flags := range bad {
		if _, err := buildVPNLinkInput(flags, nodes); err == nil {
			t.Fatalf("expected an error for %+v", flags)
		}
	}
}

func TestVPNLinksAddValidatesBeforeSaving(t *testing.T) {
	env := setupVPNTest(t)
	env.dash.ok("POST", vpnTestNet+"/links/validate", map[string]any{
		"ok": false, "sentence": "", "affects": map[string]any{"rolesToEnable": []any{}},
		"issues": []map[string]any{
			{"severity": "error", "code": "needs_hop_role", "message": "hop-1 is not a hop.", "field": "through"},
			{"severity": "warning", "code": "wide_open", "message": "This opens every port.", "field": nil},
		},
	})
	err := run([]string{"vpn", "links", "add", "office", "--from", "laptop,tag:ci", "--to", "db-1", "--through", "hop-1"})
	if err == nil || !strings.Contains(err.Error(), "not saved") {
		t.Fatalf("err = %v", err)
	}
	if out := env.out.String(); !strings.Contains(out, "Problem: hop-1 is not a hop.") || !strings.Contains(out, "Warning: This opens every port.") {
		t.Fatalf("out = %s", out)
	}
	if len(env.dash.find("POST", vpnTestNet+"/links")) != 0 {
		t.Fatal("saved a link that did not validate")
	}

	env.out.buf.Reset()
	env.dash.ok("POST", vpnTestNet+"/links/validate", map[string]any{
		"ok": true, "issues": []any{}, "sentence": "laptop can reach db-1 on tcp 5432", "affects": map[string]any{"rolesToEnable": []any{}},
	})
	env.dash.on("POST", vpnTestNet+"/links", func(request rtRecorded) (int, any) {
		return http.StatusOK, map[string]any{
			"id": "ln_2", "name": "pg", "from": []map[string]any{{"kind": "node", "nodeId": "nd_laptop"}},
			"to": map[string]any{"kind": "node", "nodeId": "nd_db"}, "what": map[string]any{"kind": "node", "localhost": false},
			"ports":   []map[string]any{{"protocol": "tcp", "ports": []string{"5432"}}},
			"through": []string{}, "path": "auto", "expiresAt": nil, "enabled": true, "status": "active", "problems": []string{},
		}
	})
	mustRun(t, "vpn", "links", "add", "office", "--from", "laptop", "--to", "db-1", "--port", "tcp:5432", "--until", "2h", "--name", "pg", "--dry-run")
	if len(env.dash.find("POST", vpnTestNet+"/links")) != 0 || !strings.Contains(env.out.String(), "Nothing saved") {
		t.Fatalf("dry run saved or said nothing: %s", env.out.String())
	}
	mustRun(t, "vpn", "links", "add", "office", "--from", "laptop", "--to", "db-1", "--port", "tcp:5432", "--until", "2h", "--name", "pg")
	sent := env.dash.find("POST", vpnTestNet+"/links")
	if len(sent) != 1 || !strings.Contains(sent[0].Raw, `"expiresInSeconds":7200`) || !strings.Contains(sent[0].Raw, `"ports":[{"protocol":"tcp","ports":["5432"]}]`) {
		t.Fatalf("sent = %+v", sent)
	}
	if out := env.out.String(); !strings.Contains(out, "Link saved. [active] pg: laptop can reach db-1 on tcp 5432") {
		t.Fatalf("out = %s", out)
	}
}

func TestVPNLinksListSaysSentences(t *testing.T) {
	env := setupVPNTest(t)
	mustRun(t, "vpn", "links", "office")
	want := "[active] dev-to-db: laptop, tag:ci can reach db-1 on tcp 22, 5432; ping by way of hop-1"
	if out := env.out.String(); !strings.Contains(out, want) {
		t.Fatalf("out = %s\nwant %s", out, want)
	}
}

func TestVPNCheckSendsTheQuestion(t *testing.T) {
	env := setupVPNTest(t)
	env.dash.ok("POST", vpnTestNet+"/check", map[string]any{
		"allowed": true, "summary": "A link allows it.",
		"steps": []map[string]any{{"ok": true, "text": "Link 'dev-to-db' covers tcp 5432."}},
		"route": []string{"nd_laptop", "nd_hop", "nd_db"}, "plannedPath": "direct",
		"live":        map[string]any{"path": "direct", "rttMs": 12.5, "lossPct": 0, "lastHandshakeAt": nil},
		"hubAnswered": true,
	})
	mustRun(t, "vpn", "check", "office", "laptop", "db-1", "--tcp", "--port", "5432")
	sent := env.dash.find("POST", vpnTestNet+"/check")
	if len(sent) != 1 || sent[0].Body["fromNodeId"] != "nd_laptop" || sent[0].Body["toNodeId"] != "nd_db" || sent[0].Body["protocol"] != "tcp" || sent[0].Body["port"] != float64(5432) {
		t.Fatalf("sent = %+v", sent)
	}
	out := env.out.String()
	for _, want := range []string{"Allowed: laptop to db-1 on tcp 5432. A link allows it.", "yes  Link 'dev-to-db' covers tcp 5432.", "Route: laptop -> hop-1 -> db-1 (direct path)", "Right now:", "12.5 ms"} {
		if !strings.Contains(out, want) {
			t.Fatalf("out lacks %q:\n%s", want, out)
		}
	}
	mustRun(t, "vpn", "check", "laptop", "10.1.2.3")
	sent = env.dash.find("POST", vpnTestNet+"/check")
	if sent[1].Body["toAddress"] != "10.1.2.3" || sent[1].Body["protocol"] != "icmp" {
		t.Fatalf("sent = %+v", sent[1])
	}
	for _, args := range [][]string{{"vpn", "check", "laptop"}, {"vpn", "check", "laptop", "db-1", "--tcp", "--udp"}, {"vpn", "check", "laptop", "db-1", "--icmp", "--port", "5"}} {
		if err := run(args); err == nil {
			t.Fatalf("expected an error for %q", args)
		}
	}
}

func TestVPNTopRejectsBadRange(t *testing.T) {
	setupVPNTest(t)
	if err := run([]string{"vpn", "top", "office", "--range", "2h"}); err == nil || !strings.Contains(err.Error(), "--range") {
		t.Fatalf("err = %v", err)
	}
}
