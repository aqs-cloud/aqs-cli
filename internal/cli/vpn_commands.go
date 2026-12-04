package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"
)

// `hubfly vpn`: Hubfly space VPN networks, nodes, enrollment keys, links,
// checks, traffic and the local machine. Shares the flag parsing, JSON
// output and prompts of `hubfly realtime` and `hubfly analytics`.

const vpnUsageText = `Hubfly space VPN (private networks between your machines, Boxes and code):
  hubfly vpn networks [list] [--json]
  hubfly vpn networks create <name> [--range <cidr>] [--description <text>] [--json]
  hubfly vpn networks show <network> [--json]
  hubfly vpn networks delete <network> [--yes]

Nodes:
  hubfly vpn nodes <network> [--json]
  hubfly vpn nodes show [<network>] <node> [--json]
  hubfly vpn nodes rename [<network>] <node> <new-name>
  hubfly vpn nodes tag [<network>] <node> [--add <tag>]... [--remove <tag>]... [--set <a,b>]
  hubfly vpn nodes role [<network>] <node> [--router on|off] [--exit on|off] [--hop on|off] [--yes]
  hubfly vpn nodes disable|enable [<network>] <node>
  hubfly vpn nodes remove [<network>] <node> [--yes]

Enrollment keys:
  hubfly vpn keys <network> [--json]
  hubfly vpn keys create <network> [--name <name>] [--reusable] [--expires 30m] [--kind device|box|sdk]
                         [--lifetime permanent|temporary|ephemeral] [--ttl 8h] [--tag <tag>]... [--json]
  hubfly vpn keys revoke [<network>] <key> [--yes]

Links (who can reach what):
  hubfly vpn links <network> [--json]
  hubfly vpn links add <network> --from <a,tag:ci> --to <b> [--what node|internet|<cidr,...>] [--localhost]
                       [--port tcp:22,udp:53,icmp] [--through <h1,h2>] [--path auto|direct|relay]
                       [--until 2h] [--name <name>] [--enable-roles] [--dry-run] [--json]
  hubfly vpn links rm [<network>] <link> [--yes]
  hubfly vpn links enable|disable [<network>] <link>

Watch:
  hubfly vpn check <network> <from> <to> [--tcp|--udp|--icmp] [--port <n>] [--json]
  hubfly vpn top <network> [--by node|link|pair] [--range 1h] [--json]
  hubfly vpn metrics <network> [--node <node>] [--peer <node>] [--link <link>] [--range 1h]
                     [--metric <a,b>] [--json]
  hubfly vpn events <network> [--follow] [--node <node>] [--limit <n>] [--json]
  hubfly vpn activity <network> [--limit <n>] [--json]

This machine:
  hubfly vpn up [<network>] [--name <name>] [--ephemeral] [--yes]
  hubfly vpn down
  hubfly vpn status [--json]
  hubfly vpn doctor

<network> is a network id, slug or name; it may be left out when you have exactly one network.
<node> is a node id, name or VPN address; <key> a key id, name or prefix (hfvk_…); <link> a link id or
name. Every command takes --org <id|slug> for an organization's networks. In links, --from and --to
take node names, tag:<name> or all. A key's secret is printed once. Ranges: 15m, 1h, 6h, 24h, 7d, 30d.`

func printVPNUsage() {
	_, _ = fmt.Fprintln(rtOut, vpnUsageText)
}

func runVPNGroup(args []string) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		printVPNUsage()
		return nil
	}
	command, rest := args[0], args[1:]
	switch command {
	case "networks", "network", "net":
		return runVPNNetworksGroup(rest)
	case "nodes", "node":
		return runVPNNodesGroup(rest)
	case "keys", "key":
		return runVPNKeysGroup(rest)
	case "links", "link":
		return runVPNLinksGroup(rest)
	case "check":
		return vpnCheckFlow(rest)
	case "top":
		return vpnTopFlow(rest)
	case "metrics":
		return vpnMetricsFlow(rest)
	case "events":
		return vpnEventsFlow(rest)
	case "activity", "audit":
		return vpnActivityFlow(rest)
	case "up", "join":
		return vpnUpFlow(rest)
	case "down":
		return vpnAgentFlow("down", rest)
	case "status":
		return vpnAgentFlow("status", rest)
	case "doctor":
		return vpnAgentFlow("doctor", rest)
	default:
		return fmt.Errorf("unknown vpn command %q (run: hubfly vpn help)", command)
	}
}

func runVPNNetworksGroup(args []string) error {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return vpnNetworksListFlow(args)
	}
	command, rest := args[0], args[1:]
	switch command {
	case "list", "ls":
		return vpnNetworksListFlow(rest)
	case "create", "new", "add":
		return vpnNetworksCreateFlow(rest)
	case "show", "info":
		return vpnNetworksShowFlow(rest)
	case "delete", "remove", "rm":
		return vpnNetworksDeleteFlow(rest)
	default:
		return fmt.Errorf("unknown vpn networks command %q (run: hubfly vpn help)", command)
	}
}

func runVPNNodesGroup(args []string) error {
	if len(args) == 0 {
		return vpnNodesListFlow(args)
	}
	command, rest := args[0], args[1:]
	switch command {
	case "list", "ls":
		return vpnNodesListFlow(rest)
	case "show", "info":
		return vpnNodesShowFlow(rest)
	case "rename":
		return vpnNodesRenameFlow(rest)
	case "tag", "tags":
		return vpnNodesTagFlow(rest)
	case "role", "roles":
		return vpnNodesRoleFlow(rest)
	case "disable":
		return vpnNodesEnabledFlow(false, rest)
	case "enable":
		return vpnNodesEnabledFlow(true, rest)
	case "remove", "rm", "delete":
		return vpnNodesRemoveFlow(rest)
	default:
		return vpnNodesListFlow(args)
	}
}

func runVPNKeysGroup(args []string) error {
	if len(args) == 0 {
		return vpnKeysListFlow(args)
	}
	command, rest := args[0], args[1:]
	switch command {
	case "list", "ls":
		return vpnKeysListFlow(rest)
	case "create", "new", "add":
		return vpnKeysCreateFlow(rest)
	case "revoke", "rm", "delete":
		return vpnKeysRevokeFlow(rest)
	default:
		return vpnKeysListFlow(args)
	}
}

func runVPNLinksGroup(args []string) error {
	if len(args) == 0 {
		return vpnLinksListFlow(args)
	}
	command, rest := args[0], args[1:]
	switch command {
	case "list", "ls":
		return vpnLinksListFlow(rest)
	case "add", "create", "new":
		return vpnLinksAddFlow(rest)
	case "rm", "remove", "delete":
		return vpnLinksRemoveFlow(rest)
	case "enable":
		return vpnLinksEnabledFlow(true, rest)
	case "disable":
		return vpnLinksEnabledFlow(false, rest)
	default:
		return vpnLinksListFlow(args)
	}
}

// ---------------------------------------------------------------------------
// Parsing and resolution
// ---------------------------------------------------------------------------

// vpnCall is a parsed command: the token, the network and what followed it.
type vpnCall struct {
	token   string
	orgID   string
	network vpnNetwork
	args    []string
}

