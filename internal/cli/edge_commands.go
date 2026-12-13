package cli

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/url"
	"os"
	"os/signal"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"aqs-cli/internal/edge"
	"aqs-cli/internal/version"
)

// AQS Edge: public URLs for local or remote services through Hubedge.
// `aqs edge http|tcp` expose a local port with a quick proxy and run the
// agent in this process; `aqs edge run` serves whatever the dashboard
// assigned to a connector; the rest manage proxies and connectors.

const edgeUsage = `usage: aqs edge http <port|host:port> [--https-origin] [--allow <host:port|cidr|host>]... [--expires 1h|8h|24h|7d|never]
       aqs edge tcp <port|host:port> [--allow ...]... [--expires ...]
       aqs edge run --token <hfec_…> [--allow ...]... [--connect-url <wss://…>]
       aqs edge list
       aqs edge get <proxy>
       aqs edge create [--protocol http|tcp] (--origin <http://1.2.3.4:8080> | --connector <id|name> --target <host:port> [--https-origin]) [--expires ...]
       aqs edge delete <proxy> [--yes]
       aqs edge pause|resume <proxy>
       aqs edge logs <proxy> [--follow] [--limit <n>]
       aqs edge inspect <proxy> [--on|--off] [--bodies] [--follow] [--replay <requestId>]
       aqs edge connectors list | create <name> | rotate <connector> | delete <connector> [--yes]
Common flags: --project/-p <gpj_id|name>, --region <region>, --json
<proxy> is a proxy id or label; <connector> a connector id or name.
Public addresses are picked automatically.`

const edgeDefaultConnectURL = "wss://connect.rw1.aqscloud.online/v1/connect"

// Seams for tests.
var (
	edgeAgentRun     = edge.Run
	edgeRunContext   = func() (context.Context, context.CancelFunc) { return signal.NotifyContext(RootContext(), os.Interrupt) }
	edgePollInterval = 2 * time.Second
	edgeNow          = time.Now
)

type edgeFlags struct {
	fs      *flag.FlagSet
	project *string
	region  *string
	asJSON  *bool
}

func newEdgeFlags(name string) edgeFlags {
	fs := newProjectFlags("edge " + name)
	project := fs.String("project", "", "")
	fs.StringVar(project, "p", "", "")
	return edgeFlags{fs: fs, project: project, region: fs.String("region", "", ""), asJSON: fs.Bool("json", false, "")}
}

func edgeParse(f edgeFlags, args []string) ([]string, error) {
	return parseRealtimeArgs(f.fs, args, strings.TrimPrefix(edgeUsage, "usage: "))
}

func runEdgeGroup(args []string) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		_, _ = fmt.Fprintln(rtOut, edgeUsage)
		return nil
	}
	action, rest := args[0], args[1:]
	switch action {
	case "http":
		return edgeQuickFlow("http", rest)
	case "tcp":
		return edgeQuickFlow("tcp", rest)
	case "run":
		return edgeRunFlow(rest)
	case "list", "ls":
		return edgeListFlow(rest)
	case "get", "info", "show":
		return edgeGetFlow(rest)
	case "create":
		return edgeCreateFlow(rest)
	case "delete", "rm", "remove":
		return edgeDeleteFlow(rest)
	case "pause", "resume":
		return edgePauseFlow(action == "pause", rest)
	case "logs":
		return edgeLogsFlow(rest)
	case "inspect":
		return edgeInspectFlow(rest)
	case "connectors", "connector":
		return edgeConnectorsFlow(rest)
	default:
		return unknownCommandError("edge", action, []string{"http", "tcp", "run", "list", "get", "create", "delete", "pause", "resume", "logs", "inspect", "connectors"})
	}
}

// edgeContext is the authenticated project (and region) a command works in.
type edgeContext struct {
	token    string
	project  globalProjectSummary
	regionID string
}

func edgeOpen(f edgeFlags, needRegion bool) (edgeContext, error) {
	token, err := ensureAuth(true)
	if err != nil {
		return edgeContext{}, err
	}
	project, err := resolveEdgeProject(token, *f.project)
	if err != nil {
		return edgeContext{}, err
	}
	ctx := edgeContext{token: token, project: project}
	if needRegion {
		if ctx.regionID, err = resolveEdgeRegion(token, project, *f.region); err != nil {
			return edgeContext{}, err
		}
	}
	return ctx, nil
}

// ---------------------------------------------------------------------------
// Quick proxies: aqs edge http|tcp
// ---------------------------------------------------------------------------

type edgeQuickOptions struct {
	Protocol    string
	Target      string
	HTTPSOrigin bool
	Allow       []string
	Expires     string
}

// normalizeEdgeTarget accepts "3000", ":3000" or "host:port" and returns
// host:port (127.0.0.1 when only a port is given).
func normalizeEdgeTarget(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", errors.New("invalid target: give a port or host:port")
	}
	if strings.Contains(value, "://") {
		return "", fmt.Errorf("invalid target %q: give host:port without a scheme (use --https-origin for an HTTPS origin)", value)
	}
	host, port := "127.0.0.1", value
	if strings.Contains(value, ":") {
		h, p, err := net.SplitHostPort(value)
		if err != nil {
			return "", fmt.Errorf("invalid target %q: %v", value, err)
		}
		if h != "" {
			host = h
		}
		port = p
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return "", fmt.Errorf("invalid port %q: expected 1-65535", port)
	}
	return net.JoinHostPort(host, strconv.Itoa(n)), nil
}

// edgeExpiresAt maps a lifetime preset to an RFC3339 time; nil means never
// (or the server's default).
func edgeExpiresAt(preset string, now time.Time) (*string, error) {
	var d time.Duration
	switch strings.ToLower(strings.TrimSpace(preset)) {
	case "", "never":
		return nil, nil
	case "1h":
		d = time.Hour
	case "8h":
		d = 8 * time.Hour
	case "24h", "1d":
		d = 24 * time.Hour
	case "7d":
		d = 7 * 24 * time.Hour
	default:
		return nil, fmt.Errorf("invalid --expires %q: expected 1h, 8h, 24h, 7d or never", preset)
	}
	at := now.UTC().Add(d).Format(time.RFC3339)
	return &at, nil
}

