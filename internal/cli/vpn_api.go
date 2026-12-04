package cli

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// Hubfly space VPN (Dashboard API under /api/v1/vpn). Shapes follow
// hubfly-dashboard/shared/vpn.ts (camelCase); these types keep the fields the
// CLI shows or sends. `--json` prints the API answer as it came.

type vpnOwner struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}

type vpnNetwork struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Slug         string   `json:"slug"`
	Description  *string  `json:"description"`
	Owner        vpnOwner `json:"owner"`
	CIDR4        string   `json:"cidr4"`
	CIDR6        string   `json:"cidr6"`
	Domain       string   `json:"domain"`
	Revision     int64    `json:"revision"`
	HubRevision  int64    `json:"hubRevision"`
	HubSyncState string   `json:"hubSyncState"`
	HubSyncError *string  `json:"hubSyncError"`
	HubURL       *string  `json:"hubUrl"`
	Counts       struct {
		Nodes int `json:"nodes"`
		Links int `json:"links"`
		Keys  int `json:"keys"`
	} `json:"counts"`
	CreatedAt string `json:"createdAt"`
}

type vpnRoles struct {
	Router bool `json:"router"`
	Exit   bool `json:"exit"`
	Hop    bool `json:"hop"`
}

type vpnNode struct {
	ID        string   `json:"id"`
	NetworkID string   `json:"networkId"`
	Name      string   `json:"name"`
	Kind      string   `json:"kind"`
	Lifetime  string   `json:"lifetime"`
	State     string   `json:"state"`
	Tags      []string `json:"tags"`
	IP4       string   `json:"ip4"`
	IP6       string   `json:"ip6"`
	DNSName   string   `json:"dnsName"`
	Roles     vpnRoles `json:"roles"`
	ExpiresAt *string  `json:"expiresAt"`
	Box       *struct {
		BoxID       string `json:"boxId"`
		ProjectName string `json:"projectName"`
		BoxName     string `json:"boxName"`
	} `json:"box"`
	Keys *struct {
		Fingerprint string `json:"fingerprint"`
	} `json:"keys"`
	Info *struct {
		Hostname     *string `json:"hostname"`
		OS           *string `json:"os"`
		Kernel       *string `json:"kernel"`
		AgentVersion *string `json:"agentVersion"`
	} `json:"info"`
	LastSeenAt *string `json:"lastSeenAt"`
	CreatedAt  string  `json:"createdAt"`
}

type vpnKey struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	DisplayPrefix  string   `json:"displayPrefix"`
	Reusable       bool     `json:"reusable"`
	UsesMax        *int     `json:"usesMax"`
	UsesCount      int      `json:"usesCount"`
	ExpiresAt      *string  `json:"expiresAt"`
	NodeKind       string   `json:"nodeKind"`
	NodeLifetime   string   `json:"nodeLifetime"`
	NodeTTLSeconds *int     `json:"nodeTtlSeconds"`
	Tags           []string `json:"tags"`
	State          string   `json:"state"`
	CreatedAt      string   `json:"createdAt"`
}

// vpnCreateKeyInput is VpnCreateKeyInput.
type vpnCreateKeyInput struct {
	Name             string   `json:"name"`
	Reusable         bool     `json:"reusable"`
	ExpiresInSeconds *int     `json:"expiresInSeconds,omitempty"`
	NodeKind         string   `json:"nodeKind,omitempty"`
	NodeLifetime     string   `json:"nodeLifetime,omitempty"`
	NodeTTLSeconds   *int     `json:"nodeTtlSeconds,omitempty"`
	Tags             []string `json:"tags,omitempty"`
}

// vpnCreatedKey is the only answer that ever holds a key's secret.
type vpnCreatedKey struct {
	Key            vpnKey `json:"key"`
	Secret         string `json:"secret"`
	HubURL         string `json:"hubUrl"`
	InstallCommand string `json:"installCommand"`
	SDKSnippet     string `json:"sdkSnippet"`
}

type vpnSelector struct {
	Kind   string `json:"kind"`
	NodeID string `json:"nodeId,omitempty"`
	Tag    string `json:"tag,omitempty"`
}

type vpnWhat struct {
	Kind string `json:"kind"`
	// Localhost is sent for kind "node" only.
	Localhost *bool    `json:"localhost,omitempty"`
	CIDRs     []string `json:"cidrs,omitempty"`
}

type vpnPortRule struct {
	Protocol string   `json:"protocol"`
	Ports    []string `json:"ports,omitempty"`
}