func newVPNFlags(name string) (*flag.FlagSet, *string) {
	fs := flag.NewFlagSet("vpn "+name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	org := fs.String("org", "", "")
	fs.StringVar(org, "o", "", "")
	return fs, org
}

// vpnParse parses flags, signs in and resolves --org to an organization id.
func vpnParse(fs *flag.FlagSet, org *string, args []string, usage string) (string, string, []string, error) {
	positionals, err := parseRealtimeArgs(fs, args, usage)
	if err != nil {
		return "", "", nil, err
	}
	token, err := ensureAuth(true)
	if err != nil {
		return "", "", nil, err
	}
	orgID := ""
	if ref := strings.TrimSpace(*org); ref != "" {
		found, orgErr := resolveStorageOrganization(token, ref)
		if orgErr != nil {
			return "", "", nil, orgErr
		}
		orgID = found.ID
	}
	return token, orgID, positionals, nil
}

// vpnBegin parses "[<network>] <count more arguments>" and resolves the
// network; it may be left out when the workspace has exactly one.
func vpnBegin(fs *flag.FlagSet, org *string, args []string, usage string, count int) (vpnCall, error) {
	token, orgID, positionals, err := vpnParse(fs, org, args, usage)
	if err != nil {
		return vpnCall{}, err
	}
	ref := ""
	switch len(positionals) {
	case count:
	case count + 1:
		ref, positionals = positionals[0], positionals[1:]
	default:
		return vpnCall{}, fmt.Errorf("usage: %s", usage)
	}
	network, err := resolveVPNNetwork(token, orgID, ref)
	if err != nil {
		return vpnCall{}, err
	}
	return vpnCall{token: token, orgID: orgID, network: network, args: positionals}, nil
}

func vpnNetworkNames(networks []vpnNetwork) string {
	parts := make([]string, 0, len(networks))
	for _, network := range networks {
		parts = append(parts, fmt.Sprintf("%s (%s)", network.Name, network.ID))
	}
	return strings.Join(parts, ", ")
}

// resolveVPNNetwork finds a network by id, then slug or name. Without a
// reference it uses the only network, or asks when there are several.
func resolveVPNNetwork(token, orgID, ref string) (vpnNetwork, error) {
	networks, _, err := fetchVPNNetworks(token, orgID)
	if err != nil {
		return vpnNetwork{}, err
	}
	ref = strings.TrimSpace(ref)
	if ref == "" {
		switch len(networks) {
		case 0:
			return vpnNetwork{}, errors.New("no VPN networks found; create one with: hubfly vpn networks create <name>")
		case 1:
			return networks[0], nil
		}
		if !rtInteractive() {
			return vpnNetwork{}, fmt.Errorf("invalid arguments: you have %d networks (%s); name one", len(networks), vpnNetworkNames(networks))
		}
		_, _ = fmt.Fprintln(rtOut, "Networks:")
		for index, network := range networks {
			_, _ = fmt.Fprintf(rtOut, "  %d) %s (%s)\n", index+1, network.Name, network.CIDR4)
		}
		choice, promptErr := promptNumber("Which network? ", len(networks))
		if promptErr != nil {
			return vpnNetwork{}, promptErr
		}
		return networks[choice-1], nil
	}
	var matches []vpnNetwork
	for _, network := range networks {
		if network.ID == ref {
			return network, nil
		}
		if strings.EqualFold(network.Slug, ref) || strings.EqualFold(network.Name, ref) {
			matches = append(matches, network)
		}
	}
	switch len(matches) {
	case 1:
		return matches[0], nil
	case 0:
		// An id of a network in another workspace still opens directly.
		if !strings.ContainsAny(ref, " /") {
			var direct vpnNetwork
			if _, directErr := vpnGet(token, vpnNetworkPath(ref), &direct); directErr == nil && direct.ID != "" {
				return direct, nil
			}
		}
		return vpnNetwork{}, fmt.Errorf("network '%s' not found (list them with: hubfly vpn networks; use --org for an organization)", ref)
	}
	return vpnNetwork{}, fmt.Errorf("network '%s' is ambiguous (%s); use the network id", ref, vpnNetworkNames(matches))
}

// resolveVPNNode finds a node by id, then name, DNS name or VPN address.
func resolveVPNNode(nodes []vpnNode, ref string) (vpnNode, error) {
	ref = strings.TrimSpace(ref)
	var matches []vpnNode
	for _, node := range nodes {
		if node.ID == ref {
			return node, nil
		}
		if strings.EqualFold(node.Name, ref) || strings.EqualFold(node.DNSName, ref) || (ref != "" && (node.IP4 == ref || node.IP6 == ref)) {
			matches = append(matches, node)
		}
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	if len(matches) > 1 {
		return vpnNode{}, fmt.Errorf("node '%s' is ambiguous; use the node id", ref)
	}
	names := make([]string, 0, len(nodes))
	for _, node := range nodes {
		names = append(names, node.Name)
	}
	if len(names) == 0 {
		return vpnNode{}, fmt.Errorf("node '%s' not found: this network has no nodes yet (add this machine with: hubfly vpn up)", ref)
	}
	return vpnNode{}, fmt.Errorf("node '%s' not found (nodes: %s)", ref, strings.Join(names, ", "))
}

func resolveVPNKey(keys []vpnKey, ref string) (vpnKey, error) {
	var matches []vpnKey
	for _, key := range keys {
		if key.ID == ref {
			return key, nil
		}
		if strings.EqualFold(key.Name, ref) || key.DisplayPrefix == ref {
			matches = append(matches, key)
		}
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	if len(matches) > 1 {
		return vpnKey{}, fmt.Errorf("key '%s' is ambiguous; use the key id", ref)
	}
	return vpnKey{}, fmt.Errorf("key '%s' not found (list them with: hubfly vpn keys <network>)", ref)
}

func resolveVPNLink(links []vpnLink, ref string) (vpnLink, error) {
	var matches []vpnLink
	for _, link := range links {
		if link.ID == ref {
			return link, nil
		}
		if strings.EqualFold(link.Name, ref) {
			matches = append(matches, link)
		}
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	if len(matches) > 1 {
		ids := make([]string, 0, len(matches))
		for _, match := range matches {
			ids = append(ids, match.ID)
		}
		return vpnLink{}, fmt.Errorf("link '%s' is ambiguous; use one of the link ids: %s", ref, strings.Join(ids, ", "))
	}
	return vpnLink{}, fmt.Errorf("link '%s' not found (list them with: hubfly vpn links <network>)", ref)
}

// vpnNodeOf loads the network's nodes and resolves one.
func vpnNodeOf(call vpnCall, ref string) (vpnNode, error) {
	nodes, _, err := fetchVPNNodes(call.token, call.network.ID)
	if err != nil {
		return vpnNode{}, err
	}
	return resolveVPNNode(nodes, ref)
}

// vpnConfirm asks a yes/no question unless --yes was given.
func vpnConfirm(yes bool, question string) (bool, error) {
	if yes {
		return true, nil
	}
	if !rtInteractive() {
		return false, errors.New("invalid arguments: confirmation required; re-run with --yes")
	}
	return promptYesNo(question, false)
}

func vpnPrintRaw(raw json.RawMessage) error {
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return err
	}
	return rtPrintJSON(value)
}

// vpnSendDecode runs a mutation and returns the answer both decoded and raw.
func vpnSendDecode(method, token, requestURL string, body, out any) (json.RawMessage, error) {
	var raw json.RawMessage
	if err := vpnSend(method, token, requestURL, body, &raw); err != nil {
		return nil, err
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return nil, err
		}
	}
	return raw, nil
}

func vpnTable() *tabwriter.Writer {
	return tabwriter.NewWriter(rtOut, 0, 2, 2, ' ', 0)
}

var vpnRanges = []string{"15m", "1h", "6h", "24h", "7d", "30d"}

func vpnCheckRange(value string) error {
	if !containsString(vpnRanges, value) {
		return fmt.Errorf("invalid arguments: --range must be one of %s", strings.Join(vpnRanges, ", "))
	}
	return nil
}

// ---------------------------------------------------------------------------
// networks
// ---------------------------------------------------------------------------

func vpnNetworksListFlow(args []string) error {
	const usage = "hubfly vpn networks [list] [--org <organization>] [--json]"
	fs, org := newVPNFlags("networks list")
	asJSON := fs.Bool("json", false, "")
	token, orgID, positionals, err := vpnParse(fs, org, args, usage)
	if err != nil {
		return err
	}
	if len(positionals) > 0 {
		return fmt.Errorf("usage: %s", usage)
	}
	networks, raw, err := fetchVPNNetworks(token, orgID)
	if err != nil {
		return err
	}
	if *asJSON {
		return vpnPrintRaw(raw)
	}
	if len(networks) == 0 {
		_, _ = fmt.Fprintln(rtOut, "No VPN networks found. Create one with: hubfly vpn networks create <name>")
		return nil
	}
	tw := vpnTable()
	_, _ = fmt.Fprintln(tw, "NAME\tSLUG\tRANGE\tNODES\tLINKS\tKEYS\tHUB\tID")
	for _, network := range networks {
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%d\t%d\t%d\t%s\t%s\n", network.Name, network.Slug, network.CIDR4,
			network.Counts.Nodes, network.Counts.Links, network.Counts.Keys, network.HubSyncState, network.ID)
	}
	return tw.Flush()
}

func printVPNNetwork(network vpnNetwork) error {
	tw := vpnTable()
	_, _ = fmt.Fprintf(tw, "Name:\t%s\n", network.Name)
	_, _ = fmt.Fprintf(tw, "ID:\t%s\n", network.ID)
	_, _ = fmt.Fprintf(tw, "Range:\t%s\n", network.CIDR4)
	if network.CIDR6 != "" {
		_, _ = fmt.Fprintf(tw, "IPv6 range:\t%s\n", network.CIDR6)
	}
	_, _ = fmt.Fprintf(tw, "Names:\t<node>.%s\n", network.Domain)
	if network.Description != nil && *network.Description != "" {
		_, _ = fmt.Fprintf(tw, "Description:\t%s\n", *network.Description)
	}
	_, _ = fmt.Fprintf(tw, "Nodes / links / keys:\t%d / %d / %d\n", network.Counts.Nodes, network.Counts.Links, network.Counts.Keys)
	hub := network.HubSyncState
	if network.HubSyncError != nil && *network.HubSyncError != "" {
		hub += " (" + *network.HubSyncError + ")"
	}
	if network.HubURL != nil {
		hub += " at " + *network.HubURL
	}
	_, _ = fmt.Fprintf(tw, "Hub:\t%s\n", hub)
	_, _ = fmt.Fprintf(tw, "Created:\t%s\n", vpnTime(network.CreatedAt))
	return tw.Flush()
}

func vpnNetworksCreateFlow(args []string) error {
	const usage = "hubfly vpn networks create <name> [--range <cidr>] [--description <text>] [--org <organization>] [--json]"
	fs, org := newVPNFlags("networks create")
	cidr := fs.String("range", "", "")
	description := fs.String("description", "", "")
	asJSON := fs.Bool("json", false, "")
	token, orgID, positionals, err := vpnParse(fs, org, args, usage)
	if err != nil {
		return err
	}
	if len(positionals) != 1 || strings.TrimSpace(positionals[0]) == "" {
		return fmt.Errorf("usage: %s", usage)
	}
	body := map[string]any{"name": strings.TrimSpace(positionals[0])}
	if value := strings.TrimSpace(*cidr); value != "" {
		if _, _, parseErr := net.ParseCIDR(value); parseErr != nil {
			return fmt.Errorf("invalid arguments: --range %q is not a range like 10.90.0.0/22", value)
		}
		body["cidr4"] = value
	}
	if *description != "" {
		body["description"] = *description
	}
	if orgID != "" {
		body["organizationId"] = orgID
	}
	var network vpnNetwork
	raw, err := vpnSendDecode(http.MethodPost, token, vpnAPIPath("networks"), body, &network)
	if err != nil {
		return err
	}
	if *asJSON {
		return vpnPrintRaw(raw)
	}
	_, _ = fmt.Fprintf(rtOut, "Network '%s' created.\n", network.Name)
	if err := printVPNNetwork(network); err != nil {
		return err
	}
	_, _ = fmt.Fprintln(rtOut, "\nNext steps:")
	_, _ = fmt.Fprintf(rtOut, "  hubfly vpn up %s                 # add this machine\n", network.Slug)
	_, _ = fmt.Fprintf(rtOut, "  hubfly vpn keys create %s        # a key for another machine\n", network.Slug)
	return nil
}

func vpnNetworksShowFlow(args []string) error {
	const usage = "hubfly vpn networks show <network> [--json]"
	fs, org := newVPNFlags("networks show")
	asJSON := fs.Bool("json", false, "")
	call, err := vpnBegin(fs, org, args, usage, 0)
	if err != nil {
		return err
	}
	if *asJSON {
		return rtPrintJSON(call.network)
	}
	return printVPNNetwork(call.network)
}

func vpnNetworksDeleteFlow(args []string) error {
	const usage = "hubfly vpn networks delete <network> [--yes]"
	fs, org := newVPNFlags("networks delete")
	yes := fs.Bool("yes", false, "")
	token, orgID, positionals, err := vpnParse(fs, org, args, usage)
	if err != nil {
		return err
	}
	if len(positionals) != 1 {
		return fmt.Errorf("usage: %s", usage)
	}
	network, err := resolveVPNNetwork(token, orgID, positionals[0])
	if err != nil {
		return err
	}
	if !*yes {
		if !rtInteractive() {
			return errors.New("invalid arguments: confirmation required; re-run with --yes to delete")
		}
		confirmed, promptErr := confirmTyped(fmt.Sprintf(
			"This permanently deletes network '%s' (%s) with its %d nodes, %d links and %d keys. Every node loses its VPN connection at once.",
			network.Name, network.CIDR4, network.Counts.Nodes, network.Counts.Links, network.Counts.Keys), network.Name)
		if promptErr != nil {
			return promptErr
		}
		if !confirmed {
			_, _ = fmt.Fprintln(rtOut, "Cancelled: the name did not match.")
			return nil
		}
	}
	if err := vpnSend(http.MethodDelete, token, vpnNetworkPath(network.ID), nil, nil); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(rtOut, "Network '%s' deleted.\n", network.Name)
	return nil
}

// ---------------------------------------------------------------------------
// nodes
// ---------------------------------------------------------------------------

func vpnNodeOnlineLabel(node vpnNode, live *vpnLiveNode, hubReachable bool) string {
	switch {
	case node.State == "disabled" || node.State == "expired":
		return node.State
	case !hubReachable || live == nil:
		return "unknown"
	case live.Online:
		return "online"
	}
	return "offline"
}

func vpnNodesListFlow(args []string) error {
	const usage = "hubfly vpn nodes <network> [--json]"
	fs, org := newVPNFlags("nodes")
	asJSON := fs.Bool("json", false, "")
	call, err := vpnBegin(fs, org, args, usage, 0)
	if err != nil {
		return err
	}
	nodes, rawNodes, err := fetchVPNNodes(call.token, call.network.ID)
	if err != nil {
		return err
	}
	live, rawLive, liveErr := fetchVPNLive(call.token, call.network.ID)
	if liveErr != nil {
		debugf("vpn live state unavailable: %v", liveErr)
		rawLive = json.RawMessage("null")
	}
	if *asJSON {
		var list struct {
			Nodes json.RawMessage `json:"nodes"`
		}
		if err := json.Unmarshal(rawNodes, &list); err != nil {
			return err
		}
		return rtPrintJSON(map[string]json.RawMessage{"nodes": list.Nodes, "live": rawLive})
	}
	liveByID := map[string]*vpnLiveNode{}
	for index := range live.Nodes {
		liveByID[live.Nodes[index].NodeID] = &live.Nodes[index]
	}
	if len(nodes) == 0 && len(live.Nodes) == 0 {
		_, _ = fmt.Fprintf(rtOut, "Network '%s' has no nodes yet. Add this machine with: hubfly vpn up %s\n", call.network.Name, call.network.Slug)
		return nil
	}
	if liveErr != nil || !live.HubReachable {
		_, _ = fmt.Fprintln(rtErr, "The VPN hub did not answer: online state, paths and traffic are unknown right now.")
	}
	tw := vpnTable()
	_, _ = fmt.Fprintln(tw, "NAME\tKIND\tADDRESS\tONLINE\tPATHS\tTRAFFIC\tROLES\tTAGS")
	for _, node := range nodes {
		state := liveByID[node.ID]
		delete(liveByID, node.ID)
		paths, traffic := "-", "-"
		if state != nil && state.Online {
			paths, traffic = vpnPathsLabel(state.Peers), vpnTrafficLabel(state.RxBps, state.TxBps)
		}
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n", node.Name, vpnKindLabel(node.Kind), node.IP4,
			vpnNodeOnlineLabel(node, state, liveErr == nil && live.HubReachable), paths, traffic, vpnRolesLabel(node.Roles), vpnTagsLabel(node.Tags))
	}
	// Ephemeral nodes have no stored row: they exist only while connected.
	for _, state := range live.Nodes {
		if liveByID[state.NodeID] == nil || state.Ephemeral == nil {
			continue
		}
		online := "offline"
		if state.Online {
			online = "online"
		}
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n", state.Ephemeral.Name, vpnKindLabel(state.Ephemeral.Kind)+" (ephemeral)", state.Ephemeral.IP4,
			online, vpnPathsLabel(state.Peers), vpnTrafficLabel(state.RxBps, state.TxBps), "-", vpnTagsLabel(state.Ephemeral.Tags))
	}
	return tw.Flush()
}

