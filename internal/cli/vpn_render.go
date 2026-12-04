package cli

import (
	"errors"
	"fmt"
	"math"
	"os"
	"strings"
	"time"

	"golang.org/x/term"
)

// Plain-words output for `hubfly vpn`: link sentences, issues, API errors,
// rates and sparklines.

// vpnOutIsTerminal decides whether sparklines are drawn (tests replace it).
var vpnOutIsTerminal = func() bool { return term.IsTerminal(int(os.Stdout.Fd())) }

// vpnAPIError says a Dashboard VPN error in plain words. The wrapped
// *apiError keeps exit codes intact.
func vpnAPIError(err error) error {
	var apiErr *apiError
	if err == nil || !errors.As(err, &apiErr) {
		return err
	}
	code := strings.ToUpper(apiErr.Code)
	hint := ""
	switch {
	case strings.Contains(code, "NOT_ENABLED"):
		hint = "Hubfly space VPN is not enabled for this account yet."
	case strings.Contains(code, "DEPOSIT"):
		hint = "Creating a network needs a first payment of $5: add funds in the Dashboard under Billing, then try again."
	case strings.Contains(code, "CALLER_NOT_ALLOWED"):
		hint = "Scoped tokens and machine credentials cannot manage the VPN; sign in with: hubfly login"
	case strings.Contains(code, "LIMIT"):
		hint = "This workspace reached its VPN limit; remove what is unused or ask support for more."
	case strings.Contains(code, "NAME_TAKEN"), strings.Contains(code, "DUPLICATE"):
		hint = "That name is already in use; pick another."
	case strings.Contains(code, "HUB_UNREACHABLE"), strings.Contains(code, "HUB_UNAVAILABLE"):
		hint = "The VPN hub did not answer; saved settings are kept and applied when it is back. Try again shortly."
	case strings.Contains(code, "LINK_INVALID"), strings.Contains(code, "VALIDATION"):
		hint = "The link was refused; see what is wrong with: hubfly vpn links add ... --dry-run"
	case strings.HasPrefix(code, "VPN_") && strings.Contains(code, "NOT_FOUND"):
		hint = "It may have been removed, or it belongs to another workspace (use --org <organization>)."
	case apiErr.Status == 403:
		hint = "Only the owner or an organization admin can change VPN networks; other members can view."
	}
	issues := vpnIssuesFromDetails(apiErr.Details)
	if hint == "" && len(issues) == 0 {
		return err
	}
	text := err.Error()
	if hint != "" {
		text += "\n" + hint
	}
	for _, issue := range issues {
		text += "\n" + vpnIssueLine(issue)
	}
	return fmt.Errorf("%w%s", err, strings.TrimPrefix(text, err.Error()))
}

// vpnIssuesFromDetails reads a refused save's issue list from the error
// details ([{severity, code, message}] or {issues: [...]}).
func vpnIssuesFromDetails(details any) []vpnLinkIssue {
	if typed, ok := details.(map[string]any); ok {
		details = typed["issues"]
	}
	items, ok := details.([]any)
	if !ok {
		return nil
	}
	issues := []vpnLinkIssue{}
	for _, item := range items {
		entry, ok := item.(map[string]any)
		if !ok {
			continue
		}
		issue := vpnLinkIssue{Severity: "error"}
		if value, ok := entry["severity"].(string); ok && value != "" {
			issue.Severity = value
		}
		issue.Code, _ = entry["code"].(string)
		issue.Message, _ = entry["message"].(string)
		if issue.Code != "" || issue.Message != "" {
			issues = append(issues, issue)
		}
	}
	return issues
}

// vpnIssueWords are the fallback sentences for issues that come without a
// message, and the "what to do" that follows the hub's own message.
var vpnIssueWords = map[string][2]string{
	"unknown_node":               {"A node named in the link does not exist.", "List nodes with: hubfly vpn nodes <network>"},
	"empty_selector":             {"A tag or selector matches no node yet.", ""},
	"needs_router_role":          {"The destination must be a router to open networks behind it.", "Add --enable-roles, or: hubfly vpn nodes role <node> --router on"},
	"needs_exit_role":            {"The destination must be an exit to open the internet.", "Add --enable-roles, or: hubfly vpn nodes role <node> --exit on"},
	"needs_hop_role":             {"Every --through node must be a hop.", "Add --enable-roles, or: hubfly vpn nodes role <node> --hop on"},
	"box_exit_not_allowed":       {"A Hubfly Box cannot be an exit or a hop on this account.", ""},
	"connector_destination_only": {"A Box connector can only be a destination.", ""},
	"sdk_source_only":            {"An SDK node can only be a source.", ""},
	"route_clash":                {"Another link already routes an overlapping range for these sources.", ""},
	"exit_clash":                 {"These sources already use another exit.", ""},
	"cidr_overlaps_network":      {"The range overlaps the VPN network's own range.", ""},
	"cidr_not_allowed":           {"The range is not a private range that can be routed.", ""},
	"hop_loop":                   {"The --through list visits a node twice or includes an end of the link.", ""},
	"too_many_hops":              {"A link can pass at most 4 hops.", ""},
	"path_needs_auto_for_hops":   {"A link with --through needs --path auto.", ""},
	"invalid_ports":              {"A port rule is not valid.", "Use forms like tcp:22, tcp:8000-8100, udp:53, icmp"},
	"duplicate_link":             {"An identical link already exists.", ""},
	"limit_reached":              {"This network reached its link limit.", ""},
}