type vpnLink struct {
	ID        string        `json:"id"`
	Name      string        `json:"name"`
	From      []vpnSelector `json:"from"`
	To        vpnSelector   `json:"to"`
	What      vpnWhat       `json:"what"`
	Ports     []vpnPortRule `json:"ports"`
	Through   []string      `json:"through"`
	Path      string        `json:"path"`
	ExpiresAt *string       `json:"expiresAt"`
	Enabled   bool          `json:"enabled"`
	Status    string        `json:"status"`
	Problems  []string      `json:"problems"`
}

// vpnCreateLinkInput is VpnCreateLinkInput plus the `enableRoles` switch of
// the save route.
type vpnCreateLinkInput struct {
	Name             string        `json:"name,omitempty"`
	From             []vpnSelector `json:"from"`
	To               vpnSelector   `json:"to"`
	What             vpnWhat       `json:"what"`
	Ports            []vpnPortRule `json:"ports,omitempty"`
	Through          []string      `json:"through,omitempty"`
	Path             string        `json:"path,omitempty"`
	ExpiresInSeconds *int          `json:"expiresInSeconds,omitempty"`
	ExpiresAt        *string       `json:"expiresAt,omitempty"`
	EnableRoles      bool          `json:"enableRoles,omitempty"`
}

type vpnLinkIssue struct {
	Severity string  `json:"severity"`
	Code     string  `json:"code"`
	Message  string  `json:"message"`
	Field    *string `json:"field"`
}

type vpnLinkValidation struct {
	OK       bool           `json:"ok"`
	Issues   []vpnLinkIssue `json:"issues"`
	Sentence string         `json:"sentence"`
	Affects  struct {
		RolesToEnable []struct {
			NodeID string `json:"nodeId"`
			Role   string `json:"role"`
		} `json:"rolesToEnable"`
	} `json:"affects"`
}

type vpnCheckInput struct {
	FromNodeID string `json:"fromNodeId"`
	ToNodeID   string `json:"toNodeId,omitempty"`
	ToAddress  string `json:"toAddress,omitempty"`
	Protocol   string `json:"protocol"`
	Port       int    `json:"port,omitempty"`
}

type vpnCheckResult struct {
	Allowed bool   `json:"allowed"`
	Summary string `json:"summary"`
	Steps   []struct {
		OK   bool   `json:"ok"`
		Text string `json:"text"`
	} `json:"steps"`
	Route       []string `json:"route"`
	PlannedPath *string  `json:"plannedPath"`
	Live        *struct {
		Path            string   `json:"path"`
		RTTMs           *float64 `json:"rttMs"`
		LossPct         *float64 `json:"lossPct"`
		LastHandshakeAt *string  `json:"lastHandshakeAt"`
	} `json:"live"`
	HubAnswered bool `json:"hubAnswered"`
}

type vpnLivePeer struct {
	NodeID string  `json:"nodeId"`
	Path   string  `json:"path"`
	RxBps  float64 `json:"rxBps"`
	TxBps  float64 `json:"txBps"`
}

type vpnLiveNode struct {
	NodeID    string `json:"nodeId"`
	Ephemeral *struct {
		Name string   `json:"name"`
		Kind string   `json:"kind"`
		IP4  string   `json:"ip4"`
		Tags []string `json:"tags"`
	} `json:"ephemeral"`
	Online          bool          `json:"online"`
	Since           *string       `json:"since"`
	NATType         string        `json:"natType"`
	Enforcement     string        `json:"enforcement"`
	EnforcementNote *string       `json:"enforcementNote"`
	RxBps           float64       `json:"rxBps"`
	TxBps           float64       `json:"txBps"`
	DeniedPerMinute float64       `json:"deniedPerMinute"`
	Peers           []vpnLivePeer `json:"peers"`
}

type vpnLiveNetwork struct {
	HubReachable bool          `json:"hubReachable"`
	Nodes        []vpnLiveNode `json:"nodes"`
}

type vpnMetricSeries struct {
	Metric string `json:"metric"`
	// Points are [unix seconds, value]; the value is null without a sample.
	Points [][2]*float64 `json:"points"`
}

type vpnMetricsResponse struct {
	Scope        string            `json:"scope"`
	Range        string            `json:"range"`
	StepSeconds  int               `json:"stepSeconds"`
	HubReachable bool              `json:"hubReachable"`
	Series       []vpnMetricSeries `json:"series"`
}

type vpnTopResponse struct {
	Range        string `json:"range"`
	By           string `json:"by"`
	HubReachable bool   `json:"hubReachable"`
	Rows         []struct {
		NodeID        *string `json:"nodeId"`
		PeerID        *string `json:"peerId"`
		LinkID        *string `json:"linkId"`
		Bytes         int64   `json:"bytes"`
		DeniedPackets int64   `json:"deniedPackets"`
		StreamOpens   int64   `json:"streamOpens"`
	} `json:"rows"`
}