func vpnNodesShowFlow(args []string) error {
	const usage = "hubfly vpn nodes show [<network>] <node> [--json]"
	fs, org := newVPNFlags("nodes show")
	asJSON := fs.Bool("json", false, "")
	call, err := vpnBegin(fs, org, args, usage, 1)
	if err != nil {
		return err
	}
	nodes, _, err := fetchVPNNodes(call.token, call.network.ID)
	if err != nil {
		return err
	}
	node, err := resolveVPNNode(nodes, call.args[0])
	if err != nil {
		return err
	}
	live, _, liveErr := fetchVPNLive(call.token, call.network.ID)
	var state *vpnLiveNode
	for index := range live.Nodes {
		if live.Nodes[index].NodeID == node.ID {
			state = &live.Nodes[index]
		}
	}
	if *asJSON {
		return rtPrintJSON(map[string]any{"node": node, "live": state})
	}
	hubReachable := liveErr == nil && live.HubReachable
	tw := vpnTable()
	_, _ = fmt.Fprintf(tw, "Name:\t%s\n", node.Name)
	_, _ = fmt.Fprintf(tw, "ID:\t%s\n", node.ID)
	_, _ = fmt.Fprintf(tw, "Kind:\t%s, %s\n", vpnKindLabel(node.Kind), node.Lifetime)
	_, _ = fmt.Fprintf(tw, "Address:\t%s\n", node.IP4)
	_, _ = fmt.Fprintf(tw, "DNS name:\t%s\n", node.DNSName)
	_, _ = fmt.Fprintf(tw, "State:\t%s\n", vpnNodeOnlineLabel(node, state, hubReachable))
	_, _ = fmt.Fprintf(tw, "Roles:\t%s\n", vpnRolesLabel(node.Roles))
	_, _ = fmt.Fprintf(tw, "Tags:\t%s\n", vpnTagsLabel(node.Tags))
	if node.Box != nil {
		_, _ = fmt.Fprintf(tw, "Box:\t%s in project %s\n", node.Box.BoxName, node.Box.ProjectName)
	}
	if node.Info != nil {
		_, _ = fmt.Fprintf(tw, "Machine:\t%s, %s, agent %s\n", rtCellPtr(node.Info.Hostname), rtCellPtr(node.Info.OS), rtCellPtr(node.Info.AgentVersion))
	}
	if node.Keys != nil {
		_, _ = fmt.Fprintf(tw, "Fingerprint:\t%s\n", node.Keys.Fingerprint)
	}
	if node.ExpiresAt != nil {
		_, _ = fmt.Fprintf(tw, "Removed at:\t%s\n", vpnTime(*node.ExpiresAt))
	}
	_, _ = fmt.Fprintf(tw, "Last seen:\t%s\n", vpnTimePtr(node.LastSeenAt))
	if state != nil && state.Online {
		_, _ = fmt.Fprintf(tw, "Traffic:\t%s\n", vpnTrafficLabel(state.RxBps, state.TxBps))
		_, _ = fmt.Fprintf(tw, "NAT:\t%s\n", state.NATType)
		enforcement := state.Enforcement
		if state.EnforcementNote != nil && *state.EnforcementNote != "" {
			enforcement += " (" + *state.EnforcementNote + ")"
		}
		_, _ = fmt.Fprintf(tw, "Link rules:\t%s\n", enforcement)
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	if state != nil && len(state.Peers) > 0 {
		name := vpnNodeNamer(nodes, live.Nodes)
		_, _ = fmt.Fprintln(rtOut, "\nPeers:")
		tw = vpnTable()
		_, _ = fmt.Fprintln(tw, "  PEER\tPATH\tTRAFFIC")
		for _, peer := range state.Peers {
			_, _ = fmt.Fprintf(tw, "  %s\t%s\t%s\n", name(peer.NodeID), vpnPathLabel(peer.Path), vpnTrafficLabel(peer.RxBps, peer.TxBps))
		}
		return tw.Flush()
	}
	return nil
}

// vpnPatchNode updates one node and returns the stored node.
func vpnPatchNode(call vpnCall, node vpnNode, body map[string]any) (vpnNode, error) {
	var updated vpnNode
	err := vpnSend(http.MethodPatch, call.token, vpnNetworkPath(call.network.ID, "nodes", node.ID), body, &updated)
	return updated, err
}

func vpnNodesRenameFlow(args []string) error {
	const usage = "hubfly vpn nodes rename [<network>] <node> <new-name>"
	fs, org := newVPNFlags("nodes rename")
	call, err := vpnBegin(fs, org, args, usage, 2)
	if err != nil {
		return err
	}
	node, err := vpnNodeOf(call, call.args[0])
	if err != nil {
		return err
	}
	updated, err := vpnPatchNode(call, node, map[string]any{"name": strings.TrimSpace(call.args[1])})
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(rtOut, "Node '%s' is now '%s' (%s).\n", node.Name, updated.Name, updated.DNSName)
	return nil
}

func vpnCleanTag(tag string) string {
	return strings.TrimPrefix(strings.ToLower(strings.TrimSpace(tag)), "tag:")
}

func vpnNodesTagFlow(args []string) error {
	const usage = "hubfly vpn nodes tag [<network>] <node> [--add <tag>]... [--remove <tag>]... [--set <a,b>]"
	fs, org := newVPNFlags("nodes tag")
	add, remove := &rtList{split: true}, &rtList{split: true}
	fs.Var(add, "add", "")
	fs.Var(remove, "remove", "")
	set := fs.String("set", "", "")
	call, err := vpnBegin(fs, org, args, usage, 1)
	if err != nil {
		return err
	}
	setGiven := false
	fs.Visit(func(f *flag.Flag) { setGiven = setGiven || f.Name == "set" })
	if !setGiven && len(add.values) == 0 && len(remove.values) == 0 {
		return fmt.Errorf("invalid arguments: give --add, --remove or --set\nusage: %s", usage)
	}
	node, err := vpnNodeOf(call, call.args[0])
	if err != nil {
		return err
	}
	tags := append([]string{}, node.Tags...)
	if setGiven {
		tags = []string{}
		for _, tag := range strings.Split(*set, ",") {
			if tag = vpnCleanTag(tag); tag != "" && !containsString(tags, tag) {
				tags = append(tags, tag)
			}
		}
	}
	for _, tag := range add.values {
		if tag = vpnCleanTag(tag); tag != "" && !containsString(tags, tag) {
			tags = append(tags, tag)
		}
	}
	kept := []string{}
	for _, tag := range tags {
		drop := false
		for _, removed := range remove.values {
			drop = drop || vpnCleanTag(removed) == tag
		}
		if !drop {
			kept = append(kept, tag)
		}
	}
	updated, err := vpnPatchNode(call, node, map[string]any{"tags": kept})
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(rtOut, "Node '%s' tags: %s\n", updated.Name, vpnTagsLabel(updated.Tags))
	return nil
}

func vpnParseOnOff(flagName, value string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "on", "true", "yes", "1":
		return true, nil
	case "off", "false", "no", "0":
		return false, nil
	}
	return false, fmt.Errorf("invalid arguments: --%s takes on or off", flagName)
}

