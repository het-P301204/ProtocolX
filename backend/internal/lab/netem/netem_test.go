package netem

import (
	"reflect"
	"strings"
	"testing"

	"protocolx/internal/model"
)

func ip(v int) *int { return &v }

func TestNetemArgsGolden(t *testing.T) {
	im := model.Impairment{DelayMs: 25, JitterMs: 8, LossPct: 0.5, DuplicatePct: 1, ReorderPct: 2.5,
		RateKbitDown: ip(20000), RateKbitUp: ip(5000), QueueLimitPackets: ip(100)}
	down, err := NetemArgs("px-r-c", im, Downlink)
	if err != nil {
		t.Fatal(err)
	}
	wantDown := []string{"qdisc", "replace", "dev", "px-r-c", "root", "netem", "limit", "100",
		"delay", "25ms", "8ms", "loss", "random", "0.5%", "duplicate", "1%", "reorder", "2.5%", "50%", "rate", "20000kbit"}
	if !reflect.DeepEqual(down, wantDown) {
		t.Fatalf("downlink argv\n got %q\nwant %q", down, wantDown)
	}
	up, _ := NetemArgs("px-r-s", im, Uplink)
	if up[len(up)-1] != "5000kbit" {
		t.Fatalf("uplink should use RateKbitUp: %q", up)
	}
}

func TestNetemArgsMinimal(t *testing.T) {
	got, err := NetemArgs("px-r-c", model.Impairment{}, Downlink)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"qdisc", "replace", "dev", "px-r-c", "root", "netem"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q", got)
	}
	got, _ = NetemArgs("px-r-c", model.Impairment{DelayMs: 0.5}, Downlink)
	if strings.Join(got[6:], " ") != "delay 0.5ms" {
		t.Fatalf("fractional delay: %q", got)
	}
}

func TestRefusesNonLabDevices(t *testing.T) {
	for _, dev := range []string{"eth0", "lo", "px-", "px-r-c; rm -rf /", "px-UPPER", "wlan0", "px-aaaaaaaaaaaa"} {
		if _, err := NetemArgs(dev, model.Impairment{}, Downlink); err == nil {
			t.Errorf("accepted %q", dev)
		}
		if _, err := ClearArgs(dev); err == nil {
			t.Errorf("clear accepted %q", dev)
		}
	}
}

const sampleShow = `[{"kind":"netem","handle":"8001:","root":true,"refcnt":2,"options":{"limit":100,
"delay":{"delay":0.025,"jitter":0.008,"correlation":0},"loss-random":{"loss":0.005,"correlation":0},
"duplicate":{"duplicate":0.01,"correlation":0},"reorder":{"reorder":0.025,"correlation":0.5},
"rate":{"rate":2500000,"packetoverhead":0,"cellsize":0,"celloverhead":0},"ecn":false,"gap":0}}]`

const sampleStats = `[{"kind":"netem","handle":"8001:","root":true,"options":{"limit":1000},"bytes":123456,"packets":321,"drops":7,"overlimits":0,"requeues":2,"backlog":0,"qlen":0}]`

func TestParseAndVerify(t *testing.T) {
	a, err := ParseShow([]byte(sampleShow))
	if err != nil {
		t.Fatal(err)
	}
	if a.DelayMs != 25 || a.JitterMs != 8 || a.LossPct != 0.5 || a.ReorderPct != 2.5 || *a.RateKbit != 20000 || *a.Limit != 100 {
		t.Fatalf("parsed %+v", a)
	}
	want := model.Impairment{DelayMs: 25, JitterMs: 8, LossPct: 0.5, DuplicatePct: 1, ReorderPct: 2.5,
		RateKbitDown: ip(20000), QueueLimitPackets: ip(100)}
	if bad := Verify(want, Downlink, a); len(bad) != 0 {
		t.Fatalf("unexpected mismatches: %v", bad)
	}
	want.LossPct = 3
	if bad := Verify(want, Downlink, a); len(bad) != 1 || !strings.Contains(bad[0], "lossPct") {
		t.Fatalf("expected loss mismatch, got %v", bad)
	}
	if bad := Verify(model.Impairment{DelayMs: 10}, Downlink, Applied{Kind: "noqueue"}); len(bad) != 1 {
		t.Fatalf("expected kind mismatch")
	}
	if !strings.Contains(Describe(a), "rate 20000kbit") {
		t.Fatal(Describe(a))
	}
}

func TestParseStats(t *testing.T) {
	s, err := ParseStats([]byte(sampleStats))
	if err != nil {
		t.Fatal(err)
	}
	if s.Packets != 321 || s.Drops != 7 || s.Requeues != 2 || s.Bytes != 123456 {
		t.Fatalf("%+v", s)
	}
	if _, err := ParseStats([]byte("not json")); err == nil {
		t.Fatal("expected error")
	}
	if _, err := ParseShow([]byte("[]")); err == nil {
		t.Fatal("expected error for empty")
	}
}