type vpnEvent struct {
	ID       string `json:"id"`
	At       string `json:"at"`
	Kind     string `json:"kind"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
}

type vpnEventList struct {
	HubReachable bool       `json:"hubReachable"`
	Events       []vpnEvent `json:"events"`
}

type vpnAuditEvent struct {
	ID     string `json:"id"`
	At     string `json:"at"`
	Action string `json:"action"`
	Actor  struct {
		Kind string  `json:"kind"`
		Name *string `json:"name"`
	} `json:"actor"`
	Summary string `json:"summary"`
}

type vpnAuditList struct {
	Events []vpnAuditEvent `json:"events"`
}

func vpnAPIPath(parts ...string) string {
	path := apiHost + "/api/v1/vpn"
	for _, part := range parts {
		path += "/" + url.PathEscape(part)
	}
	return path
}

func vpnNetworkPath(networkID string, parts ...string) string {
	return vpnAPIPath(append([]string{"networks", networkID}, parts...)...)
}

// vpnGet reads one route, decodes it into out and returns the answer as it
// came (what `--json` prints).
func vpnGet(token, requestURL string, out any) (json.RawMessage, error) {
	var raw json.RawMessage
	if err := doJSONRequest(http.MethodGet, requestURL, token, nil, &raw); err != nil {
		return nil, vpnAPIError(err)
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return nil, err
		}
	}
	return raw, nil
}

// vpnSend runs a POST, PATCH or DELETE.
func vpnSend(method, token, requestURL string, body, out any) error {
	return vpnAPIError(doJSONRequest(method, requestURL, token, body, out))
}

func fetchVPNNetworks(token, organizationID string) ([]vpnNetwork, json.RawMessage, error) {
	requestURL := vpnAPIPath("networks")
	if organizationID != "" {
		requestURL += "?" + url.Values{"organizationId": {organizationID}}.Encode()
	}
	var payload struct {
		Networks []vpnNetwork `json:"networks"`
	}
	raw, err := vpnGet(token, requestURL, &payload)
	return payload.Networks, raw, err
}

func fetchVPNNodes(token, networkID string) ([]vpnNode, json.RawMessage, error) {
	var payload struct {
		Nodes []vpnNode `json:"nodes"`
	}
	raw, err := vpnGet(token, vpnNetworkPath(networkID, "nodes"), &payload)
	return payload.Nodes, raw, err
}

func fetchVPNKeys(token, networkID string) ([]vpnKey, json.RawMessage, error) {
	var payload struct {
		Keys []vpnKey `json:"keys"`
	}
	raw, err := vpnGet(token, vpnNetworkPath(networkID, "keys"), &payload)
	return payload.Keys, raw, err
}

func fetchVPNLinks(token, networkID string) ([]vpnLink, json.RawMessage, error) {
	var payload struct {
		Links []vpnLink `json:"links"`
	}
	raw, err := vpnGet(token, vpnNetworkPath(networkID, "links"), &payload)
	return payload.Links, raw, err
}

func fetchVPNLive(token, networkID string) (vpnLiveNetwork, json.RawMessage, error) {
	var payload vpnLiveNetwork
	raw, err := vpnGet(token, vpnNetworkPath(networkID, "live"), &payload)
	return payload, raw, err
}

// createVPNKey mints a key. The answer holds the secret, so debug output
// never shows the response body (see analyticsSecretRequest).
func createVPNKey(token, networkID string, input vpnCreateKeyInput) (vpnCreatedKey, error) {
	var payload vpnCreatedKey
	err := analyticsSecretRequest(http.MethodPost, vpnNetworkPath(networkID, "keys"), token, input, &payload)
	return payload, vpnAPIError(err)
}

func fetchVPNEvents(token, networkID, nodeID string, limit int) (vpnEventList, json.RawMessage, error) {
	values := url.Values{}
	if limit > 0 {
		values.Set("limit", strconv.Itoa(limit))
	}
	if nodeID != "" {
		values.Set("nodeId", nodeID)
	}
	requestURL := vpnNetworkPath(networkID, "events")
	if encoded := values.Encode(); encoded != "" {
		requestURL += "?" + encoded
	}
	var payload vpnEventList
	raw, err := vpnGet(token, requestURL, &payload)
	return payload, raw, err
}

// vpnMetricsURL builds the metrics query (VpnMetricsQuery, `metrics` comma-joined).
func vpnMetricsURL(networkID, scope, nodeID, peerID, linkID, timeRange string, metrics []string) string {
	values := url.Values{"scope": {scope}, "range": {timeRange}, "metrics": {strings.Join(metrics, ",")}}
	if nodeID != "" {
		values.Set("nodeId", nodeID)
	}
	if peerID != "" {
		values.Set("peerId", peerID)
	}
	if linkID != "" {
		values.Set("linkId", linkID)
	}
	return vpnNetworkPath(networkID, "metrics") + "?" + values.Encode()
}