var vpnRoleWords = map[string]string{
	"router": "forward traffic to the networks behind it",
	"exit":   "forward traffic to the internet",
	"hop":    "pass other nodes' encrypted traffic along",
}

func vpnNodesRoleFlow(args []string) error {
	const usage = "hubfly vpn nodes role [<network>] <node> [--router on|off] [--exit on|off] [--hop on|off] [--yes]"
	fs, org := newVPNFlags("nodes role")
	values := map[string]*string{}
	for _, role := range []string{"router", "exit", "hop"} {
		values[role] = fs.String(role, "", "")
	}
	yes := fs.Bool("yes", false, "")
	call, err := vpnBegin(fs, org, args, usage, 1)
	if err != nil {
		return err
	}
	roles := map[string]any{}
	changes := []string{}
	for _, role := range []string{"router", "exit", "hop"} {
		if *values[role] == "" {
			continue
		}
		on, parseErr := vpnParseOnOff(role, *values[role])
		if parseErr != nil {
			return parseErr
		}
		roles[role] = on
		if on {
			changes = append(changes, fmt.Sprintf("becomes %s %s (may %s)", vpnArticle(role), role, vpnRoleWords[role]))
		} else {
			changes = append(changes, fmt.Sprintf("stops being %s %s (links that need it stop working)", vpnArticle(role), role))
		}
	}
	if len(roles) == 0 {
		return fmt.Errorf("invalid arguments: give --router, --exit or --hop with on or off\nusage: %s", usage)
	}
	node, err := vpnNodeOf(call, call.args[0])
	if err != nil {
		return err
	}
	if !*yes {
		_, _ = fmt.Fprintf(rtOut, "Node '%s' in network '%s': %s.\n", node.Name, call.network.Name, strings.Join(changes, "; "))
	}
	confirmed, err := vpnConfirm(*yes, "Record this change?")
	if err != nil {
		return err
	}
	if !confirmed {
		_, _ = fmt.Fprintln(rtOut, "Cancelled.")
		return nil
	}
	updated, err := vpnPatchNode(call, node, map[string]any{"roles": roles})
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(rtOut, "Recorded: node '%s' roles are now %s. The change is in the activity log; the node applies it as soon as it hears from the hub.\n",
		updated.Name, vpnRolesLabel(updated.Roles))
	return nil
}

func vpnArticle(word string) string {
	if strings.ContainsRune("aeiou", rune(word[0])) {
		return "an"
	}
	return "a"
}

func vpnNodesEnabledFlow(enabled bool, args []string) error {
	verb := "disable"
	if enabled {
		verb = "enable"
	}
	usage := "hubfly vpn nodes " + verb + " [<network>] <node>"
	fs, org := newVPNFlags("nodes " + verb)
	call, err := vpnBegin(fs, org, args, usage, 1)
	if err != nil {
		return err
	}
	node, err := vpnNodeOf(call, call.args[0])
	if err != nil {
		return err
	}
	if _, err := vpnPatchNode(call, node, map[string]any{"enabled": enabled}); err != nil {
		return err
	}
	if enabled {
		_, _ = fmt.Fprintf(rtOut, "Node '%s' enabled: its peers accept it again.\n", node.Name)
	} else {
		_, _ = fmt.Fprintf(rtOut, "Node '%s' disabled: its peers drop it at once. Restore it with: hubfly vpn nodes enable %s %s\n", node.Name, call.network.Slug, node.Name)
	}
	return nil
}

func vpnNodesRemoveFlow(args []string) error {
	const usage = "hubfly vpn nodes remove [<network>] <node> [--yes]"
	fs, org := newVPNFlags("nodes remove")
	yes := fs.Bool("yes", false, "")
	call, err := vpnBegin(fs, org, args, usage, 1)
	if err != nil {
		return err
	}
	node, err := vpnNodeOf(call, call.args[0])
	if err != nil {
		return err
	}
	confirmed, err := vpnConfirm(*yes, fmt.Sprintf("Remove node '%s' (%s) from network '%s'? It must join again with a new key.", node.Name, node.IP4, call.network.Name))
	if err != nil {
		return err
	}
	if !confirmed {
		_, _ = fmt.Fprintln(rtOut, "Cancelled.")
		return nil
	}
	if err := vpnSend(http.MethodDelete, call.token, vpnNetworkPath(call.network.ID, "nodes", node.ID), nil, nil); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(rtOut, "Node '%s' removed.\n", node.Name)
	return nil
}

