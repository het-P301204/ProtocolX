package capabilities

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"protocolx/internal/lab/netns"
)

func TestProbeReportsHonestly(t *testing.T) {
	caps := Probe(context.Background(), netns.NewOSExecutor(), Options{})
	ids := map[string]bool{}
	for _, c := range caps {
		ids[c.ID] = true
		if c.Detail == "" || c.Name == "" || c.CheckedAt.IsZero() {
			t.Errorf("%s lacks detail/name/time", c.ID)
		}
		if runtime.GOOS != "linux" && (c.ID == NetNS || c.ID == Netem || c.ID == Pcap) && (c.Status != "unavailable" || c.Requirement == "") {
			t.Errorf("%s must be unavailable with a requirement on %s", c.ID, runtime.GOOS)
		}
	}
	for _, id := range []string{NetNS, Netem, Pcap, UDP, LabWorker, TCPCC, Binaries} {
		if !ids[id] {
			t.Errorf("missing %s", id)
		}
	}
}

func TestBinariesCap(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	_ = os.WriteFile(a, []byte("x"), 0o755)
	_ = os.WriteFile(b, []byte("x"), 0o644)
	if c := binariesCap(Options{CLIBin: a, TestServerBin: b}, nowT()); c.Status != "unavailable" {
		t.Fatal("non-executable accepted")
	}
	_ = os.Chmod(b, 0o755)
	if c := binariesCap(Options{CLIBin: a, TestServerBin: b}, nowT()); c.Status != "available" {
		t.Fatal(c.Detail)
	}
}
