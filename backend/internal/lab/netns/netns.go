// Package netns builds and tears down the isolated ProtocolX laboratory
// topology using Linux network namespaces and veth pairs:
//
//	px-cli [px-c 10.77.1.2] ── [px-r-c 10.77.1.1] px-rtr [px-r-s 10.77.2.1] ── [px-s 10.77.2.2] px-srv
//	       [px-c2 10.77.3.2] ─ [px-r-c2 10.77.3.1]            (path B, migration lab)
//
// Every veth is created directly inside a lab namespace (`ip -n NS link add …
// peer … netns NS2`), so the host's root namespace and its interfaces are never
// modified. Argument builders are pure and portable; the executor that runs
// them is Linux-only (exec_linux.go).
package netns

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

// Namespace names.
const (
	NSClient = "px-cli"
	NSRouter = "px-rtr"
	NSServer = "px-srv"
)

// Interface names (≤ 15 bytes, all prefixed px-).
const (
	IfClient        = "px-c"
	IfClientB       = "px-c2"
	IfRouterClient  = "px-r-c"
	IfRouterClientB = "px-r-c2"
	IfRouterServer  = "px-r-s"
	IfServer        = "px-s"
)

// Addresses.
const (
	ClientIP   = "10.77.1.2"
	ClientBIP  = "10.77.3.2"
	RouterCIP  = "10.77.1.1"
	RouterCBIP = "10.77.3.1"
	RouterSIP  = "10.77.2.1"
	ServerIP   = "10.77.2.2"
	ServerPort = 8443
	ServerName = "lab.protocolx.test"
)

// ErrUnsupported is returned on hosts without Linux network namespaces.
var ErrUnsupported = errors.New("network namespaces require Linux")

var (
	nsRe   = regexp.MustCompile(`^px-[a-z0-9]{1,10}$`)
	ifRe   = regexp.MustCompile(`^px-[a-z0-9-]{1,11}$`)
	cidrRe = regexp.MustCompile(`^10\.77\.[0-9]{1,3}\.[0-9]{1,3}/24$`)
	ipRe   = regexp.MustCompile(`^10\.77\.[0-9]{1,3}\.[0-9]{1,3}$`)
)

// ValidNamespace reports whether name is a ProtocolX lab namespace.
func ValidNamespace(name string) bool { return nsRe.MatchString(name) }

// ValidInterface reports whether name is a ProtocolX lab interface.
func ValidInterface(name string) bool { return ifRe.MatchString(name) }

// Cmd is one command to execute: an absolute-path-free tool id plus argv.
// Tool is one of "ip", "tc", "sysctl", "tcpdump"; the executor maps it to a
// fixed absolute path.
type Cmd struct {
	Tool string
	Args []string
	// IgnoreErr marks commands whose failure is acceptable (idempotent teardown).
	IgnoreErr bool
}

func (c Cmd) String() string { return c.Tool + " " + strings.Join(c.Args, " ") }

// Executor runs commands. Implementations must not use a shell.
type Executor interface {
	Run(ctx context.Context, c Cmd) ([]byte, error)
}

// Topology describes which optional parts to build.
type Topology struct {
	// PathB adds the second client path used by the migration lab.
	PathB bool
}

func ipCmd(args ...string) Cmd { return Cmd{Tool: "ip", Args: args} }

func veth(nsA, ifA, nsB, ifB string) Cmd {
	return ipCmd("-n", nsA, "link", "add", ifA, "type", "veth", "peer", "name", ifB, "netns", nsB)
}

func addr(ns, cidr, dev string) Cmd { return ipCmd("-n", ns, "addr", "add", cidr, "dev", dev) }
func up(ns, dev string) Cmd         { return ipCmd("-n", ns, "link", "set", dev, "up") }