// errEdgeLabelFlag answers the removed --label flag of http|tcp|create.
var errEdgeLabelFlag = errors.New("invalid arguments: --label was removed: addresses are picked automatically")

// edgeRejectLabelFlag fails when args still carry --label (any spelling).
func edgeRejectLabelFlag(args []string) error {
	for _, arg := range args {
		if arg == "--" {
			return nil
		}
		name := strings.TrimLeft(arg, "-")
		if strings.HasPrefix(arg, "-") && (name == "label" || strings.HasPrefix(name, "label=")) {
			return errEdgeLabelFlag
		}
	}
	return nil
}

func parseEdgeQuickOptions(protocol string, args []string) (edgeQuickOptions, edgeFlags, error) {
	f := newEdgeFlags(protocol)
	if err := edgeRejectLabelFlag(args); err != nil {
		return edgeQuickOptions{}, f, err
	}
	httpsOrigin := f.fs.Bool("https-origin", false, "")
	expires := f.fs.String("expires", "", "")
	allow := &rtList{split: true}
	f.fs.Var(allow, "allow", "")
	for _, arg := range args {
		if arg == "--no-warning" || strings.HasPrefix(arg, "--no-warning=") || arg == "--skip-warning" {
			return edgeQuickOptions{}, f, errors.New("invalid arguments: the warning page on managed edge hosts cannot be turned off (API clients never see it)")
		}
	}
	pos, err := edgeParse(f, args)
	if err != nil {
		return edgeQuickOptions{}, f, err
	}
	if len(pos) != 1 {
		return edgeQuickOptions{}, f, fmt.Errorf("usage: aqs edge %s <port|host:port>", protocol)
	}
	target, err := normalizeEdgeTarget(pos[0])
	if err != nil {
		return edgeQuickOptions{}, f, err
	}
	if protocol == "tcp" && *httpsOrigin {
		return edgeQuickOptions{}, f, errors.New("invalid arguments: --https-origin is for aqs edge http")
	}
	if _, err := edgeExpiresAt(*expires, time.Now()); err != nil {
		return edgeQuickOptions{}, f, err
	}
	return edgeQuickOptions{
		Protocol: protocol, Target: target,
		HTTPSOrigin: *httpsOrigin, Allow: allow.values, Expires: *expires,
	}, f, nil
}

func edgeOriginScheme(protocol string, httpsOrigin bool) string {
	switch {
	case protocol == "tcp":
		return "tcp"
	case httpsOrigin:
		return "https"
	}
	return "http"
}

// buildEdgeQuickInput is the body of POST edge/proxies/create for
// aqs edge http|tcp: a quick proxy with its own quick connector.
func buildEdgeQuickInput(opts edgeQuickOptions, regionID string, now time.Time) (edgeCreateProxyInput, error) {
	expiresAt, err := edgeExpiresAt(opts.Expires, now)
	if err != nil {
		return edgeCreateProxyInput{}, err
	}
	return edgeCreateProxyInput{
		RegionID: regionID, Protocol: opts.Protocol,
		Quick: true, QuickConnector: true, ExpiresAt: expiresAt,
		Origins: []edgeOriginInput{{
			Kind: "connector", Tier: "primary", Weight: 100,
			// connectorId "" = the quick connector the API creates with the proxy.
			Config: map[string]any{"type": "connector", "connectorId": "", "target": opts.Target, "scheme": edgeOriginScheme(opts.Protocol, opts.HTTPSOrigin), "tlsVerify": false},
		}},
	}, nil
}

// edgeAgentAllow adds a non-loopback target to the agent's allowlist (the
// agent only dials loopback by default).
func edgeAgentAllow(target string, allow []string) []string {
	out := append([]string{}, allow...)
	host, _, err := net.SplitHostPort(target)
	if err != nil {
		return out
	}
	if host == "localhost" {
		return out
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return out
	}
	for _, existing := range out {
		if existing == target {
			return out
		}
	}
	return append(out, target)
}

// edgeProxyURLs are the public addresses of a proxy for display.
func edgeProxyURLs(proxy edgeProxy) []string {
	if proxy.Protocol == "tcp" {
		if proxy.PublicTCPAddr != nil && *proxy.PublicTCPAddr != "" {
			return []string{*proxy.PublicTCPAddr}
		}
		if proxy.PublicTCPPort == nil {
			return nil
		}
		host := "tcp.rw1.aqscloud.online"
		for _, h := range proxy.Hosts {
			if i := strings.Index(h.Hostname, ".edge."); i >= 0 {
				host = "tcp." + h.Hostname[i+len(".edge."):]
				break
			}
		}
		return []string{fmt.Sprintf("%s:%d", host, *proxy.PublicTCPPort)}
	}
	urls := []string{}
	if proxy.PublicURL != nil && *proxy.PublicURL != "" {
		urls = append(urls, *proxy.PublicURL)
	}
	for _, h := range proxy.Hosts {
		u := "https://" + h.Hostname
		if h.Hostname == "" || (len(urls) > 0 && urls[0] == u) {
			continue
		}
		if h.Status != "" && h.Status != "active" {
			u += " (" + strings.ReplaceAll(h.Status, "_", " ") + ")"
		}
		urls = append(urls, u)
	}
	return urls
}