func vpnIssueLine(issue vpnLinkIssue) string {
	label := "Problem"
	if issue.Severity == "warning" {
		label = "Warning"
	}
	words := vpnIssueWords[issue.Code]
	message := strings.TrimSpace(issue.Message)
	if message == "" {
		message = words[0]
	}
	if message == "" {
		message = issue.Code
	}
	line := "  " + label + ": " + message
	if words[1] != "" {
		line += "\n    " + words[1]
	}
	return line
}

func vpnSelectorLabel(selector vpnSelector, nodeName func(string) string) string {
	switch selector.Kind {
	case "all":
		return "every node"
	case "tag":
		return "tag:" + selector.Tag
	}
	return nodeName(selector.NodeID)
}

func vpnPortsLabel(ports []vpnPortRule) string {
	if len(ports) == 0 {
		return "all traffic"
	}
	parts := make([]string, 0, len(ports))
	for _, rule := range ports {
		switch {
		case rule.Protocol == "any":
			parts = append(parts, "all traffic")
		case rule.Protocol == "icmp":
			parts = append(parts, "ping")
		case len(rule.Ports) == 0:
			parts = append(parts, "all "+rule.Protocol)
		default:
			parts = append(parts, rule.Protocol+" "+strings.Join(rule.Ports, ", "))
		}
	}
	return strings.Join(parts, "; ")
}

// vpnLinkSentence says a link as one sentence, the same words as
// vpnLinkSentence in hubfly-dashboard/shared/vpn.ts.
func vpnLinkSentence(link vpnLink, nodeName func(string) string) string {
	sources := make([]string, 0, len(link.From))
	for _, selector := range link.From {
		sources = append(sources, vpnSelectorLabel(selector, nodeName))
	}
	from := strings.Join(sources, ", ")
	if from == "" {
		from = "nobody"
	}
	to := vpnSelectorLabel(link.To, nodeName)
	target := to
	switch link.What.Kind {
	case "internet":
		target = "the internet through " + to
	case "cidrs":
		target = strings.Join(link.What.CIDRs, ", ") + " behind " + to
	}
	sentence := from + " can reach " + target
	if len(link.Ports) > 0 {
		sentence += " on " + vpnPortsLabel(link.Ports)
	}
	if len(link.Through) > 0 {
		hops := make([]string, 0, len(link.Through))
		for _, id := range link.Through {
			hops = append(hops, nodeName(id))
		}
		sentence += " by way of " + strings.Join(hops, ", then ")
	}
	return sentence
}

// vpnNodeNamer returns the name of a node id, or "a removed node".
func vpnNodeNamer(nodes []vpnNode, live []vpnLiveNode) func(string) string {
	names := map[string]string{}
	for _, node := range live {
		if node.Ephemeral != nil {
			names[node.NodeID] = node.Ephemeral.Name
		}
	}
	for _, node := range nodes {
		names[node.ID] = node.Name
	}
	return func(id string) string {
		if name := names[id]; name != "" {
			return name
		}
		return "a removed node"
	}
}

func vpnRolesLabel(roles vpnRoles) string {
	parts := []string{}
	if roles.Router {
		parts = append(parts, "router")
	}
	if roles.Exit {
		parts = append(parts, "exit")
	}
	if roles.Hop {
		parts = append(parts, "hop")
	}
	if len(parts) == 0 {
		return "-"
	}
	return strings.Join(parts, ",")
}

func vpnKindLabel(kind string) string {
	switch kind {
	case "box_agent":
		return "box"
	case "box_connector":
		return "box (connector)"
	}
	return kind
}

