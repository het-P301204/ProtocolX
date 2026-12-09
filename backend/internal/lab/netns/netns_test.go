package netns

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type fakeExec struct {
	cmds   []string
	failOn string
	list   string
}

func (f *fakeExec) Run(ctx context.Context, c Cmd) ([]byte, error) {
	s := c.String()
	f.cmds = append(f.cmds, s)
	if s == "ip netns list" {
		return []byte(f.list), nil
	}
	if f.failOn != "" && strings.Contains(s, f.failOn) {
		return []byte("boom"), errors.New("exit 1")
	}
	return nil, nil
}

func TestSetupCmdsStayInLabNamespaces(t *testing.T) {
	for _, c := range SetupCmds(Topology{PathB: true}) {
		if c.Tool != "ip" {
			t.Fatalf("unexpected tool %s", c.Tool)
		}
		a := c.Args
		// Every link/addr/route/rule command must carry -n <px-ns>; namespace
		// management commands must name a px- namespace.
		switch {
		case a[0] == "-n":
			if !ValidNamespace(a[1]) {
				t.Fatalf("command outside lab ns: %s", c)
			}
			if a[2] == "link" && a[3] == "add" && (a[len(a)-2] != "netns" || !ValidNamespace(a[len(a)-1])) {
				t.Fatalf("veth peer must be placed in a lab ns: %s", c)
			}
		case a[0] == "netns" && (a[1] == "add" || a[1] == "exec"):
			if !ValidNamespace(a[2]) {
				t.Fatalf("bad ns: %s", c)
			}
		default:
			t.Fatalf("unexpected command shape: %s", c)
		}
	}
}

func TestSetupIncludesPathBOnlyWhenAsked(t *testing.T) {
	join := func(cs []Cmd) string {
		var b strings.Builder
		for _, c := range cs {
			b.WriteString(c.String() + "\n")
		}
		return b.String()
	}
	a, b := join(SetupCmds(Topology{})), join(SetupCmds(Topology{PathB: true}))
	if strings.Contains(a, IfClientB) || !strings.Contains(b, IfClientB) {
		t.Fatal("path B toggling wrong")
	}
	if !strings.Contains(b, "rule add from 10.77.3.2 table 102") {
		t.Fatal("missing policy rule for path B")
	}
	if !strings.Contains(a, "netns exec px-rtr @unshare --mount --mount-proc @sysctl -w net.ipv4.ip_forward=1") {
		t.Fatal("forwarding must be enabled inside px-rtr only")
	}
}

func TestManagerSetupRollsBackOnFailure(t *testing.T) {
	f := &fakeExec{failOn: "addr add 10.77.2.2", list: "px-old (id: 1)\nother\n"}
	m := &Manager{Exec: f}
	if err := m.Setup(context.Background(), Topology{}); err == nil {
		t.Fatal("expected error")
	}
	all := strings.Join(f.cmds, "\n")
	if !strings.Contains(all, "ip netns del px-old") {
		t.Fatal("stale namespace not swept")
	}
	if strings.Contains(all, "netns del other") {
		t.Fatal("non-lab namespace touched")
	}
	if !strings.HasSuffix(all, "ip netns del px-srv") {
		t.Fatalf("teardown not run last:\n%s", all)
	}
}

func TestValidators(t *testing.T) {
	if _, err := SysctlCmd("px-rtr", "kernel.panic", "1"); err == nil {
		t.Fatal("non-net sysctl accepted")
	}
	if _, err := SysctlCmd("px-rtr", "net.ipv4.tcp_congestion_control", "bbr; reboot"); err == nil {
		t.Fatal("injection accepted")
	}
	if _, err := ExecCmd("px-cli", "protocolx"); err == nil {
		t.Fatal("relative binary accepted")
	}
	if _, err := ExecCmd("default", "/bin/true"); err == nil {
		t.Fatal("non-lab ns accepted")
	}
	if _, err := LinkCmd("px-cli", "eth0", false); err == nil {
		t.Fatal("host interface accepted")
	}
	if got := ParseNetnsList("px-cli (id: 0)\npx-srv\nfoo\n\n"); len(got) != 2 {
		t.Fatalf("parse: %v", got)
	}
}

func TestResolve(t *testing.T) {
	tools := map[string]string{"ip": "/usr/sbin/ip", "tc": "/usr/sbin/tc"}
	c, _ := TCCmd("px-rtr", []string{"qdisc", "show"})
	bin, args, err := Resolve(tools, c)
	if err != nil || bin != "/usr/sbin/ip" || args[3] != "/usr/sbin/tc" {
		t.Fatalf("%s %v %v", bin, args, err)
	}
	if _, _, err := Resolve(tools, Cmd{Tool: "sh"}); err == nil {
		t.Fatal("unknown tool accepted")
	}
	if _, _, err := Resolve(tools, Cmd{Tool: "ip", Args: []string{"@bash"}}); err == nil {
		t.Fatal("unknown @tool accepted")
	}
}
