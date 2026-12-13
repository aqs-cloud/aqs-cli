package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// AQS Edge calls on the Dashboard API. Base /api/v1/projects/{projectId}/edge
// where projectId is the global project id (CONTRACT.md §3).

func edgePath(projectID string, parts ...string) string {
	path := apiHost + "/api/v1/projects/" + url.PathEscape(strings.TrimSpace(projectID)) + "/edge"
	for _, part := range parts {
		path += "/" + url.PathEscape(part)
	}
	return path
}

// edgeGet decodes into out and also returns the raw answer for --json.
func edgeGet(token, requestURL string, out any) (json.RawMessage, error) {
	var raw json.RawMessage
	if err := doJSONRequest(http.MethodGet, requestURL, token, nil, &raw); err != nil {
		return nil, edgeAPIError(err)
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return raw, fmt.Errorf("unexpected edge answer: %w", err)
		}
	}
	return raw, nil
}

func edgeSend(method, token, requestURL string, body, out any) (json.RawMessage, error) {
	if body == nil && (method == http.MethodPost || method == http.MethodPut) {
		body = map[string]any{}
	}
	var raw json.RawMessage
	if err := doJSONRequest(method, requestURL, token, body, &raw); err != nil {
		return nil, edgeAPIError(err)
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return raw, fmt.Errorf("unexpected edge answer: %w", err)
		}
	}
	return raw, nil
}

// edgeAPIError adds a hint to the Edge refusals a CLI user can act on. The
// wrapped *apiError keeps exit codes intact.
func edgeAPIError(err error) error {
	var apiErr *apiError
	if !errors.As(err, &apiErr) {
		return err
	}
	hint := ""
	switch {
	case apiErr.Code == "EDGE_REVISION_CONFLICT":
		hint = "The proxy changed meanwhile; run the command again."
	case strings.Contains(apiErr.Code, "LABEL"):
		hint = "Choose another --label (lowercase letters, digits and dashes)."
	case strings.Contains(apiErr.Code, "LIMIT"):
		hint = "Delete a proxy or connector you no longer use (aqs edge list / aqs edge connectors list)."
	case strings.Contains(apiErr.Code, "UNAVAILABLE") || strings.Contains(apiErr.Code, "DISABLED"):
		hint = "AQS Edge is not available in this region; choose another with --region."
	case apiErr.Status == http.StatusPaymentRequired || strings.Contains(apiErr.Code, "BALANCE") || strings.Contains(apiErr.Code, "BILLING"):
		hint = "Top up the project's balance in the dashboard."
	}
	if hint == "" {
		return globalProjectAPIError(err)
	}
	return fmt.Errorf("%w\n%s", err, hint)
}

// ---------------------------------------------------------------------------
// Proxies
// ---------------------------------------------------------------------------

func fetchEdgeProxies(token, projectID string) ([]edgeProxy, json.RawMessage, error) {
	var payload struct {
		Proxies []edgeProxy `json:"proxies"`
	}
	raw, err := edgeGet(token, edgePath(projectID, "proxies"), &payload)
	return payload.Proxies, raw, err
}

func fetchEdgeProxy(token, projectID, proxyID string) (edgeProxy, json.RawMessage, error) {
	var payload struct {
		Proxy edgeProxy `json:"proxy"`
	}
	raw, err := edgeGet(token, edgePath(projectID, "proxies", proxyID), &payload)
	return payload.Proxy, raw, err
}

func createEdgeProxy(token, projectID string, input edgeCreateProxyInput) (edgeCreateProxyResult, json.RawMessage, error) {
	var result edgeCreateProxyResult
	raw, err := edgeSend(http.MethodPost, token, edgePath(projectID, "proxies", "create"), input, &result)
	return result, raw, err
}

func deleteEdgeProxy(token, projectID, proxyID string) error {
	_, err := edgeSend(http.MethodDelete, token, edgePath(projectID, "proxies", proxyID, "delete"), nil, nil)
	return err
}

// deleteEdgeProxyAfterInterrupt deletes a quick proxy once Ctrl-C has
// cancelled the root context: it runs on its own short deadline, inside the
// force-quit grace period.
func deleteEdgeProxyAfterInterrupt(token, projectID, proxyID string) error {
	err := DoJSON(http.MethodDelete, edgePath(projectID, "proxies", proxyID, "delete"), token, nil, nil,
		RequestOptions{Context: context.Background(), Timeout: 4 * time.Second, NoRetry: true})
	return edgeAPIError(err)
}