// ---------------------------------------------------------------------------
// keys
// ---------------------------------------------------------------------------

func vpnKeysListFlow(args []string) error {
	const usage = "hubfly vpn keys <network> [--json]"
	fs, org := newVPNFlags("keys")
	asJSON := fs.Bool("json", false, "")
	call, err := vpnBegin(fs, org, args, usage, 0)
	if err != nil {
		return err
	}
	keys, raw, err := fetchVPNKeys(call.token, call.network.ID)
	if err != nil {
		return err
	}
	if *asJSON {
		return vpnPrintRaw(raw)
	}
	if len(keys) == 0 {
		_, _ = fmt.Fprintf(rtOut, "Network '%s' has no keys. Create one with: hubfly vpn keys create %s\n", call.network.Name, call.network.Slug)
		return nil
	}
	tw := vpnTable()
	_, _ = fmt.Fprintln(tw, "NAME\tPREFIX\tSTATE\tUSES\tFOR\tEXPIRES\tTAGS\tID")
	for _, key := range keys {
		uses := strconv.Itoa(key.UsesCount)
		if key.UsesMax != nil {
			uses += "/" + strconv.Itoa(*key.UsesMax)
		} else if key.Reusable {
			uses += " (reusable)"
		}
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n", key.Name, key.DisplayPrefix, key.State, uses,
			vpnKindLabel(key.NodeKind)+", "+key.NodeLifetime, vpnTimePtr(key.ExpiresAt), vpnTagsLabel(key.Tags), key.ID)
	}
	return tw.Flush()
}

// vpnKeyFlags are the `keys create` flags as typed.
type vpnKeyFlags struct {
	name, expires, kind, lifetime, ttl string
	reusable                           bool
	tags                               []string
}

// buildVPNKeyInput maps the flags to VpnCreateKeyInput.
func buildVPNKeyInput(flags vpnKeyFlags) (vpnCreateKeyInput, error) {
	input := vpnCreateKeyInput{Name: strings.TrimSpace(flags.name), Reusable: flags.reusable}
	if input.Name == "" {
		input.Name = "key-" + time.Now().UTC().Format("20060102-150405")
	}
	switch strings.ToLower(flags.kind) {
	case "", "device":
		input.NodeKind = "device"
	case "box", "box_agent":
		input.NodeKind = "box_agent"
	case "sdk":
		input.NodeKind = "sdk"
	default:
		return input, errors.New("invalid arguments: --kind must be device, box or sdk")
	}
	switch flags.lifetime {
	case "":
	case "permanent", "temporary", "ephemeral":
		input.NodeLifetime = flags.lifetime
	default:
		return input, errors.New("invalid arguments: --lifetime must be permanent, temporary or ephemeral")
	}
	if flags.expires != "" {
		seconds, err := parseRealtimeDuration(flags.expires)
		if err != nil || seconds <= 0 {
			return input, fmt.Errorf("invalid arguments: --expires %q is not a duration like 30m, 24h or 7d", flags.expires)
		}
		input.ExpiresInSeconds = &seconds
	}
	if flags.ttl != "" {
		seconds, err := parseRealtimeDuration(flags.ttl)
		if err != nil || seconds <= 0 {
			return input, fmt.Errorf("invalid arguments: --ttl %q is not a duration like 8h or 7d", flags.ttl)
		}
		if input.NodeLifetime == "" {
			input.NodeLifetime = "temporary"
		}
		if input.NodeLifetime != "temporary" {
			return input, errors.New("invalid arguments: --ttl applies to --lifetime temporary")
		}
		input.NodeTTLSeconds = &seconds
	} else if input.NodeLifetime == "temporary" {
		return input, errors.New("invalid arguments: --lifetime temporary needs --ttl (how long each node lives), for example --ttl 8h")
	}
	for _, tag := range flags.tags {
		if tag = vpnCleanTag(tag); tag != "" && !containsString(input.Tags, tag) {
			input.Tags = append(input.Tags, tag)
		}
	}
	return input, nil
}

func vpnKeysCreateFlow(args []string) error {
	const usage = "hubfly vpn keys create <network> [--name <name>] [--reusable] [--expires 30m] [--kind device|box|sdk] [--lifetime permanent|temporary|ephemeral] [--ttl 8h] [--tag <tag>]... [--json]"
	fs, org := newVPNFlags("keys create")
	var flags vpnKeyFlags
	fs.StringVar(&flags.name, "name", "", "")
	fs.BoolVar(&flags.reusable, "reusable", false, "")
	fs.StringVar(&flags.expires, "expires", "", "")
	fs.StringVar(&flags.kind, "kind", "", "")
	fs.StringVar(&flags.lifetime, "lifetime", "", "")
	fs.StringVar(&flags.ttl, "ttl", "", "")
	tags := &rtList{split: true}
	fs.Var(tags, "tag", "")
	asJSON := fs.Bool("json", false, "")
	call, err := vpnBegin(fs, org, args, usage, 0)
	if err != nil {
		return err
	}
	flags.tags = tags.values
	input, err := buildVPNKeyInput(flags)
	if err != nil {
		return err
	}
	created, err := createVPNKey(call.token, call.network.ID, input)
	if err != nil {
		return err
	}
	if *asJSON {
		return rtPrintJSON(created)
	}
	_, _ = fmt.Fprintf(rtOut, "Key '%s' created for network '%s'. This is the only time the key is shown:\n\n  %s\n\n", created.Key.Name, call.network.Name, created.Secret)
	if input.NodeKind == "sdk" && created.SDKSnippet != "" {
		_, _ = fmt.Fprintf(rtOut, "Use it in code with @hubfly/vpn:\n\n%s\n", created.SDKSnippet)
		return nil
	}
	_, _ = fmt.Fprintf(rtOut, "Run this on the machine that should join:\n\n  %s\n", created.InstallCommand)
	return nil
}

func vpnKeysRevokeFlow(args []string) error {
	const usage = "hubfly vpn keys revoke [<network>] <key> [--yes]"
	fs, org := newVPNFlags("keys revoke")
	yes := fs.Bool("yes", false, "")
	call, err := vpnBegin(fs, org, args, usage, 1)
	if err != nil {
		return err
	}
	keys, _, err := fetchVPNKeys(call.token, call.network.ID)
	if err != nil {
		return err
	}
	key, err := resolveVPNKey(keys, call.args[0])
	if err != nil {
		return err
	}
	if key.State == "revoked" {
		_, _ = fmt.Fprintf(rtOut, "Key '%s' is already revoked.\n", key.Name)
		return nil
	}
	confirmed, err := vpnConfirm(*yes, fmt.Sprintf("Revoke key '%s' (%s)? Nodes it already enrolled stay; no new node can use it.", key.Name, key.DisplayPrefix))
	if err != nil {
		return err
	}
	if !confirmed {
		_, _ = fmt.Fprintln(rtOut, "Cancelled.")
		return nil
	}
	if err := vpnSend(http.MethodDelete, call.token, vpnNetworkPath(call.network.ID, "keys", key.ID), nil, nil); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(rtOut, "Key '%s' revoked.\n", key.Name)
	return nil
}

// ---------------------------------------------------------------------------
// links
// ---------------------------------------------------------------------------

func vpnLinksListFlow(args []string) error {
	const usage = "hubfly vpn links <network> [--json]"
	fs, org := newVPNFlags("links")
	asJSON := fs.Bool("json", false, "")
	call, err := vpnBegin(fs, org, args, usage, 0)
	if err != nil {
		return err
	}
	links, raw, err := fetchVPNLinks(call.token, call.network.ID)
	if err != nil {
		return err
	}
	if *asJSON {
		return vpnPrintRaw(raw)
	}
	if len(links) == 0 {
		_, _ = fmt.Fprintf(rtOut, "Network '%s' has no links: no node can reach another yet. Add one with: hubfly vpn links add %s --from <node> --to <node>\n", call.network.Name, call.network.Slug)
		return nil
	}
	nodes, _, err := fetchVPNNodes(call.token, call.network.ID)
	if err != nil {
		return err
	}
	name := vpnNodeNamer(nodes, nil)
	for _, link := range links {
		_, _ = fmt.Fprintln(rtOut, vpnLinkLine(link, name))
		for _, problem := range link.Problems {
			_, _ = fmt.Fprintf(rtOut, "    Problem: %s\n", problem)
		}
	}
	return nil
}

// vpnLinkLine is one link as "[status] name: sentence (details)".
func vpnLinkLine(link vpnLink, name func(string) string) string {
	line := fmt.Sprintf("[%s] %s: %s", link.Status, link.Name, vpnLinkSentence(link, name))
	details := []string{}
	if link.Path != "" && link.Path != "auto" {
		details = append(details, link.Path+" path only")
	}
	if link.What.Kind == "node" && link.What.Localhost != nil && *link.What.Localhost {
		details = append(details, "including localhost ports")
	}
	if link.ExpiresAt != nil {
		details = append(details, "until "+vpnTime(*link.ExpiresAt))
	}
	if len(details) > 0 {
		line += " (" + strings.Join(details, ", ") + ")"
	}
	return line
}