// SysctlCmd sets a sysctl inside a lab namespace via `ip netns exec`.
//
// Docker mounts /proc/sys read-only in containers that are not privileged,
// and `ip netns exec` remounts /sys but not /proc, so a plain `sysctl -w`
// fails there with "permission denied". unshare(1) gives the write a private
// mount namespace with a fresh procfs, whose /proc/sys is writable. The key is
// limited to net.*, which resolves to the px-* namespace's own value, and the
// procfs goes away when sysctl exits. It needs CAP_SYS_ADMIN, which the worker
// already has for `ip netns add`.
func SysctlCmd(ns, key, value string) (Cmd, error) {
	if !ValidNamespace(ns) {
		return Cmd{}, fmt.Errorf("netns: invalid namespace %q", ns)
	}
	if !regexp.MustCompile(`^net\.[a-z0-9_.]+$`).MatchString(key) || !regexp.MustCompile(`^[a-z0-9]{1,16}$`).MatchString(value) {
		return Cmd{}, fmt.Errorf("netns: refusing sysctl %q=%q", key, value)
	}
	return Cmd{Tool: "ip", Args: []string{"netns", "exec", ns, "@unshare", "--mount", "--mount-proc", "@sysctl", "-w", key + "=" + value}}, nil
}

// SetupCmds returns the ordered commands that build the topology.
func SetupCmds(t Topology) []Cmd {
	cmds := []Cmd{
		ipCmd("netns", "add", NSClient),
		ipCmd("netns", "add", NSRouter),
		ipCmd("netns", "add", NSServer),
		veth(NSClient, IfClient, NSRouter, IfRouterClient),
		veth(NSServer, IfServer, NSRouter, IfRouterServer),
		addr(NSClient, ClientIP+"/24", IfClient),
		addr(NSRouter, RouterCIP+"/24", IfRouterClient),
		addr(NSRouter, RouterSIP+"/24", IfRouterServer),
		addr(NSServer, ServerIP+"/24", IfServer),
	}
	for _, ns := range []string{NSClient, NSRouter, NSServer} {
		cmds = append(cmds, up(ns, "lo"))
	}
	cmds = append(cmds,
		up(NSClient, IfClient), up(NSRouter, IfRouterClient), up(NSRouter, IfRouterServer), up(NSServer, IfServer),
		ipCmd("-n", NSServer, "route", "add", "default", "via", RouterSIP),
	)
	if t.PathB {
		cmds = append(cmds,
			veth(NSClient, IfClientB, NSRouter, IfRouterClientB),
			addr(NSClient, ClientBIP+"/24", IfClientB),
			addr(NSRouter, RouterCBIP+"/24", IfRouterClientB),
			up(NSClient, IfClientB), up(NSRouter, IfRouterClientB),
			// Source-based policy routing so a socket bound to each client
			// address leaves through its own path.
			ipCmd("-n", NSClient, "route", "add", "default", "via", RouterCIP, "dev", IfClient, "table", "101"),
			ipCmd("-n", NSClient, "route", "add", "default", "via", RouterCBIP, "dev", IfClientB, "table", "102"),
			ipCmd("-n", NSClient, "rule", "add", "from", ClientIP, "table", "101"),
			ipCmd("-n", NSClient, "rule", "add", "from", ClientBIP, "table", "102"),
		)
	}
	cmds = append(cmds, ipCmd("-n", NSClient, "route", "add", "default", "via", RouterCIP))
	fwd, _ := SysctlCmd(NSRouter, "net.ipv4.ip_forward", "1")
	rp, _ := SysctlCmd(NSRouter, "net.ipv4.conf.all.rp_filter", "0")
	cmds = append(cmds, fwd, rp)
	return cmds
}

// TeardownCmds deletes the lab namespaces; deleting a namespace destroys the
// veths inside it. Failures are ignored so teardown is idempotent.
func TeardownCmds() []Cmd {
	var cmds []Cmd
	for _, ns := range []string{NSClient, NSRouter, NSServer} {
		cmds = append(cmds, Cmd{Tool: "ip", Args: []string{"netns", "del", ns}, IgnoreErr: true})
	}
	return cmds
}