func setEdgeProxyPaused(token, projectID, proxyID string, paused bool) (edgeProxy, json.RawMessage, error) {
	action := "resume"
	if paused {
		action = "pause"
	}
	var payload struct {
		Proxy edgeProxy `json:"proxy"`
	}
	raw, err := edgeSend(http.MethodPost, token, edgePath(projectID, "proxies", proxyID, action), nil, &payload)
	return payload.Proxy, raw, err
}

func fetchEdgeProxyLogs(token, projectID, proxyID string, limit int) (edgeLogs, json.RawMessage, error) {
	requestURL := edgePath(projectID, "proxies", proxyID, "logs")
	if limit > 0 {
		requestURL += fmt.Sprintf("?limit=%d", limit)
	}
	var logs edgeLogs
	raw, err := edgeGet(token, requestURL, &logs)
	return logs, raw, err
}

func fetchEdgeInspector(token, projectID, proxyID string) (edgeInspector, json.RawMessage, error) {
	var inspector edgeInspector
	raw, err := edgeGet(token, edgePath(projectID, "proxies", proxyID, "inspector"), &inspector)
	return inspector, raw, err
}

func updateEdgeInspector(token, projectID, proxyID string, enabled, captureBodies bool) (edgeInspector, json.RawMessage, error) {
	var inspector edgeInspector
	body := map[string]any{"enabled": enabled, "captureBodies": captureBodies}
	raw, err := edgeSend(http.MethodPut, token, edgePath(projectID, "proxies", proxyID, "inspector", "update"), body, &inspector)
	return inspector, raw, err
}

func replayEdgeRequest(token, projectID, proxyID, requestID string) (edgeReplayResult, json.RawMessage, error) {
	var result edgeReplayResult
	raw, err := edgeSend(http.MethodPost, token, edgePath(projectID, "proxies", proxyID, "inspector", "replay"), map[string]any{"requestId": requestID}, &result)
	return result, raw, err
}

// resolveEdgeProxy finds a proxy by id, label or name (case-insensitive).
func resolveEdgeProxy(token, projectID, ref string) (edgeProxy, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return edgeProxy{}, errors.New("invalid arguments: proxy id or label required")
	}
	proxies, _, err := fetchEdgeProxies(token, projectID)
	if err != nil {
		return edgeProxy{}, err
	}
	return pickEdgeProxy(proxies, ref)
}

func pickEdgeProxy(proxies []edgeProxy, ref string) (edgeProxy, error) {
	var byName []edgeProxy
	names := []string{}
	for _, proxy := range proxies {
		if proxy.ID == ref {
			return proxy, nil
		}
		if proxy.Label != "" && strings.EqualFold(proxy.Label, ref) {
			return proxy, nil
		}
		if proxy.Name != "" && strings.EqualFold(proxy.Name, ref) {
			byName = append(byName, proxy)
		}
		if proxy.Label != "" {
			names = append(names, proxy.Label)
		} else if proxy.Name != "" {
			names = append(names, proxy.Name)
		}
	}
	switch len(byName) {
	case 1:
		return byName[0], nil
	case 0:
	default:
		ids := []string{}
		for _, proxy := range byName {
			ids = append(ids, proxy.ID)
		}
		return edgeProxy{}, fmt.Errorf("proxy name '%s' is ambiguous (%s); use the proxy id", ref, strings.Join(ids, ", "))
	}
	msg := fmt.Sprintf("edge proxy '%s' not found", ref)
	if s := closestMatch(strings.ToLower(ref), names); s != "" {
		msg += fmt.Sprintf(". Did you mean '%s'?", s)
	} else if len(proxies) == 0 {
		msg += ". Create one with: aqs edge http <port>"
	}
	return edgeProxy{}, errors.New(msg)
}

// ---------------------------------------------------------------------------
// Connectors
// ---------------------------------------------------------------------------

func fetchEdgeConnectors(token, projectID string) ([]edgeConnector, json.RawMessage, error) {
	var payload struct {
		Connectors []edgeConnector `json:"connectors"`
	}
	raw, err := edgeGet(token, edgePath(projectID, "connectors"), &payload)
	return payload.Connectors, raw, err
}

func createEdgeConnector(token, projectID, name, regionID string) (edgeConnectorSecret, json.RawMessage, error) {
	var result edgeConnectorSecret
	raw, err := edgeSend(http.MethodPost, token, edgePath(projectID, "connectors", "create"), map[string]any{"name": name, "regionId": regionID}, &result)
	return result, raw, err
}

func rotateEdgeConnector(token, projectID, connectorID string) (edgeConnectorSecret, json.RawMessage, error) {
	var result edgeConnectorSecret
	raw, err := edgeSend(http.MethodPost, token, edgePath(projectID, "connectors", connectorID, "rotate"), nil, &result)
	return result, raw, err
}

