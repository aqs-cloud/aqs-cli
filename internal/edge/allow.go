package edge

import (
	"fmt"
	"net"
	"strings"
)

// Allowlist decides which local targets the agent may dial. Loopback
// (127.0.0.0/8, ::1, localhost) is always allowed; unspecified addresses
// (0.0.0.0, ::) never are.
type Allowlist struct {
	hostPorts map[string]bool // normalized "host:port"
	hosts     map[string]bool // normalized host
	nets      []*net.IPNet
}

// ParseAllow parses --allow entries: host:port, host (name or IP) or CIDR.
func ParseAllow(list []string) (*Allowlist, error) {
	a := &Allowlist{hostPorts: map[string]bool{}, hosts: map[string]bool{}}
	for _, raw := range list {
		e := strings.TrimSpace(raw)
		if e == "" {
			continue
		}
		if strings.Contains(e, "/") {
			_, n, err := net.ParseCIDR(e)
			if err != nil {
				return nil, fmt.Errorf("invalid --allow %q: %v", raw, err)
			}
			if ones, _ := n.Mask.Size(); ones == 0 {
				return nil, fmt.Errorf("invalid --allow %q: allowing every address is not permitted", raw)
			}
			a.nets = append(a.nets, n)
			continue
		}
		if host, port, err := net.SplitHostPort(e); err == nil {
			h := normHost(host)
			if h == "" || port == "" || isUnspecified(h) {
				return nil, fmt.Errorf("invalid --allow %q", raw)
			}
			a.hostPorts[net.JoinHostPort(h, port)] = true
			continue
		}
		h := normHost(strings.TrimSuffix(strings.TrimPrefix(e, "["), "]"))
		if h == "" || strings.ContainsAny(h, " :") && net.ParseIP(h) == nil || isUnspecified(h) {
			return nil, fmt.Errorf("invalid --allow %q", raw)
		}
		a.hosts[h] = true
	}
	return a, nil
}

// Allowed reports whether address (host:port) may be dialed.
func (a *Allowlist) Allowed(address string) bool {
	host, port, err := net.SplitHostPort(address)
	if err != nil || port == "" {
		return false
	}
	h := normHost(host)
	if h == "" || isUnspecified(h) {
		return false
	}
	ip := net.ParseIP(h)
	if h == "localhost" || ip != nil && ip.IsLoopback() {
		return true
	}
	if a == nil {
		return false
	}
	if a.hosts[h] || a.hostPorts[net.JoinHostPort(h, port)] {
		return true
	}
	if ip != nil {
		for _, n := range a.nets {
			if n.Contains(ip) {
				return true
			}
		}
	}
	return false
}

// normHost lowercases names and canonicalizes IPs ("::FFFF:7f00:1" → "127.0.0.1").
func normHost(h string) string {
	h = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(h), "."))
	if ip := net.ParseIP(h); ip != nil {
		return ip.String()
	}
	return h
}

func isUnspecified(h string) bool {
	ip := net.ParseIP(h)
	return ip != nil && ip.IsUnspecified()
}