// vpnLinkFlags are the `links add` flags as typed.
type vpnLinkFlags struct {
	from, through, ports          []string
	to, what, path, until, name   string
	localhost, enableRoles, hasTo bool
}

func parseVPNSelector(ref string, nodes []vpnNode) (vpnSelector, error) {
	ref = strings.TrimSpace(ref)
	switch {
	case ref == "all" || ref == "*":
		return vpnSelector{Kind: "all"}, nil
	case strings.HasPrefix(strings.ToLower(ref), "tag:"):
		tag := vpnCleanTag(ref)
		if tag == "" {
			return vpnSelector{}, errors.New("invalid arguments: a tag is written tag:<name>")
		}
		return vpnSelector{Kind: "tag", Tag: tag}, nil
	}
	node, err := resolveVPNNode(nodes, ref)
	if err != nil {
		return vpnSelector{}, err
	}
	return vpnSelector{Kind: "node", NodeID: node.ID}, nil
}

// parseVPNPorts maps "tcp:22,tcp:5432,udp:53,icmp" to port rules, one per
// protocol in the order first seen.
func parseVPNPorts(items []string) ([]vpnPortRule, error) {
	rules := []vpnPortRule{}
	index := map[string]int{}
	allPorts := map[string]bool{}
	for _, item := range items {
		item = strings.ToLower(strings.TrimSpace(item))
		if item == "" {
			continue
		}
		protocol, ports, hasPorts := strings.Cut(item, ":")
		if !hasPorts {
			protocol, ports, hasPorts = strings.Cut(item, "/")
		}
		switch protocol {
		case "ping":
			protocol = "icmp"
		case "all":
			protocol = "any"
		}
		if !containsString([]string{"tcp", "udp", "icmp", "any"}, protocol) {
			return nil, fmt.Errorf("invalid arguments: --port %q: use tcp:<port>, udp:<port>, tcp, udp, icmp or any", item)
		}
		if hasPorts && (protocol == "icmp" || protocol == "any") {
			return nil, fmt.Errorf("invalid arguments: --port %q: %s has no ports", item, protocol)
		}
		position, seen := index[protocol]
		if !seen {
			position = len(rules)
			index[protocol] = position
			rules = append(rules, vpnPortRule{Protocol: protocol})
		}
		if !hasPorts {
			allPorts[protocol] = true
			continue
		}
		low, high, isRange := strings.Cut(ports, "-")
		first, firstErr := strconv.Atoi(low)
		last := first
		var lastErr error
		if isRange {
			last, lastErr = strconv.Atoi(high)
		}
		if firstErr != nil || lastErr != nil || first < 1 || last > 65535 || first > last {
			return nil, fmt.Errorf("invalid arguments: --port %q: a port is 1 to 65535, a range is written 8000-8100", item)
		}
		if !containsString(rules[position].Ports, ports) {
			rules[position].Ports = append(rules[position].Ports, ports)
		}
	}
	for protocol := range allPorts {
		rules[index[protocol]].Ports = nil
	}
	return rules, nil
}

// parseVPNWhat maps --what (node, internet or a list of ranges) and --localhost.
func parseVPNWhat(value string, localhost bool) (vpnWhat, error) {
	value = strings.TrimSpace(value)
	switch strings.ToLower(value) {
	case "", "node":
		return vpnWhat{Kind: "node", Localhost: &localhost}, nil
	case "internet":
		if localhost {
			return vpnWhat{}, errors.New("invalid arguments: --localhost applies to --what node")
		}
		return vpnWhat{Kind: "internet"}, nil
	}
	if localhost {
		return vpnWhat{}, errors.New("invalid arguments: --localhost applies to --what node")
	}
	what := vpnWhat{Kind: "cidrs"}
	for _, item := range strings.Split(value, ",") {
		if item = strings.TrimSpace(item); item == "" {
			continue
		}
		_, parsed, err := net.ParseCIDR(item)
		if err != nil {
			return vpnWhat{}, fmt.Errorf("invalid arguments: --what %q: use node, internet or ranges like 10.0.0.0/24,192.168.1.0/24", item)
		}
		what.CIDRs = append(what.CIDRs, parsed.String())
	}
	if len(what.CIDRs) == 0 {
		return vpnWhat{}, errors.New("invalid arguments: --what needs node, internet or at least one range")
	}
	return what, nil
}

// buildVPNLinkInput maps the `links add` flags to VpnCreateLinkInput.
func buildVPNLinkInput(flags vpnLinkFlags, nodes []vpnNode) (vpnCreateLinkInput, error) {
	input := vpnCreateLinkInput{Name: strings.TrimSpace(flags.name), EnableRoles: flags.enableRoles}
	if len(flags.from) == 0 || strings.TrimSpace(flags.to) == "" {
		return input, errors.New("invalid arguments: --from and --to are required")
	}
	for _, ref := range flags.from {
		selector, err := parseVPNSelector(ref, nodes)
		if err != nil {
			return input, err
		}
		input.From = append(input.From, selector)
	}
	to, err := parseVPNSelector(flags.to, nodes)
	if err != nil {
		return input, err
	}
	input.To = to
	if input.What, err = parseVPNWhat(flags.what, flags.localhost); err != nil {
		return input, err
	}
	if input.What.Kind != "node" && to.Kind != "node" {
		return input, errors.New("invalid arguments: --to must be one node when --what is internet or a range")
	}
	if input.Ports, err = parseVPNPorts(flags.ports); err != nil {
		return input, err
	}
	for _, ref := range flags.through {
		hop, hopErr := resolveVPNNode(nodes, ref)
		if hopErr != nil {
			return input, hopErr
		}
		input.Through = append(input.Through, hop.ID)
	}
	switch flags.path {
	case "":
	case "auto", "direct", "relay":
		input.Path = flags.path
	default:
		return input, errors.New("invalid arguments: --path must be auto, direct or relay")
	}
	if until := strings.TrimSpace(flags.until); until != "" {
		if seconds, durationErr := parseRealtimeDuration(until); durationErr == nil {
			if seconds <= 0 {
				return input, errors.New("invalid arguments: --until must be in the future")
			}
			input.ExpiresInSeconds = &seconds
		} else if at, timeErr := time.Parse(time.RFC3339, until); timeErr == nil {
			stamp := at.UTC().Format(time.RFC3339)
			input.ExpiresAt = &stamp
		} else {
			return input, fmt.Errorf("invalid arguments: --until %q: use a duration like 2h or 7d, or a time like 2026-12-31T18:00:00Z", until)
		}
	}
	return input, nil
}

func vpnLinksAddFlow(args []string) error {
	const usage = "hubfly vpn links add <network> --from <a,tag:ci> --to <b> [--what node|internet|<cidr,...>] [--localhost] [--port tcp:22,udp:53,icmp] [--through <h1,h2>] [--path auto|direct|relay] [--until 2h] [--name <name>] [--enable-roles] [--dry-run] [--json]"
	fs, org := newVPNFlags("links add")
	var flags vpnLinkFlags
	from, through, ports := &rtList{split: true}, &rtList{split: true}, &rtList{split: true}
	fs.Var(from, "from", "")
	fs.Var(through, "through", "")
	fs.Var(ports, "port", "")
	fs.Var(ports, "ports", "")
	fs.StringVar(&flags.to, "to", "", "")
	fs.StringVar(&flags.what, "what", "", "")
	fs.BoolVar(&flags.localhost, "localhost", false, "")
	fs.StringVar(&flags.path, "path", "", "")
	fs.StringVar(&flags.until, "until", "", "")
	fs.StringVar(&flags.name, "name", "", "")
	fs.BoolVar(&flags.enableRoles, "enable-roles", false, "")
	dryRun := fs.Bool("dry-run", false, "")
	asJSON := fs.Bool("json", false, "")
	call, err := vpnBegin(fs, org, args, usage, 0)
	if err != nil {
		return err
	}
	flags.from, flags.through, flags.ports = from.values, through.values, ports.values
	nodes, _, err := fetchVPNNodes(call.token, call.network.ID)
	if err != nil {
		return err
	}
	input, err := buildVPNLinkInput(flags, nodes)
	if err != nil {
		return err
	}
	// Ask what the save would do before saving anything.
	var validation vpnLinkValidation
	rawValidation, err := vpnSendDecode(http.MethodPost, call.token, vpnNetworkPath(call.network.ID, "links", "validate"), input, &validation)
	if err != nil {
		return err
	}
	name := vpnNodeNamer(nodes, nil)
	problems := 0
	notes := rtOut
	if *asJSON {
		notes = rtErr // keep stdout clean for --json
	}
	for _, issue := range validation.Issues {
		// With --enable-roles the save switches missing roles on itself.
		if flags.enableRoles && strings.HasSuffix(issue.Code, "_role") && strings.HasPrefix(issue.Code, "needs_") {
			continue
		}
		if issue.Severity != "warning" {
			problems++
		}
		_, _ = fmt.Fprintln(notes, vpnIssueLine(issue))
	}
	if problems > 0 {
		if *asJSON {
			_ = vpnPrintRaw(rawValidation)
		}
		return fmt.Errorf("the link was not saved: fix the %s above and try again", rtPlural(int64(problems), "problem", "problems"))
	}
	if flags.enableRoles {
		for _, change := range validation.Affects.RolesToEnable {
			_, _ = fmt.Fprintf(notes, "  Node '%s' becomes %s %s.\n", name(change.NodeID), vpnArticle(change.Role), change.Role)
		}
	}
	if *dryRun {
		if *asJSON {
			return vpnPrintRaw(rawValidation)
		}
		_, _ = fmt.Fprintf(rtOut, "Nothing saved (--dry-run). This link would mean: %s\n", validation.Sentence)
		return nil
	}
	var link vpnLink
	raw, err := vpnSendDecode(http.MethodPost, call.token, vpnNetworkPath(call.network.ID, "links"), input, &link)
	if err != nil {
		return err
	}
	if *asJSON {
		return vpnPrintRaw(raw)
	}
	_, _ = fmt.Fprintf(rtOut, "Link saved. %s\n", vpnLinkLine(link, name))
	return nil
}