func deleteEdgeConnector(token, projectID, connectorID string) error {
	_, err := edgeSend(http.MethodDelete, token, edgePath(projectID, "connectors", connectorID, "delete"), nil, nil)
	return err
}

// resolveEdgeConnector finds a connector by id or name (case-insensitive).
func resolveEdgeConnector(token, projectID, ref string) (edgeConnector, error) {
	ref = strings.TrimSpace(ref)
	connectors, _, err := fetchEdgeConnectors(token, projectID)
	if err != nil {
		return edgeConnector{}, err
	}
	var byName []edgeConnector
	names := []string{}
	for _, connector := range connectors {
		if connector.ID == ref {
			return connector, nil
		}
		if strings.EqualFold(connector.Name, ref) {
			byName = append(byName, connector)
		}
		names = append(names, connector.Name)
	}
	if len(byName) == 1 {
		return byName[0], nil
	}
	if len(byName) > 1 {
		return edgeConnector{}, fmt.Errorf("connector name '%s' is ambiguous; use the connector id", ref)
	}
	msg := fmt.Sprintf("edge connector '%s' not found", ref)
	if s := closestMatch(strings.ToLower(ref), names); s != "" {
		msg += fmt.Sprintf(". Did you mean '%s'?", s)
	} else if len(connectors) == 0 {
		msg += ". Create one with: aqs edge connectors create <name>"
	}
	return edgeConnector{}, errors.New(msg)
}

// ---------------------------------------------------------------------------
// Project and region
// ---------------------------------------------------------------------------

// resolveEdgeProject picks the global project Edge works in: --project as a
// gpj_ id or a global project name, else the only global project.
func resolveEdgeProject(token, ref string) (globalProjectSummary, error) {
	ref = strings.TrimSpace(ref)
	if isGlobalProjectID(ref) {
		return fetchGlobalProject(token, ref)
	}
	projects, err := fetchGlobalProjects(token, "")
	if err != nil {
		return globalProjectSummary{}, globalProjectAPIError(err)
	}
	if ref != "" {
		var matches []globalProjectSummary
		names := []string{}
		for _, candidate := range projects {
			if candidate.ID == ref {
				return candidate, nil
			}
			if strings.EqualFold(candidate.Name, ref) {
				matches = append(matches, candidate)
			}
			names = append(names, candidate.Name)
		}
		switch len(matches) {
		case 1:
			return matches[0], nil
		case 0:
			msg := fmt.Sprintf("project '%s' not found (Edge works in projects listed by: aqs projects)", ref)
			if s := closestMatch(strings.ToLower(ref), names); s != "" {
				msg += fmt.Sprintf(". Did you mean '%s'?", s)
			}
			return globalProjectSummary{}, errors.New(msg)
		default:
			return globalProjectSummary{}, fmt.Errorf("project name '%s' is ambiguous; use the gpj_ project id", ref)
		}
	}
	switch len(projects) {
	case 0:
		return globalProjectSummary{}, errors.New("no project found: create one in the dashboard first")
	case 1:
		return projects[0], nil
	}
	names := make([]string, 0, len(projects))
	for _, candidate := range projects {
		names = append(names, fmt.Sprintf("%s (%s)", candidate.Name, candidate.ID))
	}
	return globalProjectSummary{}, fmt.Errorf("invalid arguments: choose the project with --project <id|name>: %s", strings.Join(names, ", "))
}

// resolveEdgeRegion turns --region (id, name or location) into a region id;
// without it, the project's only region, else the only available region.
func resolveEdgeRegion(token string, project globalProjectSummary, query string) (string, error) {
	query = strings.TrimSpace(query)
	if query != "" {
		for _, candidate := range project.Regions {
			if candidate.ID == query || strings.EqualFold(candidate.Name, query) || strings.EqualFold(candidate.Location, query) {
				return candidate.ID, nil
			}
		}
		if regions, err := fetchRegions(token); err == nil {
			for _, candidate := range regions {
				if regionMatchesQuery(candidate, query) {
					return candidate.ID, nil
				}
			}
		}
		return query, nil
	}
	if len(project.Regions) == 1 {
		return project.Regions[0].ID, nil
	}
	regions, err := fetchRegions(token)
	if err == nil {
		available := []region{}
		for _, candidate := range regions {
			if candidate.Available {
				available = append(available, candidate)
			}
		}
		if len(available) == 1 {
			return available[0].ID, nil
		}
		if len(regions) == 1 {
			return regions[0].ID, nil
		}
	}
	return "", errors.New("invalid arguments: choose the region with --region <region>")
}
