package cli

// AQS Edge (Dashboard API under /api/v1/projects/{globalProjectId}/edge).
// Shapes follow aqscloud-dashboard/shared/edge.ts (camelCase, see
// aqs-cloud/edge-build/CONTRACT.md §3); these types keep the fields the CLI
// shows or sends. `--json` prints the API answer as it came.

type edgeHost struct {
	ID       string `json:"id"`
	Hostname string `json:"hostname"`
	Kind     string `json:"kind"`
	Status   string `json:"status"`
}

type edgeOriginConfig struct {
	// Connector origins.
	ConnectorID string `json:"connectorId,omitempty"`
	Target      string `json:"target,omitempty"`
	// Both kinds.
	Scheme string `json:"scheme,omitempty"`
	// Address origins.
	Host string `json:"host,omitempty"`
	Port int    `json:"port,omitempty"`
}

type edgeOrigin struct {
	ID      string           `json:"id"`
	Kind    string           `json:"kind"`
	Name    string           `json:"name"`
	Tier    string           `json:"tier"`
	Weight  int              `json:"weight"`
	Enabled bool             `json:"enabled"`
	Drain   bool             `json:"drain"`
	Config  edgeOriginConfig `json:"config"`
	Healthy *bool            `json:"healthy,omitempty"`
}

type edgeProxy struct {
	ID            string       `json:"id"`
	ProjectID     string       `json:"projectId"`
	RegionID      string       `json:"regionId"`
	Name          string       `json:"name"`
	Label         string       `json:"label"`
	Protocol      string       `json:"protocol"`
	Status        string       `json:"status"`
	PausedReason  *string      `json:"pausedReason"`
	Revision      int64        `json:"revision"`
	LastSyncError *string      `json:"lastSyncError"`
	PublicTCPPort *int         `json:"publicTcpPort"`
	PublicURL     *string      `json:"publicUrl"`
	PublicTCPAddr *string      `json:"publicTcpAddress"`
	ExpiresAt     *string      `json:"expiresAt"`
	Quick         bool         `json:"quick"`
	Hosts         []edgeHost   `json:"hosts"`
	Origins       []edgeOrigin `json:"origins"`
	CreatedAt     string       `json:"createdAt"`
}

type edgeConnector struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	RegionID   string  `json:"regionId"`
	Enabled    bool    `json:"enabled"`
	Quick      bool    `json:"quick"`
	ConnectURL string  `json:"connectUrl"`
	LastSeenAt *string `json:"lastSeenAt"`
	Sessions   []struct {
		Hostname    string `json:"hostname"`
		Version     string `json:"version"`
		ConnectedAt string `json:"connectedAt"`
	} `json:"sessions"`
	CreatedAt string `json:"createdAt"`
}

// edgeOriginInput is one origin of EdgeCreateProxyInput.
type edgeOriginInput struct {
	Kind   string         `json:"kind"`
	Name   string         `json:"name,omitempty"`
	Tier   string         `json:"tier"`
	Weight int            `json:"weight"`
	Config map[string]any `json:"config"`
}

// edgeCreateProxyInput is EdgeCreateProxyInput.
type edgeCreateProxyInput struct {
	RegionID       string            `json:"regionId"`
	Protocol       string            `json:"protocol"`
	Label          string            `json:"label,omitempty"`
	Name           string            `json:"name,omitempty"`
	Quick          bool              `json:"quick,omitempty"`
	QuickConnector bool              `json:"quickConnector,omitempty"`
	Origins        []edgeOriginInput `json:"origins"`
	ExpiresAt      *string           `json:"expiresAt,omitempty"`
}

// edgeCreateProxyResult holds the connector token only for quick proxies.
type edgeCreateProxyResult struct {
	Proxy     edgeProxy `json:"proxy"`
	Connector *struct {
		Connector edgeConnector `json:"connector"`
		Token     string        `json:"token"`
	} `json:"connector,omitempty"`
}

// edgeConnectorSecret is the only connector answer that holds a token.
type edgeConnectorSecret struct {
	Connector edgeConnector `json:"connector"`
	Token     string        `json:"token"`
	Command   string        `json:"command"`
}

type edgeLogEntry struct {
	Timestamp  string  `json:"timestamp"`
	Host       string  `json:"host"`
	Method     string  `json:"method"`
	Path       string  `json:"path"`
	Status     int     `json:"status"`
	DurationMs float64 `json:"durationMs"`
	ClientIP   string  `json:"clientIp"`
	BlockedBy  *string `json:"blockedBy"`
}

type edgeLogs struct {
	Entries    []edgeLogEntry `json:"entries"`
	NextBefore *string        `json:"nextBefore"`
}

type edgeInspectEntry struct {
	ID                string              `json:"id"`
	At                string              `json:"at"`
	Method            string              `json:"method"`
	Host              string              `json:"host"`
	Path              string              `json:"path"`
	Query             string              `json:"query,omitempty"`
	Status            int                 `json:"status"`
	DurationMs        int64               `json:"durationMs"`
	BytesIn           int64               `json:"bytesIn"`
	BytesOut          int64               `json:"bytesOut"`
	ClientIP          string              `json:"clientIp"`
	RequestHeaders    map[string][]string `json:"requestHeaders,omitempty"`
	ResponseHeaders   map[string][]string `json:"responseHeaders,omitempty"`
	RequestBody       string              `json:"requestBody,omitempty"`
	ResponseBody      string              `json:"responseBody,omitempty"`
	RequestTruncated  bool                `json:"requestTruncated,omitempty"`
	ResponseTruncated bool                `json:"responseTruncated,omitempty"`
}

type edgeInspector struct {
	Enabled       bool               `json:"enabled"`
	Until         *string            `json:"until"`
	CaptureBodies bool               `json:"captureBodies"`
	Requests      []edgeInspectEntry `json:"requests"`
}

type edgeReplayResult struct {
	Status     int                 `json:"status"`
	DurationMs int64               `json:"durationMs"`
	Headers    map[string][]string `json:"headers"`
	BodyBase64 string              `json:"bodyBase64"`
	Truncated  bool                `json:"truncated"`
}
