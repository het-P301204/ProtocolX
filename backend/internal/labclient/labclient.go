// Package labclient talks to the protocolx-lab worker over its internal
// NDJSON streaming contract (docs/ARCHITECTURE.md).
package labclient

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"protocolx/internal/model"
)

// Client is a lab worker client. A nil *Client means no worker configured.
type Client struct {
	URL   string
	Token string
	HTTP  *http.Client
}

// New returns nil when url is empty.
func New(url, token string) *Client {
	if url == "" {
		return nil
	}
	return &Client{URL: url, Token: token, HTTP: &http.Client{}}
}

func (c *Client) req(ctx context.Context, method, path string, body any) (*http.Response, error) {
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			return nil, err
		}
	}
	r, err := http.NewRequestWithContext(ctx, method, c.URL+path, &buf)
	if err != nil {
		return nil, err
	}
	r.Header.Set("Content-Type", "application/json")
	if c.Token != "" {
		r.Header.Set("X-PX-Lab-Token", c.Token)
	}
	return c.HTTP.Do(r)
}

// Capabilities fetches the worker's capability probes.
func (c *Client) Capabilities(ctx context.Context) ([]model.Capability, error) {
	if c == nil {
		return nil, errors.New("no lab worker configured")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	resp, err := c.req(ctx, "GET", "/capabilities", nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("lab worker status %d", resp.StatusCode)
	}
	var out struct {
		Items []model.Capability `json:"items"`
	}
	return out.Items, json.NewDecoder(resp.Body).Decode(&out)
}

// Run streams a lab run. onEvent receives every line; the final "result"
// payload is returned raw.
func (c *Client) Run(ctx context.Context, kind string, params any, onEvent func(map[string]any)) (json.RawMessage, error) {
	if c == nil {
		return nil, errors.New("no lab worker configured")
	}
	resp, err := c.req(ctx, "POST", "/run", map[string]any{"kind": kind, "params": params})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 64<<10), 32<<20)
	for sc.Scan() {
		line := sc.Bytes()
		var head struct {
			Type   string          `json:"type"`
			Error  string          `json:"error"`
			Result json.RawMessage `json:"result"`
		}
		if json.Unmarshal(line, &head) != nil {
			continue
		}
		switch head.Type {
		case "result":
			return head.Result, nil
		case "error":
			return nil, errors.New(head.Error)
		}
		var m map[string]any
		if json.Unmarshal(line, &m) == nil && onEvent != nil {
			onEvent(m)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return nil, errors.New("lab worker stream ended without a result")
}
