package api

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"protocolx/internal/store"
)

func newTestServer(t *testing.T, profile string) *httptest.Server {
	t.Helper()
	cfg := Config{Profile: profile, CertDir: t.TempDir(), SamplesDir: "../../../samples", WTAddr: "off",
		AllowedOrigins: []string{"http://localhost:3000"}, DemoHosts: []string{"cloudflare.com"}}
	s, err := New(cfg, store.NewMemory(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(func() { ts.Close(); s.Close() })
	return ts
}

func do(t *testing.T, ts *httptest.Server, method, path string, body any) (int, map[string]any, []byte) {
	t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, ts.URL+path, rd)
	req.Header.Set("Content-Type", "application/json")
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	return resp.StatusCode, m, raw
}

func TestHealthAndSecurityHeaders(t *testing.T) {
	ts := newTestServer(t, "core")
	resp, err := ts.Client().Get(ts.URL + "/api/health")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("status %d", resp.StatusCode)
	}
	for _, h := range []string{"X-Content-Type-Options", "Content-Security-Policy"} {
		if resp.Header.Get(h) == "" {
			t.Errorf("missing %s", h)
		}
	}
	code, _, _ := do(t, ts, "GET", "/api/nope", nil)
	if code != 404 {
		t.Errorf("unknown endpoint: %d", code)
	}
}

func TestScanRejectsUnsafeTargets(t *testing.T) {
	ts := newTestServer(t, "core")
	for _, target := range []string{"http://example.com", "https://localhost", "https://127.0.0.1", "https://169.254.169.254",
		"https://10.0.0.1", "https://user:pw@example.com", "https://example.com:22", "https://printer.local"} {
		code, m, _ := do(t, ts, "POST", "/api/scan", map[string]any{"target": target})
		if code < 400 || code >= 500 {
			t.Errorf("%s: expected 4xx, got %d %v", target, code, m)
		}
	}
}

func TestBodyLimit(t *testing.T) {
	ts := newTestServer(t, "core")
	big := strings.Repeat("a", 2<<20)
	resp, err := ts.Client().Post(ts.URL+"/api/scan", "application/json", strings.NewReader(`{"target":"`+big+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode < 400 {
		t.Fatalf("oversized body accepted: %d", resp.StatusCode)
	}
}

func TestHandshakeCaptureLocal(t *testing.T) {
	ts := newTestServer(t, "core")
	code, m, raw := do(t, ts, "POST", "/api/handshake/capture", map[string]any{"mode": "tcp-tls13"})
	if code != 200 {
		t.Fatalf("capture: %d %s", code, raw)
	}
	evs, _ := m["events"].([]any)
	if len(evs) == 0 {
		t.Fatal("no events")
	}
	id, _ := m["id"].(string)
	if code, _, _ := do(t, ts, "GET", "/api/sessions/"+id, nil); code != 200 {
		t.Errorf("stored session: %d", code)
	}
	if code, _, _ := do(t, ts, "GET", "/api/sessions/"+id+"/trace", nil); code != 200 {
		t.Errorf("trace: %d", code)
	}
	if code, _, _ := do(t, ts, "POST", "/api/handshake/capture", map[string]any{"mode": "bogus"}); code != 400 {
		t.Errorf("bogus mode: %d", code)
	}
}

func TestECHRun(t *testing.T) {
	ts := newTestServer(t, "core")
	code, m, raw := do(t, ts, "POST", "/api/ech/run", map[string]any{"mode": "ech"})
	if code != 200 {
		t.Fatalf("ech: %d %s", code, raw)
	}
	if m["echAccepted"] != true {
		t.Errorf("ECH not accepted: %s", raw)
	}
}

func TestBenchJobAndSSE(t *testing.T) {
	ts := newTestServer(t, "core")
	code, m, raw := do(t, ts, "POST", "/api/bench", map[string]any{"scenario": "small", "protocols": []string{"h1", "h2", "h3"},
		"iterations": 3, "warmup": 1, "concurrency": 1})
	if code != 202 {
		t.Fatalf("bench: %d %s", code, raw)
	}
	id := m["id"].(string)
	resp, err := ts.Client().Get(ts.URL + "/api/jobs/" + id + "/events")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("content-type %q", ct)
	}
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 64<<10), 8<<20)
	done := false
	deadline := time.Now().Add(60 * time.Second)
	for sc.Scan() && time.Now().Before(deadline) {
		line := sc.Text()
		if line == "event: error" {
			t.Fatal("job error event")
		}
		if line == "event: done" {
			done = true
			break
		}
	}
	if !done {
		t.Fatal("no done event")
	}
	_, job, _ := do(t, ts, "GET", "/api/jobs/"+id, nil)
	rid, _ := job["resultId"].(string)
	code, res, raw := do(t, ts, "GET", "/api/bench/"+rid, nil)
	if code != 200 {
		t.Fatalf("result: %d %s", code, raw)
	}
	results, _ := res["protocols"].([]any)
	if len(results) != 3 {
		t.Fatalf("expected 3 protocol results, got %d: %s", len(results), raw)
	}
	for _, r := range results {
		pr := r.(map[string]any)
		if pr["success"].(float64) < 1 {
			t.Errorf("%v had no successful samples", pr["protocol"])
		}
	}
	if code, _, _ := do(t, ts, "GET", "/api/bench/"+rid+"/export?format=csv", nil); code != 200 {
		t.Errorf("csv export: %d", code)
	}
}

