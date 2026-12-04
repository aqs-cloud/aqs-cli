package cli

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestVPNLinkSentence(t *testing.T) {
	name := vpnNodeNamer(vpnTestNodes(), nil)
	cases := []struct {
		link vpnLink
		want string
	}{
		{vpnLink{From: []vpnSelector{{Kind: "node", NodeID: "nd_laptop"}}, To: vpnSelector{Kind: "node", NodeID: "nd_db"}, What: vpnWhat{Kind: "node"}},
			"laptop can reach db-1"},
		{vpnLink{From: []vpnSelector{{Kind: "all"}}, To: vpnSelector{Kind: "tag", Tag: "db"}, What: vpnWhat{Kind: "node"},
			Ports: []vpnPortRule{{Protocol: "tcp", Ports: []string{"22", "5432"}}, {Protocol: "udp"}, {Protocol: "icmp"}}},
			"every node can reach tag:db on tcp 22, 5432; all udp; ping"},
		{vpnLink{From: []vpnSelector{{Kind: "node", NodeID: "nd_laptop"}, {Kind: "tag", Tag: "ci"}}, To: vpnSelector{Kind: "node", NodeID: "nd_exit"}, What: vpnWhat{Kind: "internet"},
			Through: []string{"nd_hop", "nd_gone"}},
			"laptop, tag:ci can reach the internet through exit-1 by way of hop-1, then a removed node"},
		{vpnLink{From: []vpnSelector{{Kind: "tag", Tag: "dev"}}, To: vpnSelector{Kind: "node", NodeID: "nd_exit"},
			What: vpnWhat{Kind: "cidrs", CIDRs: []string{"10.0.0.0/24", "192.168.1.0/24"}}, Ports: []vpnPortRule{{Protocol: "any"}}},
			"tag:dev can reach 10.0.0.0/24, 192.168.1.0/24 behind exit-1 on all traffic"},
	}
	for _, test := range cases {
		if got := vpnLinkSentence(test.link, name); got != test.want {
			t.Fatalf("sentence = %q, want %q", got, test.want)
		}
	}
}

func TestVPNAPIErrorPlainWords(t *testing.T) {
	cases := map[string]string{
		"VPN_NOT_ENABLED":        "not enabled",
		"VPN_DEPOSIT_REQUIRED":   "first payment",
		"VPN_CALLER_NOT_ALLOWED": "hubfly login",
		"VPN_NODE_NOT_FOUND":     "removed",
	}
	for code, want := range cases {
		source := &apiError{Status: 400, Code: code, Message: "refused"}
		err := vpnAPIError(source)
		var apiErr *apiError
		if !errors.As(err, &apiErr) || apiErr != source {
			t.Fatalf("%s: the API error is not kept: %v", code, err)
		}
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("%s: %q lacks %q", code, err.Error(), want)
		}
	}
	plain := errors.New("network down")
	if vpnAPIError(plain) != plain || vpnAPIError(nil) != nil {
		t.Fatal("other errors must pass through")
	}
	err := vpnAPIError(&apiError{Status: 422, Code: "VPN_LINK_INVALID", Message: "refused", Details: map[string]any{
		"issues": []any{map[string]any{"severity": "error", "code": "needs_exit_role", "message": "exit-1 is not an exit."}},
	}})
	if !strings.Contains(err.Error(), "Problem: exit-1 is not an exit.") {
		t.Fatalf("err = %v", err)
	}
}

func TestVPNErrorsFromTheAPIReachTheUser(t *testing.T) {
	env := setupVPNTest(t)
	env.dash.on("POST", "/api/v1/vpn/networks", func(rtRecorded) (int, any) {
		return http.StatusPaymentRequired, map[string]any{"ok": false, "error": map[string]any{"code": "VPN_DEPOSIT_REQUIRED", "message": "A first payment is required."}}
	})
	err := run([]string{"vpn", "networks", "create", "lab"})
	if err == nil || !strings.Contains(err.Error(), "add funds") {
		t.Fatalf("err = %v", err)
	}
}

func TestVPNNetworksOrgScope(t *testing.T) {
	env := setupVPNTest(t)
	if _, _, err := fetchVPNNetworks("hf_test_token", "org_1"); err != nil {
		t.Fatal(err)
	}
	sent := env.dash.find("GET", "/api/v1/vpn/networks")
	if len(sent) != 1 || sent[0].Query.Get("organizationId") != "org_1" {
		t.Fatalf("sent = %+v", sent)
	}
}

func TestVPNMetricsURL(t *testing.T) {
	parsed, err := url.Parse(vpnMetricsURL("vn office", "pair", "nd_a", "nd_b", "", "6h", []string{"rx_bps", "tx_bps"}))
	if err != nil {
		t.Fatal(err)
	}
	query := parsed.Query()
	if !strings.HasSuffix(parsed.EscapedPath(), "/api/v1/vpn/networks/vn%20office/metrics") || query.Get("scope") != "pair" || query.Get("nodeId") != "nd_a" ||
		query.Get("peerId") != "nd_b" || query.Has("linkId") || query.Get("range") != "6h" || query.Get("metrics") != "rx_bps,tx_bps" {
		t.Fatalf("url = %s", parsed)
	}
}

func TestVPNSparkline(t *testing.T) {
	if got := vpnSparkline([]float64{0, 1, 2, 3}, 4); len([]rune(got)) != 4 || []rune(got)[0] == []rune(got)[3] {
		t.Fatalf("sparkline = %q", got)
	}
	if got := vpnSparkline(nil, 10); strings.TrimSpace(got) != "" {
		t.Fatalf("sparkline of nothing = %q", got)
	}
}