// vpnLinkOf parses "[<network>] <link>" and resolves the link.
func vpnLinkOf(fs *flag.FlagSet, org *string, args []string, usage string) (vpnCall, vpnLink, error) {
	call, err := vpnBegin(fs, org, args, usage, 1)
	if err != nil {
		return vpnCall{}, vpnLink{}, err
	}
	links, _, err := fetchVPNLinks(call.token, call.network.ID)
	if err != nil {
		return vpnCall{}, vpnLink{}, err
	}
	link, err := resolveVPNLink(links, call.args[0])
	return call, link, err
}

func vpnLinksRemoveFlow(args []string) error {
	const usage = "hubfly vpn links rm [<network>] <link> [--yes]"
	fs, org := newVPNFlags("links rm")
	yes := fs.Bool("yes", false, "")
	call, link, err := vpnLinkOf(fs, org, args, usage)
	if err != nil {
		return err
	}
	confirmed, err := vpnConfirm(*yes, fmt.Sprintf("Remove link '%s' from network '%s'? The traffic it allows stops at once.", link.Name, call.network.Name))
	if err != nil {
		return err
	}
	if !confirmed {
		_, _ = fmt.Fprintln(rtOut, "Cancelled.")
		return nil
	}
	if err := vpnSend(http.MethodDelete, call.token, vpnNetworkPath(call.network.ID, "links", link.ID), nil, nil); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(rtOut, "Link '%s' removed.\n", link.Name)
	return nil
}

func vpnLinksEnabledFlow(enabled bool, args []string) error {
	verb := "disable"
	if enabled {
		verb = "enable"
	}
	usage := "hubfly vpn links " + verb + " [<network>] <link>"
	fs, org := newVPNFlags("links " + verb)
	call, link, err := vpnLinkOf(fs, org, args, usage)
	if err != nil {
		return err
	}
	if err := vpnSend(http.MethodPatch, call.token, vpnNetworkPath(call.network.ID, "links", link.ID), map[string]any{"enabled": enabled}, nil); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(rtOut, "Link '%s' %sd.\n", link.Name, verb)
	return nil
}

// ---------------------------------------------------------------------------
// check
// ---------------------------------------------------------------------------

func vpnCheckFlow(args []string) error {
	const usage = "hubfly vpn check <network> <from> <to> [--tcp|--udp|--icmp] [--port <n>] [--json]"
	fs, org := newVPNFlags("check")
	tcp := fs.Bool("tcp", false, "")
	udp := fs.Bool("udp", false, "")
	icmp := fs.Bool("icmp", false, "")
	port := fs.Int("port", 0, "")
	asJSON := fs.Bool("json", false, "")
	call, err := vpnBegin(fs, org, args, usage, 2)
	if err != nil {
		return err
	}
	chosen := 0
	for _, given := range []bool{*tcp, *udp, *icmp} {
		if given {
			chosen++
		}
	}
	if chosen > 1 {
		return errors.New("invalid arguments: give one of --tcp, --udp or --icmp")
	}
	if *port < 0 || *port > 65535 {
		return errors.New("invalid arguments: --port is 1 to 65535")
	}
	input := vpnCheckInput{Protocol: "tcp", Port: *port}
	switch {
	case *udp:
		input.Protocol = "udp"
	case *icmp || (!*tcp && *port == 0):
		input.Protocol = "icmp"
	}
	if input.Protocol == "icmp" && *port != 0 {
		return errors.New("invalid arguments: --port does not apply to --icmp")
	}
	nodes, _, err := fetchVPNNodes(call.token, call.network.ID)
	if err != nil {
		return err
	}
	from, err := resolveVPNNode(nodes, call.args[0])
	if err != nil {
		return err
	}
	input.FromNodeID = from.ID
	target := call.args[1]
	if to, toErr := resolveVPNNode(nodes, target); toErr == nil {
		input.ToNodeID, target = to.ID, to.Name
	} else if net.ParseIP(target) != nil {
		input.ToAddress = target
	} else {
		return toErr
	}
	var result vpnCheckResult
	raw, err := vpnSendDecode(http.MethodPost, call.token, vpnNetworkPath(call.network.ID, "check"), input, &result)
	if err != nil {
		return err
	}
	if *asJSON {
		return vpnPrintRaw(raw)
	}
	answer := "Blocked"
	if result.Allowed {
		answer = "Allowed"
	}
	what := input.Protocol
	if input.Port != 0 {
		what += " " + strconv.Itoa(input.Port)
	}
	_, _ = fmt.Fprintf(rtOut, "%s: %s to %s on %s. %s\n", answer, from.Name, target, what, result.Summary)
	if len(result.Steps) > 0 {
		_, _ = fmt.Fprintln(rtOut, "\nWhy:")
		for _, step := range result.Steps {
			mark := "no "
			if step.OK {
				mark = "yes"
			}
			_, _ = fmt.Fprintf(rtOut, "  %s  %s\n", mark, step.Text)
		}
	}
	name := vpnNodeNamer(nodes, nil)
	if len(result.Route) > 0 {
		route := make([]string, 0, len(result.Route))
		for _, id := range result.Route {
			if label := name(id); label != "a removed node" {
				route = append(route, label)
			} else {
				route = append(route, id)
			}
		}
		planned := ""
		if result.PlannedPath != nil {
			planned = " (" + *result.PlannedPath + " path)"
		}
		_, _ = fmt.Fprintf(rtOut, "\nRoute: %s%s\n", strings.Join(route, " -> "), planned)
	}
	switch {
	case result.Live != nil:
		live := vpnPathLabel(result.Live.Path)
		if result.Live.RTTMs != nil {
			live += fmt.Sprintf(", %.1f ms", *result.Live.RTTMs)
		}
		if result.Live.LossPct != nil {
			live += fmt.Sprintf(", %.1f%% loss", *result.Live.LossPct)
		}
		_, _ = fmt.Fprintf(rtOut, "Right now: %s\n", live)
	case result.HubAnswered:
		_, _ = fmt.Fprintln(rtOut, "Right now: no live path (one of the two ends is offline).")
	}
	if !result.HubAnswered {
		_, _ = fmt.Fprintln(rtOut, "The VPN hub did not answer: this is what the saved links say, not what the nodes run right now.")
	}
	return nil
}

// ---------------------------------------------------------------------------
// top, metrics
// ---------------------------------------------------------------------------

func vpnTopFlow(args []string) error {
	const usage = "hubfly vpn top <network> [--by node|link|pair] [--range 1h] [--json]"
	fs, org := newVPNFlags("top")
	by := fs.String("by", "node", "")
	timeRange := fs.String("range", "1h", "")
	asJSON := fs.Bool("json", false, "")
	call, err := vpnBegin(fs, org, args, usage, 0)
	if err != nil {
		return err
	}
	if !containsString([]string{"node", "link", "pair"}, *by) {
		return errors.New("invalid arguments: --by must be node, link or pair")
	}
	if err := vpnCheckRange(*timeRange); err != nil {
		return err
	}
	var top vpnTopResponse
	raw, err := vpnGet(call.token, vpnNetworkPath(call.network.ID, "top")+"?range="+*timeRange+"&by="+*by, &top)
	if err != nil {
		return err
	}
	if *asJSON {
		return vpnPrintRaw(raw)
	}
	if !top.HubReachable {
		_, _ = fmt.Fprintln(rtErr, "The VPN hub did not answer: no traffic figures right now.")
	}
	if len(top.Rows) == 0 {
		_, _ = fmt.Fprintf(rtOut, "No traffic in network '%s' in the last %s.\n", call.network.Name, *timeRange)
		return nil
	}
	nodes, _, err := fetchVPNNodes(call.token, call.network.ID)
	if err != nil {
		return err
	}
	name := vpnNodeNamer(nodes, nil)
	linkNames := map[string]string{}
	if *by == "link" {
		links, _, linkErr := fetchVPNLinks(call.token, call.network.ID)
		if linkErr != nil {
			return linkErr
		}
		for _, link := range links {
			linkNames[link.ID] = link.Name
		}
	}
	tw := vpnTable()
	_, _ = fmt.Fprintf(tw, "%s\tTRAFFIC\tREFUSED PACKETS\tSTREAMS OPENED\n", strings.ToUpper(*by))
	for _, row := range top.Rows {
		label := "-"
		switch {
		case *by == "link" && row.LinkID != nil:
			if label = linkNames[*row.LinkID]; label == "" {
				label = "a removed link"
			}
		case *by == "pair" && row.NodeID != nil && row.PeerID != nil:
			label = name(*row.NodeID) + " <-> " + name(*row.PeerID)
		case row.NodeID != nil:
			label = name(*row.NodeID)
		}
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%d\t%d\n", label, formatBytes(row.Bytes), row.DeniedPackets, row.StreamOpens)
	}
	return tw.Flush()
}