func edgeQuickFlow(protocol string, args []string) error {
	opts, f, err := parseEdgeQuickOptions(protocol, args)
	if err != nil {
		return err
	}
	ec, err := edgeOpen(f, true)
	if err != nil {
		return err
	}
	input, err := buildEdgeQuickInput(opts, ec.regionID, edgeNow())
	if err != nil {
		return err
	}
	result, _, err := createEdgeProxy(ec.token, ec.project.ID, input)
	if err != nil {
		return err
	}
	proxy := result.Proxy
	if result.Connector == nil || result.Connector.Token == "" {
		_ = deleteEdgeProxy(ec.token, ec.project.ID, proxy.ID)
		return errors.New("unexpected edge answer: no connector token for the quick proxy")
	}
	connectURL := firstNonEmpty(result.Connector.Connector.ConnectURL, os.Getenv("AQS_EDGE_CONNECT_URL"), edgeDefaultConnectURL)
	urls := edgeProxyURLs(proxy)
	human := projectHumanOut(*f.asJSON)
	if *f.asJSON {
		// Never the connector token: it only lives in this process.
		_ = edgePrintJSONLine(map[string]any{"type": "proxy", "proxy": proxy, "urls": urls, "target": opts.Target})
	} else {
		_, _ = fmt.Fprintln(rtOut)
		for _, u := range urls {
			_, _ = fmt.Fprintf(rtOut, "  %s  →  %s\n", u, opts.Target)
		}
		if len(urls) == 0 {
			_, _ = fmt.Fprintf(rtOut, "  %s (%s)  →  %s\n", proxy.ID, proxy.Status, opts.Target)
		}
		_, _ = fmt.Fprintln(rtOut)
	}
	_, _ = fmt.Fprintf(human, "Forwarding to %s. Press Ctrl-C to stop; the proxy is deleted then.\n", opts.Target)

	ctx, cancel := edgeRunContext()
	defer cancel()
	runErr := edgeAgentRun(ctx, edgeAgentOptions(result.Connector.Token, connectURL, edgeAgentAllow(opts.Target, opts.Allow), *f.asJSON, false))
	interrupted := ctx.Err() != nil
	if delErr := deleteEdgeProxyAfterInterrupt(ec.token, ec.project.ID, proxy.ID); delErr != nil {
		_, _ = fmt.Fprintf(rtErr, "Could not delete quick proxy %s: %v\nDelete it with: aqs edge delete %s --yes\n", proxy.ID, delErr, proxy.ID)
	} else {
		_, _ = fmt.Fprintf(human, "Deleted quick proxy %s.\n", proxy.ID)
	}
	if interrupted || runErr == nil || errors.Is(runErr, context.Canceled) {
		return nil
	}
	return edgeAgentError(runErr)
}

// ---------------------------------------------------------------------------
// Agent: aqs edge run (and the agent half of http|tcp)
// ---------------------------------------------------------------------------

type edgeRunOptions struct {
	Token      string
	ConnectURL string
	Allow      []string
	JSON       bool
}

func parseEdgeRunOptions(args []string) (edgeRunOptions, error) {
	fs := newProjectFlags("edge run")
	token := fs.String("token", "", "")
	connectURL := fs.String("connect-url", "", "")
	asJSON := fs.Bool("json", false, "")
	allow := &rtList{split: true}
	fs.Var(allow, "allow", "")
	pos, err := parseRealtimeArgs(fs, args, "aqs edge run --token <hfec_…> [--allow <host:port|cidr|host>]... [--connect-url <wss://…>]")
	if err != nil {
		return edgeRunOptions{}, err
	}
	if len(pos) != 0 {
		return edgeRunOptions{}, errors.New("usage: aqs edge run --token <hfec_…> [--allow <host:port|cidr|host>]... [--connect-url <wss://…>]")
	}
	opts := edgeRunOptions{
		Token:      strings.TrimSpace(firstNonEmpty(*token, os.Getenv("AQS_EDGE_TOKEN"))),
		ConnectURL: strings.TrimSpace(firstNonEmpty(*connectURL, os.Getenv("AQS_EDGE_CONNECT_URL"), edgeDefaultConnectURL)),
		Allow:      allow.values,
		JSON:       *asJSON,
	}
	if opts.Token == "" {
		return edgeRunOptions{}, errors.New("invalid arguments: pass --token <hfec_…> or set AQS_EDGE_TOKEN (create one with: aqs edge connectors create <name>)")
	}
	if !strings.HasPrefix(opts.Token, "hfec_") {
		return edgeRunOptions{}, errors.New("invalid token: connector tokens start with hfec_")
	}
	if u, err := url.Parse(opts.ConnectURL); err != nil || (u.Scheme != "wss" && u.Scheme != "ws") || u.Host == "" {
		return edgeRunOptions{}, fmt.Errorf("invalid --connect-url %q: expected wss://host/v1/connect", opts.ConnectURL)
	}
	return opts, nil
}

func edgeRunFlow(args []string) error {
	opts, err := parseEdgeRunOptions(args)
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(projectHumanOut(opts.JSON), "Connecting to %s. Press Ctrl-C to stop.\n", opts.ConnectURL)
	ctx, cancel := edgeRunContext()
	defer cancel()
	runErr := edgeAgentRun(ctx, edgeAgentOptions(opts.Token, opts.ConnectURL, opts.Allow, opts.JSON, true))
	if ctx.Err() != nil || runErr == nil || errors.Is(runErr, context.Canceled) {
		return nil
	}
	return edgeAgentError(runErr)
}

func edgeAgentError(err error) error {
	switch {
	case errors.Is(err, edge.ErrUnauthorized):
		return fmt.Errorf("%w\nThe connector token was refused: it was rotated or the connector deleted. Get a new one with: aqs edge connectors rotate <connector>", err)
	case errors.Is(err, edge.ErrDisabled):
		return fmt.Errorf("%w\nThe connector is disabled; enable it in the dashboard", err)
	}
	return err
}

