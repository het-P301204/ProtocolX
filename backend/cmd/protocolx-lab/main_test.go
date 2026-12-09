package main

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"protocolx/internal/lab/capabilities"
	"protocolx/internal/lab/netns"
	"protocolx/internal/lab/runner"
)

func newTestServer(token string) *httptest.Server {
	ex := netns.NewOSExecutor()
	r := runner.New(runner.Config{Exec: ex, Starter: runner.OSStarter{}, CertDir: "/nonexistent", DataDir: "/nonexistent"})
	s := &server{run: r, exec: ex, opts: capabilities.Options{}, token: token, log: nil}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /capabilities", s.auth(s.capabilities))
	mux.HandleFunc("POST /run", s.auth(s.handleRunNoLog))
	return httptest.NewServer(mux)
}

func TestAuthAndValidation(t *testing.T) {
	ts := newTestServer("secret")
	defer ts.Close()
	resp, _ := http.Get(ts.URL + "/capabilities")
	if resp.StatusCode != 401 {
		t.Fatalf("want 401, got %d", resp.StatusCode)
	}
	req, _ := http.NewRequest("GET", ts.URL+"/capabilities", nil)
	req.Header.Set("X-PX-Lab-Token", "secret")
	resp, _ = http.DefaultClient.Do(req)
	var caps struct{ Items []map[string]any }
	_ = json.NewDecoder(resp.Body).Decode(&caps)
	if resp.StatusCode != 200 || len(caps.Items) == 0 {
		t.Fatalf("caps %d %v", resp.StatusCode, caps)
	}
	req, _ = http.NewRequest("POST", ts.URL+"/run", strings.NewReader(`{"kind":"netsim","params":{"protocol":"h9"}}`))
	req.Header.Set("X-PX-Lab-Token", "secret")
	resp, _ = http.DefaultClient.Do(req)
	if resp.StatusCode != 400 || resp.Header.Get("Content-Type") != "application/x-ndjson" {
		t.Fatalf("status %d %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	sc := bufio.NewScanner(resp.Body)
	sc.Scan()
	var line map[string]any
	_ = json.Unmarshal(sc.Bytes(), &line)
	if line["type"] != "error" || line["code"] != "invalid_input" {
		t.Fatalf("line %v", line)
	}
}