func TestLabOnlyEndpointsInCore(t *testing.T) {
	ts := newTestServer(t, "core")
	code, m, _ := do(t, ts, "POST", "/api/lab/experiments", map[string]any{"profileId": "mobile-4g", "protocol": "h2"})
	if code != 409 || m["error"].(map[string]any)["code"] != "capability_unavailable" {
		t.Errorf("experiments in core: %d %v", code, m)
	}
}

func TestGRCAndConfig(t *testing.T) {
	ts := newTestServer(t, "core")
	if code, m, _ := do(t, ts, "GET", "/api/controls", nil); code != 200 || m["frameworks"] == nil {
		t.Errorf("controls: %d", code)
	}
	for _, srv := range []string{"nginx", "caddy"} {
		code, m, raw := do(t, ts, "POST", "/api/config/generate", map[string]any{"server": srv, "domain": "example.com", "http3": true, "ech": true, "hsts": true})
		if code != 200 {
			t.Fatalf("%s: %d %s", srv, code, raw)
		}
		cfg, _ := m["config"].(string)
		if !strings.Contains(cfg, "example.com") {
			t.Errorf("%s config missing domain:\n%s", srv, cfg)
		}
		if srv == "caddy" && !strings.Contains(cfg, "ech ") {
			t.Errorf("caddy config missing ech directive:\n%s", cfg)
		}
	}
}

func TestDemoProfileRestrictions(t *testing.T) {
	ts := newTestServer(t, "demo")
	code, _, _ := do(t, ts, "POST", "/api/bench", map[string]any{"scenario": "small", "protocols": []string{"h2"}})
	if code != 403 {
		t.Errorf("bench in demo: %d", code)
	}
	code, _, _ = do(t, ts, "POST", "/api/scan", map[string]any{"target": "https://example.org"})
	if code < 400 || code >= 500 {
		t.Errorf("non-allowlisted scan in demo: %d", code)
	}
}

func TestCORS(t *testing.T) {
	ts := newTestServer(t, "core")
	req, _ := http.NewRequest("OPTIONS", ts.URL+"/api/scan", nil)
	req.Header.Set("Origin", "http://localhost:3000")
	req.Header.Set("Access-Control-Request-Method", "POST")
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.Header.Get("Access-Control-Allow-Origin") != "http://localhost:3000" {
		t.Errorf("allowed origin not echoed")
	}
	req.Header.Set("Origin", "https://evil.example")
	resp, _ = ts.Client().Do(req)
	resp.Body.Close()
	if resp.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Errorf("disallowed origin echoed")
	}
}