// edgeAgentOptions wires the agent callbacks to the terminal: one line per
// stream, connection state changes, and (for `run`) assignments.
func edgeAgentOptions(token, connectURL string, allow []string, asJSON, showAssignments bool) edge.Options {
	var mu sync.Mutex
	lastState := ""
	human := projectHumanOut(asJSON)
	return edge.Options{
		ConnectURL: connectURL,
		Token:      token,
		Version:    "aqs/" + version.Version,
		Allow:      allow,
		Log: func(format string, args ...any) {
			debugf(format, args...) // the agent prefixes its lines with "edge: "
		},
		OnState: func(state edge.State) {
			line := fmt.Sprintf("connected (%d session%s)", state.Connected, plural(state.Connected))
			if state.Connected == 0 {
				line = "disconnected, reconnecting"
				if text := edgeErrText(state.LastError); text != "" {
					line += ": " + text
				}
			}
			mu.Lock()
			changed := line != lastState
			lastState = line
			mu.Unlock()
			if !changed {
				return
			}
			if asJSON {
				_ = edgePrintJSONLine(map[string]any{"type": "state", "connectorId": state.ConnectorID, "connected": state.Connected, "lastError": edgeErrText(state.LastError)})
				return
			}
			_, _ = fmt.Fprintf(human, "%s  %s\n", time.Now().Format("15:04:05"), line)
		},
		OnAssignments: func(assignments []edge.Assignment) {
			if !showAssignments {
				return
			}
			if asJSON {
				_ = edgePrintJSONLine(map[string]any{"type": "assignments", "assignments": assignments})
				return
			}
			_, _ = fmt.Fprint(rtOut, formatEdgeAssignments(assignments))
		},
		OnStream: func(event edge.StreamEvent) {
			if asJSON {
				_ = edgePrintJSONLine(map[string]any{
					"type": "stream", "at": event.At, "proxyId": event.ProxyID, "originId": event.OriginID,
					"target": event.Target, "bytesIn": event.BytesIn, "bytesOut": event.BytesOut,
					"durationMs": edgeDurationMs(event.Duration), "error": edgeErrText(event.Err),
				})
				return
			}
			_, _ = fmt.Fprintln(rtOut, formatEdgeStreamLine(event.At, event.Target, event.BytesIn, event.BytesOut, event.Duration, event.Err))
		},
	}
}

func formatEdgeAssignments(assignments []edge.Assignment) string {
	var b strings.Builder
	if len(assignments) == 0 {
		b.WriteString("No origins assigned to this connector yet; add one in the dashboard.\n")
		return b.String()
	}
	b.WriteString("Serving:\n")
	for _, a := range assignments {
		hosts := strings.Join(a.Hosts, ", ")
		if hosts == "" {
			hosts = a.ProxyID
		}
		fmt.Fprintf(&b, "  %s  →  %s (%s)\n", hosts, a.Target, a.Scheme)
	}
	return b.String()
}

// formatEdgeStreamLine: time, target, bytes, duration, error. Arguments are
// any so the line follows the agent's field types.
func formatEdgeStreamLine(at, target, bytesIn, bytesOut, duration, errValue any) string {
	stamp := time.Now().Format("15:04:05")
	if t, ok := at.(time.Time); ok && !t.IsZero() {
		stamp = t.Local().Format("15:04:05")
	}
	line := fmt.Sprintf("%s  %-21s  in %-9s out %-9s %s", stamp, fmt.Sprint(target),
		formatBytes(edgeInt64(bytesIn)), formatBytes(edgeInt64(bytesOut)), edgeDurationText(duration))
	if text := edgeErrText(errValue); text != "" {
		line += "  error: " + text
	}
	return line
}

func edgeErrText(value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case error:
		if v == nil {
			return ""
		}
		return v.Error()
	case string:
		return v
	case *string:
		if v == nil {
			return ""
		}
		return *v
	}
	return fmt.Sprint(value)
}

func edgeInt64(value any) int64 {
	switch v := value.(type) {
	case int64:
		return v
	case int:
		return int64(v)
	case uint64:
		return int64(v)
	case int32:
		return int64(v)
	case float64:
		return int64(v)
	}
	return 0
}

func edgeDurationMs(value any) int64 {
	if d, ok := value.(time.Duration); ok {
		return d.Milliseconds()
	}
	return edgeInt64(value)
}

func edgeDurationText(value any) string {
	if d, ok := value.(time.Duration); ok {
		if d < time.Second {
			return fmt.Sprintf("%dms", d.Milliseconds())
		}
		return d.Round(100 * time.Millisecond).String()
	}
	return fmt.Sprintf("%dms", edgeInt64(value))
}

