//go:build linux

package capabilities

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"protocolx/internal/lab/netns"
	"protocolx/internal/model"
)

const probeNS = "px-probe"

// Probe performs real, reversible checks inside a throw-away px-probe namespace.
func Probe(ctx context.Context, ex netns.Executor, o Options) []model.Capability {
	now := time.Now().UTC()
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	out := []model.Capability{capability(LabWorker, model.CapAvailable, "worker is running on linux", "", now)}

	run := func(args ...string) (string, error) {
		b, err := ex.Run(ctx, netns.Cmd{Tool: "ip", Args: args})
		return strings.TrimSpace(string(b)), err
	}
	_, _ = run("netns", "del", probeNS)
	nsOK := false
	if msg, err := run("netns", "add", probeNS); err != nil {
		out = append(out, capability(NetNS, model.CapUnavailable, fmt.Sprintf("`ip netns add` failed: %v %s", err, msg),
			"Grant the lab worker NET_ADMIN and SYS_ADMIN, and ensure iproute2 is installed.", now))
	} else {
		nsOK = true
		defer func() { _, _ = run("netns", "del", probeNS) }()
		out = append(out, capability(NetNS, model.CapAvailable, "created and removed a test namespace", "", now))
	}

	if !nsOK {
		out = append(out, capability(Netem, model.CapUnknown, "not probed: namespaces unavailable", "Network namespaces are required first.", now))
	} else {
		_, _ = run("-n", probeNS, "link", "set", "lo", "up")
		if msg, err := run("netns", "exec", probeNS, "@tc", "qdisc", "add", "dev", "lo", "root", "netem", "delay", "1ms"); err != nil {
			out = append(out, capability(Netem, model.CapUnavailable, fmt.Sprintf("adding a netem qdisc failed: %v %s", err, msg),
				"Load the sch_netem kernel module on the host (`modprobe sch_netem`); Docker Desktop/WSL2 kernels may not ship it. See docs/LAB.md.", now))
		} else {
			out = append(out, capability(Netem, model.CapAvailable, "applied a 1 ms netem qdisc inside the probe namespace", "", now))
		}
	}

	switch {
	case !hasTool(ex, "tcpdump"):
		out = append(out, capability(Pcap, model.CapUnavailable, "tcpdump not found in /usr/sbin, /sbin, /usr/bin or /bin", "Install tcpdump in the lab image.", now))
	case !hasCap(13): // CAP_NET_RAW
		out = append(out, capability(Pcap, model.CapUnavailable, "tcpdump present but CAP_NET_RAW is not in the effective set", "Add NET_RAW to the lab worker's cap_add.", now))
	default:
		out = append(out, capability(Pcap, model.CapAvailable, "tcpdump present and CAP_NET_RAW effective; captures are limited to px-* veths", "", now))
	}

	out = append(out, udpProbe(now))

	if b, err := os.ReadFile("/proc/sys/net/ipv4/tcp_available_congestion_control"); err != nil {
		out = append(out, capability(TCPCC, model.CapUnknown, "cannot read tcp_available_congestion_control: "+err.Error(), "", now))
	} else {
		algs := strings.Fields(string(b))
		st := model.CapAvailable
		if len(algs) == 0 {
			st = model.CapUnavailable
		}
		out = append(out, capability(TCPCC, st, "available algorithms: "+strings.Join(algs, ", "),
			"Load tcp_bbr on the host to compare BBR (`modprobe tcp_bbr`).", now))
	}
	return append(out, binariesCap(o, now))
}

func hasTool(ex netns.Executor, t string) bool {
	if oe, ok := ex.(*netns.OSExecutor); ok {
		_, ok := oe.Tools[t]
		return ok
	}
	_, ok := netns.ResolveTools()[t]
	return ok
}

// hasCap reports whether capability bit n is in this process's effective set.
func hasCap(n uint) bool {
	f, err := os.Open("/proc/self/status")
	if err != nil {
		return false
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if v, ok := strings.CutPrefix(sc.Text(), "CapEff:"); ok {
			mask, err := strconv.ParseUint(strings.TrimSpace(v), 16, 64)
			return err == nil && mask&(1<<n) != 0
		}
	}
	return false
}

func udpProbe(now time.Time) model.Capability {
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		return capability(UDP, model.CapUnavailable, "cannot open a UDP socket: "+err.Error(), "", now)
	}
	defer pc.Close()
	_ = pc.SetDeadline(time.Now().Add(time.Second))
	if _, err := pc.WriteTo([]byte("px"), pc.LocalAddr()); err != nil {
		return capability(UDP, model.CapUnavailable, "UDP send failed: "+err.Error(), "", now)
	}
	buf := make([]byte, 8)
	if _, _, err := pc.ReadFrom(buf); err != nil {
		return capability(UDP, model.CapDegraded, "UDP loopback datagram not received: "+err.Error(), "", now)
	}
	return capability(UDP, model.CapAvailable, "UDP datagram round-trip on loopback succeeded (lab QUIC paths are inside namespaces)", "", now)
}