// LinkCmd sets a lab interface inside a lab namespace up or down (used to
// interrupt path A in the migration lab).
func LinkCmd(ns, dev string, upState bool) (Cmd, error) {
	if !ValidNamespace(ns) || !ValidInterface(dev) {
		return Cmd{}, fmt.Errorf("netns: invalid link target %s/%s", ns, dev)
	}
	state := "down"
	if upState {
		state = "up"
	}
	return ipCmd("-n", ns, "link", "set", dev, state), nil
}

// TCCmd wraps tc arguments so they run inside a namespace: `ip netns exec NS @tc ARGS`.
func TCCmd(ns string, tcArgs []string) (Cmd, error) {
	if !ValidNamespace(ns) {
		return Cmd{}, fmt.Errorf("netns: invalid namespace %q", ns)
	}
	return Cmd{Tool: "ip", Args: append([]string{"netns", "exec", ns, "@tc"}, tcArgs...)}, nil
}

// ExecCmd runs an allow-listed absolute binary inside a namespace.
func ExecCmd(ns, bin string, args ...string) (Cmd, error) {
	if !ValidNamespace(ns) {
		return Cmd{}, fmt.Errorf("netns: invalid namespace %q", ns)
	}
	if !filepath.IsAbs(bin) || strings.ContainsAny(bin, " ;|&$`") {
		return Cmd{}, fmt.Errorf("netns: binary must be an absolute path: %q", bin)
	}
	return Cmd{Tool: "ip", Args: append([]string{"netns", "exec", ns, bin}, args...)}, nil
}

// ParseNetnsList extracts lab namespace names from `ip netns list` output
// (lines like "px-cli (id: 3)").
func ParseNetnsList(out string) []string {
	var names []string
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		if ValidNamespace(f[0]) {
			names = append(names, f[0])
		}
	}
	return names
}

// Manager applies the topology with an Executor.
type Manager struct {
	Exec Executor
	Log  func(msg string)
}

func (m *Manager) logf(format string, a ...any) {
	if m.Log != nil {
		m.Log(fmt.Sprintf(format, a...))
	}
}

func (m *Manager) runAll(ctx context.Context, cmds []Cmd) error {
	for _, c := range cmds {
		out, err := m.Exec.Run(ctx, c)
		if err != nil && !c.IgnoreErr {
			return fmt.Errorf("%s: %w: %s", c, err, strings.TrimSpace(string(out)))
		}
	}
	return nil
}

// Setup sweeps stale namespaces, then builds the topology. On failure it tears
// down whatever was created.
func (m *Manager) Setup(ctx context.Context, t Topology) error {
	if err := m.Sweep(ctx); err != nil {
		return err
	}
	m.logf("creating namespaces %s, %s, %s", NSClient, NSRouter, NSServer)
	if err := m.runAll(ctx, SetupCmds(t)); err != nil {
		m.Teardown(context.WithoutCancel(ctx))
		return err
	}
	return nil
}

// Teardown removes the lab namespaces. Safe to call repeatedly.
func (m *Manager) Teardown(ctx context.Context) {
	m.logf("removing laboratory namespaces")
	_ = m.runAll(ctx, TeardownCmds())
}

// Sweep deletes any px-* namespaces left behind by a crashed run.
func (m *Manager) Sweep(ctx context.Context) error {
	out, err := m.Exec.Run(ctx, ipCmd("netns", "list"))
	if err != nil {
		return fmt.Errorf("list namespaces: %w", err)
	}
	for _, ns := range ParseNetnsList(string(out)) {
		m.logf("removing stale namespace %s", ns)
		_, _ = m.Exec.Run(ctx, Cmd{Tool: "ip", Args: []string{"netns", "del", ns}, IgnoreErr: true})
	}
	return nil
}

// Run executes one command through the manager's executor.
func (m *Manager) Run(ctx context.Context, c Cmd) ([]byte, error) { return m.Exec.Run(ctx, c) }