func vpnPathLabel(path string) string {
	switch path {
	case "relay_tcp":
		return "relay (TCP 443)"
	case "none":
		return "no path"
	}
	return path
}

// vpnPathsLabel counts a node's peers by path: "2 direct, 1 relay".
func vpnPathsLabel(peers []vpnLivePeer) string {
	if len(peers) == 0 {
		return "-"
	}
	counts := map[string]int{}
	for _, peer := range peers {
		key := peer.Path
		if key == "relay_tcp" {
			key = "relay"
		}
		if key == "none" {
			key = "down"
		}
		counts[key]++
	}
	parts := []string{}
	for _, key := range []string{"direct", "relay", "hop", "down"} {
		if counts[key] > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", counts[key], key))
		}
	}
	return strings.Join(parts, ", ")
}

// vpnRate formats bits per second.
func vpnRate(bps float64) string {
	switch {
	case bps >= 1e9:
		return fmt.Sprintf("%.1f Gbit/s", bps/1e9)
	case bps >= 1e6:
		return fmt.Sprintf("%.1f Mbit/s", bps/1e6)
	case bps >= 1e3:
		return fmt.Sprintf("%.1f kbit/s", bps/1e3)
	}
	return fmt.Sprintf("%.0f bit/s", bps)
}

func vpnTrafficLabel(rx, tx float64) string {
	return "in " + vpnRate(rx) + ", out " + vpnRate(tx)
}

// vpnMetricValue formats one sample by the unit its name carries.
func vpnMetricValue(metric string, value float64) string {
	switch {
	case strings.HasSuffix(metric, "bps"):
		return vpnRate(value)
	case strings.HasSuffix(metric, "_bytes"):
		return formatBytes(int64(value))
	case strings.Contains(metric, "_ms"):
		return fmt.Sprintf("%.1f ms", value)
	case strings.HasSuffix(metric, "_pct"):
		return fmt.Sprintf("%.1f%%", value)
	case strings.HasSuffix(metric, "_ps"), strings.HasSuffix(metric, "pps"):
		return fmt.Sprintf("%.2f/s", value)
	case strings.HasSuffix(metric, "_s"):
		return fmt.Sprintf("%.0f s", value)
	case metric == "path":
		names := []string{"no path", "relay (TCP 443)", "relay", "hop", "direct"}
		if index := int(math.Round(value)); index >= 0 && index < len(names) {
			return names[index]
		}
	}
	if value == math.Trunc(value) {
		return fmt.Sprintf("%.0f", value)
	}
	return fmt.Sprintf("%.2f", value)
}

// vpnSeriesStats returns the last, mean and highest sample and the samples.
func vpnSeriesStats(series vpnMetricSeries) (last, mean, highest float64, values []float64) {
	sum := 0.0
	for _, point := range series.Points {
		if point[1] == nil {
			continue
		}
		value := *point[1]
		values = append(values, value)
		sum += value
		last = value
		if len(values) == 1 || value > highest {
			highest = value
		}
	}
	if len(values) > 0 {
		mean = sum / float64(len(values))
	}
	return last, mean, highest, values
}

// vpnSparkline draws values as block characters, at most width wide.
func vpnSparkline(values []float64, width int) string {
	if len(values) == 0 || width <= 0 {
		return ""
	}
	if len(values) > width {
		// Keep the highest sample of each bucket so spikes stay visible.
		buckets := make([]float64, width)
		for index := range buckets {
			start, end := index*len(values)/width, (index+1)*len(values)/width
			buckets[index] = values[start]
			for _, value := range values[start:end] {
				buckets[index] = math.Max(buckets[index], value)
			}
		}
		values = buckets
	}
	low, high := values[0], values[0]
	for _, value := range values {
		low, high = math.Min(low, value), math.Max(high, value)
	}
	blocks := []rune("▁▂▃▄▅▆▇█")
	var builder strings.Builder
	for _, value := range values {
		index := 0
		if high > low {
			index = int((value - low) / (high - low) * float64(len(blocks)-1))
		}
		builder.WriteRune(blocks[index])
	}
	return builder.String()
}

// vpnTime shows an ISO time in local time, or "-" when there is none.
func vpnTime(value string) string {
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		if value == "" {
			return "-"
		}
		return value
	}
	return parsed.Local().Format("2006-01-02 15:04:05")
}

func vpnTimePtr(value *string) string {
	if value == nil {
		return "-"
	}
	return vpnTime(*value)
}

func vpnTagsLabel(tags []string) string {
	if len(tags) == 0 {
		return "-"
	}
	return strings.Join(tags, ",")
}