func edgePrintJSONLine(value any) error {
	encoded, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(rtOut, string(encoded))
	return err
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// ---------------------------------------------------------------------------
// Proxies
// ---------------------------------------------------------------------------

func edgeListFlow(args []string) error {
	f := newEdgeFlags("list")
	pos, err := edgeParse(f, args)
	if err != nil {
		return err
	}
	if len(pos) != 0 {
		return errors.New("usage: aqs edge list [--project <id|name>] [--json]")
	}
	ec, err := edgeOpen(f, false)
	if err != nil {
		return err
	}
	proxies, raw, err := fetchEdgeProxies(ec.token, ec.project.ID)
	if err != nil {
		return err
	}
	if *f.asJSON {
		_, err = fmt.Fprintln(rtOut, string(raw))
		return err
	}
	if len(proxies) == 0 {
		_, _ = fmt.Fprintln(rtOut, "No edge proxies. Expose a local port with: aqs edge http 3000")
		return nil
	}
	_, _ = fmt.Fprintf(rtOut, "%-30s  %-20s  %-5s  %-8s  %s\n", "ID", "LABEL", "PROTO", "STATUS", "URL")
	for _, proxy := range proxies {
		label := firstNonEmpty(proxy.Label, proxy.Name, "-")
		if proxy.Quick {
			label += " (quick)"
		}
		urls := edgeProxyURLs(proxy)
		first := "-"
		if len(urls) > 0 {
			first = urls[0]
		}
		_, _ = fmt.Fprintf(rtOut, "%-30s  %-20s  %-5s  %-8s  %s\n", proxy.ID, label, proxy.Protocol, edgeStatusText(proxy), first)
	}
	return nil
}

func edgeStatusText(proxy edgeProxy) string {
	if proxy.PausedReason != nil && *proxy.PausedReason != "" && proxy.Status == "paused" {
		return "paused:" + *proxy.PausedReason
	}
	return proxy.Status
}

func edgeOneProxyArgs(name string, args []string, extra func(*flag.FlagSet)) (edgeFlags, string, error) {
	f := newEdgeFlags(name)
	if extra != nil {
		extra(f.fs)
	}
	pos, err := edgeParse(f, args)
	if err != nil {
		return f, "", err
	}
	if len(pos) != 1 {
		return f, "", fmt.Errorf("usage: aqs edge %s <proxy>", name)
	}
	return f, pos[0], nil
}

func edgeGetFlow(args []string) error {
	f, ref, err := edgeOneProxyArgs("get", args, nil)
	if err != nil {
		return err
	}
	ec, err := edgeOpen(f, false)
	if err != nil {
		return err
	}
	found, err := resolveEdgeProxy(ec.token, ec.project.ID, ref)
	if err != nil {
		return err
	}
	proxy, raw, err := fetchEdgeProxy(ec.token, ec.project.ID, found.ID)
	if err != nil {
		return err
	}
	if *f.asJSON {
		_, err = fmt.Fprintln(rtOut, string(raw))
		return err
	}
	w := rtOut
	_, _ = fmt.Fprintf(w, "%s  %s\n", proxy.ID, firstNonEmpty(proxy.Label, proxy.Name))
	_, _ = fmt.Fprintf(w, "  Protocol  %s\n  Status    %s\n  Region    %s\n", proxy.Protocol, edgeStatusText(proxy), proxy.RegionID)
	for _, u := range edgeProxyURLs(proxy) {
		_, _ = fmt.Fprintf(w, "  URL       %s\n", u)
	}
	if proxy.ExpiresAt != nil && *proxy.ExpiresAt != "" {
		_, _ = fmt.Fprintf(w, "  Expires   %s\n", *proxy.ExpiresAt)
	}
	if proxy.Quick {
		_, _ = fmt.Fprintln(w, "  Quick     yes (deleted when its agent stays offline)")
	}
	if proxy.LastSyncError != nil && *proxy.LastSyncError != "" {
		_, _ = fmt.Fprintf(w, "  Sync      error: %s\n", *proxy.LastSyncError)
	}
	_, _ = fmt.Fprintln(w, "  Origins:")
	for _, origin := range proxy.Origins {
		where := origin.Config.Target
		if origin.Kind == "address" {
			where = fmt.Sprintf("%s://%s", firstNonEmpty(origin.Config.Scheme, "http"), net.JoinHostPort(origin.Config.Host, strconv.Itoa(origin.Config.Port)))
		} else if origin.Config.ConnectorID != "" {
			where = fmt.Sprintf("%s via %s", where, origin.Config.ConnectorID)
		}
		state := "enabled"
		if !origin.Enabled {
			state = "disabled"
		} else if origin.Drain {
			state = "draining"
		}
		_, _ = fmt.Fprintf(w, "    %s  %-9s %-7s w%-3d %-8s %s\n", origin.ID, origin.Kind, origin.Tier, origin.Weight, state, where)
	}
	return nil
}

type edgeCreateOptions struct {
	Name        string
	Protocol    string
	Origin      string
	Connector   string
	Target      string
	HTTPSOrigin bool
	Expires     string
}

func parseEdgeCreateOptions(args []string) (edgeCreateOptions, edgeFlags, error) {
	f := newEdgeFlags("create")
	opts := edgeCreateOptions{}
	if err := edgeRejectLabelFlag(args); err != nil {
		return opts, f, err
	}
	f.fs.StringVar(&opts.Name, "name", "", "")
	f.fs.StringVar(&opts.Protocol, "protocol", "http", "")
	f.fs.StringVar(&opts.Origin, "origin", "", "")
	f.fs.StringVar(&opts.Connector, "connector", "", "")
	f.fs.StringVar(&opts.Target, "target", "", "")
	f.fs.BoolVar(&opts.HTTPSOrigin, "https-origin", false, "")
	f.fs.StringVar(&opts.Expires, "expires", "", "")
	pos, err := edgeParse(f, args)
	if err != nil {
		return opts, f, err
	}
	usage := errors.New("usage: aqs edge create [--protocol http|tcp] (--origin <http://host:port> | --connector <id|name> --target <host:port>)")
	if len(pos) != 0 {
		return opts, f, usage
	}
	opts.Protocol = strings.ToLower(strings.TrimSpace(opts.Protocol))
	if opts.Protocol != "http" && opts.Protocol != "tcp" {
		return opts, f, fmt.Errorf("invalid --protocol %q: expected http or tcp", opts.Protocol)
	}
	if (opts.Origin == "") == (opts.Connector == "") {
		return opts, f, fmt.Errorf("invalid arguments: give either --origin or --connector with --target\n%v", usage)
	}
	if opts.Connector != "" {
		if opts.Target == "" {
			return opts, f, errors.New("invalid arguments: --connector needs --target <host:port>")
		}
		if opts.Target, err = normalizeEdgeTarget(opts.Target); err != nil {
			return opts, f, err
		}
	} else if opts.Target != "" {
		return opts, f, errors.New("invalid arguments: --target goes with --connector")
	}
	if _, err := edgeExpiresAt(opts.Expires, time.Now()); err != nil {
		return opts, f, err
	}
	return opts, f, nil
}

// parseEdgeAddressOrigin turns --origin into an address origin config:
// http://1.2.3.4:8080, https://api.example.com, tcp://1.2.3.4:22 or 1.2.3.4:22.
func parseEdgeAddressOrigin(value, protocol string) (map[string]any, error) {
	value = strings.TrimSpace(value)
	if !strings.Contains(value, "://") {
		scheme := "http"
		if protocol == "tcp" {
			scheme = "tcp"
		}
		value = scheme + "://" + value
	}
	u, err := url.Parse(value)
	if err != nil || u.Hostname() == "" {
		return nil, fmt.Errorf("invalid --origin %q: expected scheme://host:port", value)
	}
	scheme := strings.ToLower(u.Scheme)
	if protocol == "tcp" && scheme != "tcp" || protocol == "http" && scheme != "http" && scheme != "https" {
		return nil, fmt.Errorf("invalid --origin %q: a %s proxy needs a %s origin", value, protocol, map[string]string{"tcp": "tcp://", "http": "http:// or https://"}[protocol])
	}
	port := 0
	if p := u.Port(); p != "" {
		port, err = strconv.Atoi(p)
		if err != nil || port < 1 || port > 65535 {
			return nil, fmt.Errorf("invalid --origin port %q", p)
		}
	} else {
		switch scheme {
		case "http":
			port = 80
		case "https":
			port = 443
		default:
			return nil, fmt.Errorf("invalid --origin %q: a TCP origin needs a port", value)
		}
	}
	if u.Path != "" && u.Path != "/" {
		return nil, fmt.Errorf("invalid --origin %q: no path, only scheme://host:port", value)
	}
	return map[string]any{"type": "address", "scheme": scheme, "host": u.Hostname(), "port": port, "tlsVerify": scheme == "https"}, nil
}

// buildEdgeCreateInput is the body of POST edge/proxies/create for
// aqs edge create. connectorID is the resolved connector (connector origins).
func buildEdgeCreateInput(opts edgeCreateOptions, regionID, connectorID string, now time.Time) (edgeCreateProxyInput, error) {
	expiresAt, err := edgeExpiresAt(opts.Expires, now)
	if err != nil {
		return edgeCreateProxyInput{}, err
	}
	origin := edgeOriginInput{Tier: "primary", Weight: 100}
	if opts.Origin != "" {
		config, err := parseEdgeAddressOrigin(opts.Origin, opts.Protocol)
		if err != nil {
			return edgeCreateProxyInput{}, err
		}
		origin.Kind, origin.Config = "address", config
	} else {
		origin.Kind = "connector"
		origin.Config = map[string]any{"type": "connector", "connectorId": connectorID, "target": opts.Target, "scheme": edgeOriginScheme(opts.Protocol, opts.HTTPSOrigin), "tlsVerify": false}
	}
	return edgeCreateProxyInput{
		RegionID: regionID, Protocol: opts.Protocol, Name: opts.Name,
		ExpiresAt: expiresAt, Origins: []edgeOriginInput{origin},
	}, nil
}

func edgeCreateFlow(args []string) error {
	opts, f, err := parseEdgeCreateOptions(args)
	if err != nil {
		return err
	}
	ec, err := edgeOpen(f, true)
	if err != nil {
		return err
	}
	connectorID := ""
	if opts.Connector != "" {
		connector, err := resolveEdgeConnector(ec.token, ec.project.ID, opts.Connector)
		if err != nil {
			return err
		}
		connectorID = connector.ID
	}
	input, err := buildEdgeCreateInput(opts, ec.regionID, connectorID, edgeNow())
	if err != nil {
		return err
	}
	result, raw, err := createEdgeProxy(ec.token, ec.project.ID, input)
	if err != nil {
		return err
	}
	if *f.asJSON {
		_, err = fmt.Fprintln(rtOut, string(raw))
		return err
	}
	_, _ = fmt.Fprintf(rtOut, "Created %s (%s).\n", result.Proxy.ID, firstNonEmpty(result.Proxy.Label, result.Proxy.Name, result.Proxy.Protocol))
	for _, u := range edgeProxyURLs(result.Proxy) {
		_, _ = fmt.Fprintf(rtOut, "  %s\n", u)
	}
	if connectorID != "" {
		_, _ = fmt.Fprintf(rtOut, "Run the connector's agent where %s is reachable: aqs edge run --token <token>\n", opts.Target)
	}
	return nil
}

func edgeDeleteFlow(args []string) error {
	var yes *bool
	f, ref, err := edgeOneProxyArgs("delete", args, func(fs *flag.FlagSet) { yes = projectYesFlag(fs) })
	if err != nil {
		return err
	}
	ec, err := edgeOpen(f, false)
	if err != nil {
		return err
	}
	proxy, err := resolveEdgeProxy(ec.token, ec.project.ID, ref)
	if err != nil {
		return err
	}
	if !*yes {
		if !rtInteractive() {
			return errors.New("invalid arguments: pass --yes to delete a proxy in noninteractive mode")
		}
		ok, confirmErr := projectConfirmYes(projectHumanOut(*f.asJSON), fmt.Sprintf("Delete edge proxy %s (%s)?", firstNonEmpty(proxy.Label, proxy.Name, proxy.ID), proxy.ID))
		if confirmErr != nil {
			return confirmErr
		}
		if !ok {
			return errors.New("cancelled")
		}
	}
	if err := deleteEdgeProxy(ec.token, ec.project.ID, proxy.ID); err != nil {
		return err
	}
	if *f.asJSON {
		return rtPrintJSON(map[string]any{"id": proxy.ID, "deleted": true})
	}
	_, _ = fmt.Fprintf(rtOut, "Deleted %s.\n", proxy.ID)
	return nil
}

func edgePauseFlow(pause bool, args []string) error {
	name := "resume"
	if pause {
		name = "pause"
	}
	f, ref, err := edgeOneProxyArgs(name, args, nil)
	if err != nil {
		return err
	}
	ec, err := edgeOpen(f, false)
	if err != nil {
		return err
	}
	proxy, err := resolveEdgeProxy(ec.token, ec.project.ID, ref)
	if err != nil {
		return err
	}
	updated, raw, err := setEdgeProxyPaused(ec.token, ec.project.ID, proxy.ID, pause)
	if err != nil {
		return err
	}
	if *f.asJSON {
		_, err = fmt.Fprintln(rtOut, string(raw))
		return err
	}
	_, _ = fmt.Fprintf(rtOut, "%s is %s.\n", proxy.ID, firstNonEmpty(edgeStatusText(updated), map[bool]string{true: "paused", false: "active"}[pause]))
	return nil
}

// ---------------------------------------------------------------------------
// Logs and inspector
// ---------------------------------------------------------------------------

func edgeLogsFlow(args []string) error {
	var follow *bool
	var limit *int
	f, ref, err := edgeOneProxyArgs("logs", args, func(fs *flag.FlagSet) {
		follow = fs.Bool("follow", false, "")
		fs.BoolVar(follow, "f", false, "")
		limit = fs.Int("limit", 100, "")
	})
	if err != nil {
		return err
	}
	ec, err := edgeOpen(f, false)
	if err != nil {
		return err
	}
	proxy, err := resolveEdgeProxy(ec.token, ec.project.ID, ref)
	if err != nil {
		return err
	}
	ctx, cancel := edgeRunContext()
	defer cancel()
	seen := map[string]bool{}
	for first := true; ; first = false {
		logs, raw, err := fetchEdgeProxyLogs(ec.token, ec.project.ID, proxy.ID, *limit)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		if *f.asJSON && !*follow {
			_, err = fmt.Fprintln(rtOut, string(raw))
			return err
		}
		// Entries come newest first; print oldest first, once each.
		for i := len(logs.Entries) - 1; i >= 0; i-- {
			entry := logs.Entries[i]
			key := fmt.Sprintf("%s|%s|%s|%s|%d|%s", entry.Timestamp, entry.Method, entry.Host, entry.Path, entry.Status, entry.ClientIP)
			if seen[key] {
				continue
			}
			seen[key] = true
			if *f.asJSON {
				_ = edgePrintJSONLine(entry)
				continue
			}
			_, _ = fmt.Fprintln(rtOut, formatEdgeLogLine(entry))
		}
		if first && len(logs.Entries) == 0 && !*f.asJSON {
			_, _ = fmt.Fprintln(projectHumanOut(*f.asJSON), "No requests yet.")
		}
		if !*follow {
			return nil
		}
		if SleepContext(ctx, edgePollInterval) != nil {
			return nil
		}
	}
}

func formatEdgeLogLine(entry edgeLogEntry) string {
	line := fmt.Sprintf("%s  %-15s  %3d  %-6s %s%s  %.0fms", entry.Timestamp, entry.ClientIP, entry.Status, entry.Method, entry.Host, entry.Path, entry.DurationMs)
	if entry.BlockedBy != nil && *entry.BlockedBy != "" {
		line += "  blocked by " + *entry.BlockedBy
	}
	return line
}

func edgeInspectFlow(args []string) error {
	var on, off, bodies, follow *bool
	var replay *string
	f, ref, err := edgeOneProxyArgs("inspect", args, func(fs *flag.FlagSet) {
		on = fs.Bool("on", false, "")
		off = fs.Bool("off", false, "")
		bodies = fs.Bool("bodies", false, "")
		follow = fs.Bool("follow", false, "")
		fs.BoolVar(follow, "f", false, "")
		replay = fs.String("replay", "", "")
	})
	if err != nil {
		return err
	}
	if *on && *off {
		return errors.New("invalid arguments: --on and --off together")
	}
	if *bodies && !*on {
		return errors.New("invalid arguments: --bodies goes with --on")
	}
	if *replay != "" && (*on || *off || *follow) {
		return errors.New("invalid arguments: --replay runs alone")
	}
	ec, err := edgeOpen(f, false)
	if err != nil {
		return err
	}
	proxy, err := resolveEdgeProxy(ec.token, ec.project.ID, ref)
	if err != nil {
		return err
	}
	human := projectHumanOut(*f.asJSON)
	if *replay != "" {
		result, raw, err := replayEdgeRequest(ec.token, ec.project.ID, proxy.ID, strings.TrimSpace(*replay))
		if err != nil {
			return err
		}
		if *f.asJSON {
			_, err = fmt.Fprintln(rtOut, string(raw))
			return err
		}
		printEdgeReplay(result)
		return nil
	}
	if *on || *off {
		inspector, raw, err := updateEdgeInspector(ec.token, ec.project.ID, proxy.ID, *on, *bodies)
		if err != nil {
			return err
		}
		if *f.asJSON && !*follow {
			_, err = fmt.Fprintln(rtOut, string(raw))
			return err
		}
		if inspector.Enabled {
			until := ""
			if inspector.Until != nil {
				until = " until " + *inspector.Until
			}
			bodyNote := "headers only"
			if inspector.CaptureBodies {
				bodyNote = "with bodies"
			}
			_, _ = fmt.Fprintf(human, "Inspector on for %s%s (%s).\n", proxy.ID, until, bodyNote)
		} else {
			_, _ = fmt.Fprintf(human, "Inspector off for %s.\n", proxy.ID)
		}
		if !*follow {
			return nil
		}
	}
	ctx, cancel := edgeRunContext()
	defer cancel()
	seen := map[string]bool{}
	for first := true; ; first = false {
		inspector, raw, err := fetchEdgeInspector(ec.token, ec.project.ID, proxy.ID)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		if *f.asJSON && !*follow {
			_, err = fmt.Fprintln(rtOut, string(raw))
			return err
		}
		if first && !inspector.Enabled {
			_, _ = fmt.Fprintf(human, "The inspector is off; turn it on with: aqs edge inspect %s --on\n", firstNonEmpty(proxy.Label, proxy.ID))
		}
		requests := append([]edgeInspectEntry{}, inspector.Requests...)
		sort.SliceStable(requests, func(i, j int) bool { return requests[i].At < requests[j].At })
		for _, entry := range requests {
			if seen[entry.ID] {
				continue
			}
			seen[entry.ID] = true
			if *f.asJSON {
				_ = edgePrintJSONLine(entry)
				continue
			}
			_, _ = fmt.Fprintf(rtOut, "%s  %s  %3d  %-6s %s%s  %dms  in %s out %s\n", entry.ID, entry.At, entry.Status, entry.Method, entry.Host,
				entry.Path+edgeQuerySuffix(entry.Query), entry.DurationMs, formatBytes(entry.BytesIn), formatBytes(entry.BytesOut))
		}
		if !*follow {
			if len(requests) > 0 {
				_, _ = fmt.Fprintf(human, "Replay one with: aqs edge inspect %s --replay <id>\n", firstNonEmpty(proxy.Label, proxy.ID))
			}
			return nil
		}
		if SleepContext(ctx, edgePollInterval) != nil {
			return nil
		}
	}
}

func edgeQuerySuffix(query string) string {
	if query == "" || strings.HasPrefix(query, "?") {
		return query
	}
	return "?" + query
}

func printEdgeReplay(result edgeReplayResult) {
	_, _ = fmt.Fprintf(rtOut, "Status %d in %dms\n", result.Status, result.DurationMs)
	names := make([]string, 0, len(result.Headers))
	for name := range result.Headers {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		for _, value := range result.Headers[name] {
			_, _ = fmt.Fprintf(rtOut, "%s: %s\n", name, value)
		}
	}
	body, err := base64.StdEncoding.DecodeString(result.BodyBase64)
	if err != nil || len(body) == 0 {
		return
	}
	_, _ = fmt.Fprintln(rtOut)
	_, _ = rtOut.Write(body)
	if len(body) > 0 && body[len(body)-1] != '\n' {
		_, _ = fmt.Fprintln(rtOut)
	}
	if result.Truncated {
		_, _ = fmt.Fprintln(rtErr, "(body truncated)")
	}
}

// ---------------------------------------------------------------------------
// Connectors
// ---------------------------------------------------------------------------

func edgeConnectorsFlow(args []string) error {
	action := "list"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		action, args = args[0], args[1:]
	}
	f := newEdgeFlags("connectors " + action)
	yes := projectYesFlag(f.fs)
	pos, err := edgeParse(f, args)
	if err != nil {
		return err
	}
	switch action {
	case "list", "ls":
		if len(pos) != 0 {
			return errors.New("usage: aqs edge connectors list")
		}
	case "create", "rotate", "delete", "rm", "remove":
		if len(pos) != 1 {
			return fmt.Errorf("usage: aqs edge connectors %s <%s>", action, map[bool]string{true: "name", false: "connector"}[action == "create"])
		}
	case "help":
		_, _ = fmt.Fprintln(rtOut, edgeUsage)
		return nil
	default:
		return unknownCommandError("edge connectors", action, []string{"list", "create", "rotate", "delete"})
	}
	ec, err := edgeOpen(f, action == "create")
	if err != nil {
		return err
	}
	switch action {
	case "list", "ls":
		connectors, raw, err := fetchEdgeConnectors(ec.token, ec.project.ID)
		if err != nil {
			return err
		}
		if *f.asJSON {
			_, err = fmt.Fprintln(rtOut, string(raw))
			return err
		}
		if len(connectors) == 0 {
			_, _ = fmt.Fprintln(rtOut, "No connectors. Create one with: aqs edge connectors create <name>")
			return nil
		}
		_, _ = fmt.Fprintf(rtOut, "%-30s  %-20s  %-8s  %-8s  %s\n", "ID", "NAME", "STATE", "SESSIONS", "LAST SEEN")
		for _, c := range connectors {
			state := "enabled"
			if !c.Enabled {
				state = "disabled"
			}
			lastSeen := "-"
			if c.LastSeenAt != nil && *c.LastSeenAt != "" {
				lastSeen = *c.LastSeenAt
			}
			name := c.Name
			if c.Quick {
				name += " (quick)"
			}
			_, _ = fmt.Fprintf(rtOut, "%-30s  %-20s  %-8s  %-8d  %s\n", c.ID, name, state, len(c.Sessions), lastSeen)
		}
		return nil
	case "create", "rotate":
		var result edgeConnectorSecret
		var raw json.RawMessage
		if action == "create" {
			result, raw, err = createEdgeConnector(ec.token, ec.project.ID, strings.TrimSpace(pos[0]), ec.regionID)
		} else {
			connector, resolveErr := resolveEdgeConnector(ec.token, ec.project.ID, pos[0])
			if resolveErr != nil {
				return resolveErr
			}
			result, raw, err = rotateEdgeConnector(ec.token, ec.project.ID, connector.ID)
		}
		if err != nil {
			return err
		}
		if *f.asJSON {
			// The one place a connector token is printed, as asked.
			_, err = fmt.Fprintln(rtOut, string(raw))
			return err
		}
		printEdgeConnectorSecret(action, result)
		return nil
	default:
		connector, err := resolveEdgeConnector(ec.token, ec.project.ID, pos[0])
		if err != nil {
			return err
		}
		if !*yes {
			if !rtInteractive() {
				return errors.New("invalid arguments: pass --yes to delete a connector in noninteractive mode")
			}
			ok, confirmErr := projectConfirmYes(projectHumanOut(*f.asJSON), fmt.Sprintf("Delete connector %s (%s)? Its agents disconnect and its origins go offline.", connector.Name, connector.ID))
			if confirmErr != nil {
				return confirmErr
			}
			if !ok {
				return errors.New("cancelled")
			}
		}
		if err := deleteEdgeConnector(ec.token, ec.project.ID, connector.ID); err != nil {
			return err
		}
		if *f.asJSON {
			return rtPrintJSON(map[string]any{"id": connector.ID, "deleted": true})
		}
		_, _ = fmt.Fprintf(rtOut, "Deleted connector %s.\n", connector.ID)
		return nil
	}
}

func printEdgeConnectorSecret(action string, result edgeConnectorSecret) {
	verb := "Created"
	if action == "rotate" {
		verb = "Rotated the token of"
	}
	command := firstNonEmpty(result.Command, "aqs edge run --token "+result.Token)
	_, _ = fmt.Fprintf(rtOut, "%s connector %s (%s).\n\n", verb, result.Connector.Name, result.Connector.ID)
	_, _ = fmt.Fprintf(rtOut, "  Token  %s\n\n", result.Token)
	_, _ = fmt.Fprintln(rtOut, "This token is shown once. Run the agent where your services are reachable:")
	_, _ = fmt.Fprintf(rtOut, "\n  %s\n\n", command)
	if action == "rotate" {
		_, _ = fmt.Fprintln(rtOut, "Agents using the old token are disconnected.")
	}
}
