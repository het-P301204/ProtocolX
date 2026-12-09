package runner

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"protocolx/internal/lab/netns"
	"protocolx/internal/lab/spec"
	"protocolx/internal/model"
)

type fakeExec struct {
	mu       sync.Mutex
	cmds     []string
	statsN   int
	failOn   string
	sysctlCC string
}

func (f *fakeExec) Run(ctx context.Context, c netns.Cmd) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	s := c.String()
	f.cmds = append(f.cmds, s)
	if f.failOn != "" && strings.Contains(s, f.failOn) {
		return []byte("fail"), fmt.Errorf("exit 1")
	}
	switch {
	case s == "ip netns list":
		return nil, nil
	case strings.Contains(s, "@tc -s -j qdisc show"):
		f.statsN++
		return []byte(fmt.Sprintf(`[{"kind":"netem","root":true,"options":{},"packets":%d,"drops":%d,"bytes":1}]`, 100*f.statsN, 3*f.statsN)), nil
	case strings.Contains(s, "@tc -j qdisc show"):
		return []byte(`[{"kind":"netem","root":true,"options":{"limit":1000,"delay":{"delay":0.025,"jitter":0},"loss-random":{"loss":0.01}}}]`), nil
	case strings.Contains(s, "@nstat"):
		return []byte(fmt.Sprintf(`{"kernel":{"TcpRetransSegs":%d}}`, 5*len(f.cmds))), nil
	case strings.Contains(s, "@sysctl -n net.ipv4.tcp_available_congestion_control"):
		return []byte("reno cubic bbr\n"), nil
	case strings.Contains(s, "@sysctl -n net.ipv4.tcp_congestion_control"):
		return []byte(f.sysctlCC + "\n"), nil
	case strings.Contains(s, "@ss -tin"):
		return []byte("ESTAB 0 0 10.77.2.2:8443 10.77.1.2:5000\n\t cubic rtt:50.5/2 mss:1448 cwnd:20 unacked:4 bytes_acked:" + fmt.Sprint(100000*len(f.cmds)) + " retrans:0/2\n"), nil
	}
	return nil, nil
}

func (f *fakeExec) joined() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return strings.Join(f.cmds, "\n")
}

type fakeProc struct {
	r       io.Reader
	w       *io.PipeWriter
	stop    chan struct{}
	once    sync.Once
	stderr  string
	waitErr error
}

func (p *fakeProc) Stdout() io.Reader { return p.r }
func (p *fakeProc) Stderr() string    { return p.stderr }
func (p *fakeProc) Wait() error       { <-p.stop; return p.waitErr }
func (p *fakeProc) Interrupt()        { p.once.Do(func() { close(p.stop); p.w.Close() }) }

type fakeStarter struct {
	mu          sync.Mutex
	servers     []*fakeProc
	cliLines    func(args []string) []string
	clientCalls [][]string
}

func (f *fakeStarter) Start(ctx context.Context, c netns.Cmd) (Proc, error) {
	pr, pw := io.Pipe()
	p := &fakeProc{r: pr, w: pw, stop: make(chan struct{})}
	bin := c.Args[3]
	args := c.Args[4:]
	f.mu.Lock()
	defer f.mu.Unlock()
	if strings.HasSuffix(bin, "protocolx-testserver") {
		f.servers = append(f.servers, p)
		go func() { fmt.Fprintln(pw, "listening on 10.77.2.2:8443") }()
		return p, nil
	}
	f.clientCalls = append(f.clientCalls, args)
	lines := f.cliLines(args)
	go func() {
		for _, l := range lines {
			fmt.Fprintln(pw, l)
		}
		p.Interrupt()
	}()
	return p, nil
}

func sampleLine(i int, proto, neg string, ok bool, total float64) string {
	b, _ := json.Marshal(map[string]any{"type": "sample", "i": i, "t": float64(i) * 10, "protocol": proto, "negotiated": neg,
		"ok": ok, "connectMs": 50.0, "tlsMs": 51.0, "ttfbMs": total - 1, "totalMs": total, "bytes": 1000, "reused": false})
	return string(b)
}