var vpnDefaultMetrics = map[string][]string{
	"network": {"rx_bps", "tx_bps", "nodes_online", "relay_bps", "denied_pps"},
	"node":    {"rx_bps", "tx_bps", "online", "denied_pps"},
	"pair":    {"rtt_ms", "loss_pct", "rx_bps", "tx_bps", "path"},
	"link":    {"bps", "pps", "denied_pps"},
}

func vpnMetricsFlow(args []string) error {
	const usage = "hubfly vpn metrics <network> [--node <node>] [--peer <node>] [--link <link>] [--range 1h] [--metric <a,b>] [--json]"
	fs, org := newVPNFlags("metrics")
	nodeRef := fs.String("node", "", "")
	peerRef := fs.String("peer", "", "")
	linkRef := fs.String("link", "", "")
	timeRange := fs.String("range", "1h", "")
	metrics := &rtList{split: true}
	fs.Var(metrics, "metric", "")
	fs.Var(metrics, "metrics", "")
	asJSON := fs.Bool("json", false, "")
	call, err := vpnBegin(fs, org, args, usage, 0)
	if err != nil {
		return err
	}
	if err := vpnCheckRange(*timeRange); err != nil {
		return err
	}
	if *linkRef != "" && (*nodeRef != "" || *peerRef != "") {
		return errors.New("invalid arguments: give --link, or --node with an optional --peer")
	}
	if *peerRef != "" && *nodeRef == "" {
		return errors.New("invalid arguments: --peer needs --node")
	}
	scope, nodeID, peerID, linkID, subject := "network", "", "", "", "network '"+call.network.Name+"'"
	if *nodeRef != "" {
		nodes, _, nodesErr := fetchVPNNodes(call.token, call.network.ID)
		if nodesErr != nil {
			return nodesErr
		}
		node, nodeErr := resolveVPNNode(nodes, *nodeRef)
		if nodeErr != nil {
			return nodeErr
		}
		scope, nodeID, subject = "node", node.ID, "node '"+node.Name+"'"
		if *peerRef != "" {
			peer, peerErr := resolveVPNNode(nodes, *peerRef)
			if peerErr != nil {
				return peerErr
			}
			scope, peerID, subject = "pair", peer.ID, "'"+node.Name+"' to '"+peer.Name+"'"
		}
	}
	if *linkRef != "" {
		links, _, linksErr := fetchVPNLinks(call.token, call.network.ID)
		if linksErr != nil {
			return linksErr
		}
		link, linkErr := resolveVPNLink(links, *linkRef)
		if linkErr != nil {
			return linkErr
		}
		scope, linkID, subject = "link", link.ID, "link '"+link.Name+"'"
	}
	names := metrics.values
	if len(names) == 0 {
		names = vpnDefaultMetrics[scope]
	}
	var response vpnMetricsResponse
	raw, err := vpnGet(call.token, vpnMetricsURL(call.network.ID, scope, nodeID, peerID, linkID, *timeRange, names), &response)
	if err != nil {
		return err
	}
	if *asJSON {
		return vpnPrintRaw(raw)
	}
	if !response.HubReachable {
		_, _ = fmt.Fprintln(rtErr, "The VPN hub did not answer: no metrics right now.")
	}
	_, _ = fmt.Fprintf(rtOut, "Metrics for %s, last %s\n", subject, *timeRange)
	spark := vpnOutIsTerminal()
	tw := vpnTable()
	header := "METRIC\tNOW\tAVERAGE\tPEAK"
	if spark {
		header += "\tTREND"
	}
	_, _ = fmt.Fprintln(tw, header)
	for _, series := range response.Series {
		last, mean, highest, values := vpnSeriesStats(series)
		row := series.Metric + "\t-\t-\t-"
		if len(values) > 0 {
			row = fmt.Sprintf("%s\t%s\t%s\t%s", series.Metric, vpnMetricValue(series.Metric, last), vpnMetricValue(series.Metric, mean), vpnMetricValue(series.Metric, highest))
		}
		if spark {
			row += "\t" + vpnSparkline(values, 32)
		}
		_, _ = fmt.Fprintln(tw, row)
	}
	return tw.Flush()
}

// ---------------------------------------------------------------------------
// events, activity
// ---------------------------------------------------------------------------

var (
	// vpnFollowContext returns the context that ends `events --follow`
	// (Ctrl-C). Tests replace it.
	vpnFollowContext = func() (context.Context, context.CancelFunc) {
		return signal.NotifyContext(RootContext(), os.Interrupt)
	}
	vpnFollowInterval = 3 * time.Second
)

func vpnEventsFlow(args []string) error {
	const usage = "hubfly vpn events <network> [--follow] [--node <node>] [--limit <n>] [--json]"
	fs, org := newVPNFlags("events")
	follow := fs.Bool("follow", false, "")
	fs.BoolVar(follow, "f", false, "")
	nodeRef := fs.String("node", "", "")
	limit := fs.Int("limit", 50, "")
	asJSON := fs.Bool("json", false, "")
	call, err := vpnBegin(fs, org, args, usage, 0)
	if err != nil {
		return err
	}
	if *limit < 1 || *limit > 500 {
		return errors.New("invalid arguments: --limit is 1 to 500")
	}
	nodeID := ""
	if *nodeRef != "" {
		node, nodeErr := vpnNodeOf(call, *nodeRef)
		if nodeErr != nil {
			return nodeErr
		}
		nodeID = node.ID
	}
	list, raw, err := fetchVPNEvents(call.token, call.network.ID, nodeID, *limit)
	if err != nil {
		return err
	}
	if !*follow {
		if *asJSON {
			return vpnPrintRaw(raw)
		}
		if !list.HubReachable {
			_, _ = fmt.Fprintln(rtErr, "The VPN hub did not answer: no events right now.")
		}
		if len(list.Events) == 0 {
			_, _ = fmt.Fprintf(rtOut, "No events in network '%s' yet.\n", call.network.Name)
			return nil
		}
	}
	seen := map[string]bool{}
	show := func(events []vpnEvent) {
		sort.SliceStable(events, func(a, b int) bool { return events[a].At < events[b].At })
		for _, event := range events {
			if seen[event.ID] {
				continue
			}
			seen[event.ID] = true
			if *asJSON {
				encoded, _ := json.Marshal(event)
				_, _ = fmt.Fprintln(rtOut, string(encoded))
				continue
			}
			_, _ = fmt.Fprintf(rtOut, "%s  %-8s  %s\n", vpnTime(event.At), event.Severity, event.Message)
		}
	}
	show(list.Events)
	if !*follow {
		return nil
	}
	ctx, stop := vpnFollowContext()
	defer stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(vpnFollowInterval):
		}
		next, _, fetchErr := fetchVPNEvents(call.token, call.network.ID, nodeID, *limit)
		if fetchErr != nil {
			if ctx.Err() != nil {
				return nil
			}
			_, _ = fmt.Fprintf(rtErr, "Could not read events (%v); trying again.\n", fetchErr)
			continue
		}
		show(next.Events)
	}
}

func vpnActivityFlow(args []string) error {
	const usage = "hubfly vpn activity <network> [--limit <n>] [--json]"
	fs, org := newVPNFlags("activity")
	limit := fs.Int("limit", 50, "")
	asJSON := fs.Bool("json", false, "")
	call, err := vpnBegin(fs, org, args, usage, 0)
	if err != nil {
		return err
	}
	if *limit < 1 || *limit > 500 {
		return errors.New("invalid arguments: --limit is 1 to 500")
	}
	var list vpnAuditList
	raw, err := vpnGet(call.token, vpnNetworkPath(call.network.ID, "activity")+"?limit="+strconv.Itoa(*limit), &list)
	if err != nil {
		return err
	}
	if *asJSON {
		return vpnPrintRaw(raw)
	}
	if len(list.Events) == 0 {
		_, _ = fmt.Fprintf(rtOut, "No activity in network '%s' yet.\n", call.network.Name)
		return nil
	}
	tw := vpnTable()
	_, _ = fmt.Fprintln(tw, "WHEN\tWHO\tWHAT")
	for _, event := range list.Events {
		who := event.Actor.Kind
		if event.Actor.Name != nil && *event.Actor.Name != "" {
			who = *event.Actor.Name
		}
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\n", vpnTime(event.At), who, event.Summary)
	}
	return tw.Flush()
}
