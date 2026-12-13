// Package edge is the dial-out connector agent of AQS Edge (agent protocol v1,
// aqs-cloud/edge-build/CONTRACT.md §2).
package edge

import (
	"encoding/json"
	"errors"
	"io"
)

// Wire types: a copy of hubfly-edge/internal/protocol/protocol.go and
// model.Assignment (the CLI must not import hubedge); change both together.

const protocolVersion = 1

// maxLine bounds the JSON header line that opens every stream.
const maxLine = 4096

// Assignment tells the agent which local target an origin uses (informational).
type Assignment struct {
	ProxyID  string `json:"proxyId"`
	OriginID string `json:"originId"`
	Target   string `json:"target"`
	Scheme   string `json:"scheme"`
	// Hosts are the public names (HTTP) or "tcp.<region>:<port>" for TCP, for display.
	Hosts []string `json:"hosts,omitempty"`
}

type helloMsg struct {
	Type     string `json:"type"` // "hello"
	Protocol int    `json:"protocol"`
	Server   string `json:"server"`
}

type authenticateMsg struct {
	Type     string `json:"type"` // "authenticate"
	Token    string `json:"token"`
	Version  string `json:"version"`
	OS       string `json:"os"`
	Arch     string `json:"arch"`
	Hostname string `json:"hostname"`
	AgentID  string `json:"agentId"`
}

// controlMsg decodes either "authenticated" or "error".
type controlMsg struct {
	Type        string       `json:"type"`
	ConnectorID string       `json:"connectorId,omitempty"`
	SessionID   string       `json:"sessionId,omitempty"`
	Assignments []Assignment `json:"assignments,omitempty"`
	Code        string       `json:"code,omitempty"`
	Message     string       `json:"message,omitempty"`
}

// streamHeader is the first line Hubedge writes on every stream it opens.
type streamHeader struct {
	Type        string       `json:"type"` // dial | assignments | ping
	Address     string       `json:"address,omitempty"`
	TLS         bool         `json:"tls,omitempty"`
	TLSVerify   bool         `json:"tlsVerify,omitempty"`
	ServerName  string       `json:"serverName,omitempty"`
	ProxyID     string       `json:"proxyId,omitempty"`
	OriginID    string       `json:"originId,omitempty"`
	Assignments []Assignment `json:"assignments,omitempty"`
}

// streamReply is the agent's one-line answer: connected | ok | pong | error.
type streamReply struct {
	Type    string `json:"type"`
	Code    string `json:"code,omitempty"`
	Message string `json:"message,omitempty"`
}

func writeLine(w io.Writer, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if len(b)+1 > maxLine {
		return errors.New("edge: line too long")
	}
	_, err = w.Write(append(b, '\n'))
	return err
}

// readLine reads one JSON line into v without reading past the newline.
func readLine(r io.Reader, v any) error {
	buf := make([]byte, 0, 256)
	one := make([]byte, 1)
	for {
		n, err := r.Read(one)
		if n == 1 {
			if one[0] == '\n' {
				return json.Unmarshal(buf, v)
			}
			buf = append(buf, one[0])
			if len(buf) > maxLine {
				return errors.New("edge: line too long")
			}
		}
		if err != nil {
			if err == io.EOF && len(buf) == 0 {
				return io.EOF
			}
			return err
		}
	}
}