func argVal(args []string, k string) string {
	for i := range args {
		if args[i] == k && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

func newTestRunner(t *testing.T, ex *fakeExec, st *fakeStarter) *Runner {
	dir := t.TempDir()
	return New(Config{CLIBin: "/opt/px/protocolx", TestServerBin: "/opt/px/protocolx-testserver", CertDir: dir + "/certs",
		DataDir: dir, Exec: ex, Starter: st, Tools: map[string]string{}, SkipCapture: true})
}

type collector struct {
	mu  sync.Mutex
	evs []map[string]any
}

func (c *collector) emit(v map[string]any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	b, _ := json.Marshal(v) // must be serialisable
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	c.evs = append(c.evs, m)
}

func (c *collector) result(t *testing.T) map[string]any {
	for _, e := range c.evs {
		if e["type"] == "result" {
			return e["result"].(map[string]any)
		}
	}
	t.Fatalf("no result in %v", c.evs)
	return nil
}

func TestNetSimEndToEnd(t *testing.T) {
	ex := &fakeExec{}
	st := &fakeStarter{cliLines: func(args []string) []string {
		var out []string
		for i := 0; i < 20; i++ {
			out = append(out, sampleLine(i, "h2", "HTTP/2.0", i != 7, 100+float64(i)))
		}
		return append(out, "not json", `{"type":"summary","result":{}}`)
	}}
	r := newTestRunner(t, ex, st)
	req := spec.NetSimRequest{Protocol: spec.H2, ProfileID: "high-loss", Impairment: model.Impairment{DelayMs: 25, LossPct: 1},
		Workload: model.Workload{Requests: 20, Concurrency: 2, PayloadBytes: 1000, Warmup: 1, DurationSec: 30}}
	params, _ := json.Marshal(req)
	c := &collector{}
	if err := r.Run(context.Background(), Request{Kind: KindNetSim, Params: params}, c.emit); err != nil {
		t.Fatal(err)
	}
	res := c.result(t)
	obs := res["observed"].(map[string]any)
	if obs["completed"].(float64) != 19 || obs["failed"].(float64) != 1 {
		t.Fatalf("observed %v", obs)
	}
	if res["applied"].(map[string]any)["verified"] != true {
		t.Fatalf("applied %v", res["applied"])
	}
	if obs["packetsSent"].(float64) != 400 || obs["packetsLost"].(float64) != 12 {
		t.Fatalf("qdisc deltas %v %v", obs["packetsSent"], obs["packetsLost"])
	}
	if obs["retransmissions"] == nil {
		t.Fatal("tcp retransmissions should come from nstat")
	}
	if res["rttTargetMs"].(float64) != 50 {
		t.Fatal("rtt target")
	}
	cmds := ex.joined()
	for _, want := range []string{"netns add px-cli", "@tc qdisc replace dev px-r-c root netem limit", "@tc qdisc replace dev px-r-s root netem",
		"ip netns del px-srv"} {
		if !strings.Contains(cmds, want) && !strings.Contains(cmds, strings.Replace(want, " limit", "", 1)) {
			t.Fatalf("missing %q in\n%s", want, cmds)
		}
	}
	if strings.LastIndex(cmds, "netns del px-srv") < strings.LastIndex(cmds, "@nstat") {
		t.Fatal("teardown must follow measurement")
	}
	if len(st.servers) != 1 {
		t.Fatal("server not started")
	}
	select {
	case <-st.servers[0].stop:
	default:
		t.Fatal("server not stopped")
	}
	args := st.clientCalls[0]
	if args[0] != "bench" || argVal(args, "--protocol") != "h2" || argVal(args, "--server-name") != "lab.protocolx.test" || args[len(args)-1] != "--jsonl" {
		t.Fatalf("client args %v", args)
	}
	steps := map[float64]bool{}
	for _, e := range c.evs {
		if e["type"] == "log" && e["step"] != nil {
			steps[e["step"].(float64)] = true
		}
	}
	for i := 1; i <= 14; i++ {
		if !steps[float64(i)] {
			t.Errorf("workflow step %d not reported", i)
		}
	}
}

func TestRunRejectsInvalidAndBusy(t *testing.T) {
	r := newTestRunner(t, &fakeExec{}, &fakeStarter{cliLines: func([]string) []string { return nil }})
	c := &collector{}
	if err := r.Run(context.Background(), Request{Kind: KindNetSim, Params: json.RawMessage(`{"protocol":"h9"}`)}, c.emit); err == nil {
		t.Fatal("invalid accepted")
	}
	if err := r.Run(context.Background(), Request{Kind: KindNetSim, Params: json.RawMessage(`{"protocol":"h2","cmd":"x"}`)}, c.emit); err == nil {
		t.Fatal("unknown field accepted")
	}
	if err := r.Run(context.Background(), Request{Kind: "shell"}, c.emit); err == nil {
		t.Fatal("unknown kind accepted")
	}
	r.mu.Lock()
	err := r.Run(context.Background(), Request{Kind: KindNetSim}, c.emit)
	r.mu.Unlock()
	if err != spec.ErrBusy {
		t.Fatalf("want busy, got %v", err)
	}
}

func TestSetupFailureTearsDown(t *testing.T) {
	ex := &fakeExec{failOn: "@tc qdisc replace"}
	r := newTestRunner(t, ex, &fakeStarter{cliLines: func([]string) []string { return nil }})
	params, _ := json.Marshal(spec.NetSimRequest{Protocol: spec.H3, Impairment: model.Impairment{DelayMs: 10},
		Workload: model.Workload{Requests: 1, Concurrency: 1, DurationSec: 5}})
	err := r.Run(context.Background(), Request{Kind: KindNetSim, Params: params}, (&collector{}).emit)
	if err == nil || !strings.Contains(err.Error(), "apply netem") {
		t.Fatalf("got %v", err)
	}
	if !strings.HasSuffix(ex.joined(), "ip netns del px-srv") {
		t.Fatalf("not torn down:\n%s", ex.joined())
	}
}

func TestBenchAlternatesAndCountsFallback(t *testing.T) {
	ex := &fakeExec{}
	st := &fakeStarter{cliLines: func(args []string) []string {
		proto := argVal(args, "--protocol")
		n := 0
		fmt.Sscan(argVal(args, "--requests"), &n)
		neg := map[string]string{"h1": "HTTP/1.1", "h2": "HTTP/2.0", "h3": "HTTP/3.0"}[proto]
		var out []string
		for i := 0; i < n; i++ {
			nn := neg
			if proto == "h3" && i == 0 {
				nn = "HTTP/2.0" // a fallback must be counted, not relabelled
			}
			out = append(out, sampleLine(i, proto, nn, true, 20))
		}
		return out
	}}
	r := newTestRunner(t, ex, st)
	params, _ := json.Marshal(spec.BenchRequest{Protocols: []spec.Protocol{spec.H1, spec.H3}, Iterations: 25, Concurrency: 1, Warmup: 2, PayloadBytes: 1000, Order: "alternate"})
	c := &collector{}
	if err := r.Run(context.Background(), Request{Kind: KindBench, Params: params}, c.emit); err != nil {
		t.Fatal(err)
	}
	order := []string{}
	for _, a := range st.clientCalls {
		order = append(order, argVal(a, "--protocol"))
	}
	if strings.Join(order, ",") != "h1,h3,h1,h3,h1,h3" {
		t.Fatalf("order %v", order)
	}
	if argVal(st.clientCalls[0], "--warmup") != "2" || argVal(st.clientCalls[2], "--warmup") != "0" {
		t.Fatal("warm-up only on first batch per protocol")
	}
	protos := c.result(t)["protocols"].([]any)
	h3 := protos[1].(map[string]any)
	if h3["samples"].(float64) != 25 || h3["fallbackCount"].(float64) != 3 || h3["negotiated"] != "HTTP/3.0" {
		t.Fatalf("h3 %v", h3)
	}
	if h3["throughputBps"] == nil || h3["total"].(map[string]any)["p95"] == nil {
		t.Fatal("stats missing")
	}
}

func TestCongestionTCPVerifiesAlgorithm(t *testing.T) {
	ex := &fakeExec{sysctlCC: "bbr"}
	st := &fakeStarter{cliLines: func(args []string) []string {
		time.Sleep(1200 * time.Millisecond) // allow the ss sampler to tick
		return []string{sampleLine(0, "h2", "HTTP/2.0", true, 500)}
	}}
	r := newTestRunner(t, ex, st)
	params, _ := json.Marshal(spec.CongestionRequest{Protocol: "tcp", Algorithm: "bbr", DurationSec: 5})
	c := &collector{}
	if err := r.Run(context.Background(), Request{Kind: KindCongestion, Params: params}, c.emit); err != nil {
		t.Fatal(err)
	}
	res := c.result(t)
	if res["algorithm"] != "bbr" || res["algorithmVerified"] != true {
		t.Fatalf("%v %v", res["algorithm"], res["algorithmVerified"])
	}
	if !strings.Contains(ex.joined(), "netns exec px-srv @unshare --mount --mount-proc @sysctl -w net.ipv4.tcp_congestion_control=bbr") {
		t.Fatal("algorithm not set in server namespace")
	}
	series := res["series"].([]any)
	if len(series) == 0 || series[0].(map[string]any)["cwndBytes"].(float64) != 20*1448 {
		t.Fatalf("series %v", series)
	}
	// Unavailable algorithm must not be reported as verified.
	ex2 := &fakeExec{sysctlCC: "cubic"}
	r2 := newTestRunner(t, ex2, &fakeStarter{cliLines: func([]string) []string { return nil }})
	params, _ = json.Marshal(spec.CongestionRequest{Protocol: "quic", Algorithm: "bbr", DurationSec: 2})
	c2 := &collector{}
	if err := r2.Run(context.Background(), Request{Kind: KindCongestion, Params: params}, c2.emit); err != nil {
		t.Fatal(err)
	}
	if c2.result(t)["algorithmVerified"] != false {
		t.Fatal("quic bbr must not be verified")
	}
}

func TestMigrationTakesPathADownAndRestores(t *testing.T) {
	ex := &fakeExec{}
	st := &fakeStarter{cliLines: func(args []string) []string {
		time.Sleep(300 * time.Millisecond)
		if argVal(args, "--mode") == "tcp" {
			return []string{`{"type":"result","result":{"survived":false,"reconnectMs":120.5,"note":"new TCP connection required"}}`}
		}
		return []string{`{"type":"event","event":{"id":"e1","type":"path_challenge"}}`,
			`{"type":"result","result":{"supported":true,"migrated":true,"newConnection":false,"interruptionMs":12.3,"bytesBefore":1,"bytesAfter":2,"pathValidated":true,"events":[],"notes":[]}}`}
	}}
	r := newTestRunner(t, ex, st)
	params, _ := json.Marshal(spec.MigrationRequest{Transfer: "bulk", PathSwitchAfterMs: 100, CompareTCP: true})
	c := &collector{}
	if err := r.Run(context.Background(), Request{Kind: KindMigration, Params: params}, c.emit); err != nil {
		t.Fatal(err)
	}
	res := c.result(t)
	if res["migrated"] != true || res["linkDownAtMs"] == nil || res["pathA"] == nil {
		t.Fatalf("%v", res)
	}
	if res["tcpComparison"].(map[string]any)["reconnectMs"].(float64) != 120.5 {
		t.Fatal("tcp comparison missing")
	}
	cmds := ex.joined()
	if strings.Count(cmds, "ip -n px-cli link set px-c down") != 2 || strings.Count(cmds, "ip -n px-cli link set px-c up") < 2 {
		t.Fatalf("path toggling wrong:\n%s", cmds)
	}
	if !strings.Contains(cmds, "rule add from 10.77.3.2 table 102") {
		t.Fatal("path B not built")
	}
	if argVal(st.clientCalls[0], "--local-b") != "10.77.3.2" || argVal(st.clientCalls[0], "--switch-after-ms") != "100" {
		t.Fatalf("migrate args %v", st.clientCalls[0])
	}
}

func TestStats(t *testing.T) {
	s := computeStats([]float64{1, 2, 3, 4})
	if *s.Median != 2.5 || s.P90 != nil || *s.Min != 1 || *s.Max != 4 {
		t.Fatalf("%+v", s)
	}
	if computeStats(nil).Mean != nil {
		t.Fatal("empty stats must be null")
	}
	v := make([]float64, 100)
	for i := range v {
		v[i] = float64(i + 1)
	}
	s = computeStats(v)
	if s.P99 == nil || *s.P50 != 50.5 {
		t.Fatalf("%+v", s)
	}
	if *meanAbsDelta([]float64{10, 12, 9}) != 2.5 || meanAbsDelta([]float64{1}) != nil {
		t.Fatal("jitter")
	}
}

func TestParsers(t *testing.T) {
	q := "\x1e{\"time\":1.5,\"name\":\"recovery:metrics_updated\",\"data\":{\"smoothed_rtt\":50.2,\"congestion_window\":14720,\"bytes_in_flight\":1200}}\n" +
		"\x1e{\"time\":2,\"name\":\"recovery:packet_lost\",\"data\":{}}\n\x1e{bad"
	m, lost := parseQlog([]byte(q))
	if len(m) != 1 || *m[0].CwndBytes != 14720 || lost != 1 {
		t.Fatalf("%v %d", m, lost)
	}
	ss := parseSS([]byte("State Recv-Q\nESTAB 0 0 a b\n\t bbr rtt:12.5/3 mss:1448 cwnd:30 retrans:1/9 bytes_acked:5000\n"))
	if len(ss) != 1 || ss[0].Algorithm != "bbr" || *ss[0].RTTMs != 12.5 || ss[0].RetransTot != 9 || ss[0].BytesAcked != 5000 {
		t.Fatalf("%+v", ss)
	}
	if parseNstat([]byte(`{"kernel":{"TcpRetransSegs":4}}`))["TcpRetransSegs"] != 4 || parseNstat([]byte("x")) != nil {
		t.Fatal("nstat")
	}
}
