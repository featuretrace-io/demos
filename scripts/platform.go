package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"
)

// ingest is where the agent sends and where CI announces deploys: port 443
// is TLS, any other port is a FeatureTrace on this machine.
func ingest() string {
	at := env("FEATURETRACE_ENDPOINT", env("FEATURETRACE_TENANT", "")+".ingest.featuretrace.io:443")
	if host, tls := strings.CutSuffix(at, ":443"); tls {
		return "https://" + host
	}
	return "http://" + at
}

// platform is FeatureTrace's query API, read with the workspace's read key:
// the same numbers as the dashboard, for scripts and for AI clients.
type platform struct {
	url, key string
	http     *http.Client
	calls    atomic.Int64
}

const readKeyHelp = `this needs a read key of your workspace: FEATURETRACE_READ_KEY in .env (ftr_...,
made on the dashboard under Settings, Read keys)`

func openPlatform() (*platform, error) {
	key := env("FEATURETRACE_READ_KEY", "")
	if key == "" {
		return nil, fmt.Errorf("%s", readKeyHelp)
	}
	// <workspace>.ingest.<domain> takes telemetry, <workspace>.api.<domain> answers.
	at := env("FEATURETRACE_API_URL", strings.Replace(ingest(), ".ingest.", ".api.", 1))
	return &platform{url: strings.TrimRight(at, "/"), key: key, http: newClient(20 * time.Second)}, nil
}

func (p *platform) ask(method, path string, body, out any) error {
	var payload io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		payload = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, p.url+path, payload)
	if err != nil {
		return err
	}
	req.Header.Set("authorization", "Bearer "+p.key)
	req.Header.Set("accept", "application/json, text/event-stream")
	req.Header.Set("user-agent", "northline-demo") // who proposed it, on a dashboard
	if body != nil {
		req.Header.Set("content-type", "application/json")
	}
	res, err := p.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		return err
	}
	if res.StatusCode >= 300 {
		return fmt.Errorf("%s answered %d %.200s", path, res.StatusCode, strings.TrimSpace(string(raw)))
	}
	return json.Unmarshal(raw, out)
}

func (p *platform) get(path string, query url.Values, out any) error {
	if len(query) > 0 {
		path += "?" + query.Encode()
	}
	return p.ask(http.MethodGet, path, nil, out)
}

// tool calls one MCP tool, as Claude or any other MCP client would.
func (p *platform) tool(name string, arguments any) (string, error) {
	var result struct {
		IsError bool `json:"isError"`
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := p.mcp("tools/call", map[string]any{"name": name, "arguments": arguments}, &result); err != nil {
		return "", err
	}
	var text strings.Builder
	for _, part := range result.Content {
		text.WriteString(part.Text)
	}
	if result.IsError {
		return "", fmt.Errorf("%s: %s", name, text.String())
	}
	return text.String(), nil
}

func (p *platform) mcp(method string, params, out any) error {
	var reply struct {
		Result json.RawMessage `json:"result"`
		Error  *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	call := map[string]any{"jsonrpc": "2.0", "id": p.calls.Add(1), "method": method, "params": params}
	if err := p.ask(http.MethodPost, "/mcp", call, &reply); err != nil {
		return err
	}
	if reply.Error != nil {
		return fmt.Errorf("mcp %s: %s", method, reply.Error.Message)
	}
	return json.Unmarshal(reply.Result, out)
}
