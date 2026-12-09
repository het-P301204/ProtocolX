// Package capabilities probes what the laboratory host can actually do. Every
// result describes the check that was performed; nothing is assumed.
package capabilities

import (
	"os"
	"time"

	"protocolx/internal/model"
)

// IDs reported by Probe.
const (
	NetNS     = "netns"
	Netem     = "netem"
	Pcap      = "pcap"
	UDP       = "udp"
	LabWorker = "lab_worker"
	TCPCC     = "tcp_cc"
	Binaries  = "lab_binaries"
)

var names = map[string]string{
	NetNS: "Network namespaces", Netem: "Traffic control (tc netem)", Pcap: "Packet capture (tcpdump)",
	UDP: "UDP connectivity", LabWorker: "Laboratory worker", TCPCC: "TCP congestion control selection",
	Binaries: "Lab client and test server binaries",
}

func capability(id string, st model.CapabilityStatus, detail, req string, now time.Time) model.Capability {
	return model.Capability{ID: id, Name: names[id], Status: st, Detail: detail, Requirement: req, CheckedAt: now}
}

// Options configures the probe.
type Options struct {
	CLIBin        string
	TestServerBin string
}

func binariesCap(o Options, now time.Time) model.Capability {
	missing := ""
	for _, b := range []string{o.CLIBin, o.TestServerBin} {
		if b == "" {
			missing += " (path not configured)"
			continue
		}
		if st, err := os.Stat(b); err != nil || st.IsDir() || st.Mode()&0o111 == 0 {
			missing += " " + b
		}
	}
	if missing != "" {
		return capability(Binaries, model.CapUnavailable, "missing or not executable:"+missing,
			"Set PX_CLI_BIN and PX_TESTSERVER_BIN to the protocolx and protocolx-testserver binaries (the lab image does this).", now)
	}
	return capability(Binaries, model.CapAvailable, "found "+o.CLIBin+" and "+o.TestServerBin, "", now)
}
