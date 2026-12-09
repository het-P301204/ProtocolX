//go:build !linux

package capabilities

import (
	"context"
	"runtime"
	"time"

	"protocolx/internal/lab/netns"
	"protocolx/internal/model"
)

const linuxReq = "Run the lab worker on Linux (native, a Linux VM, or the Docker 'lab' profile on a Linux host). See docs/LAB.md."

// Probe on non-Linux hosts reports every kernel-dependent feature unavailable.
func Probe(ctx context.Context, ex netns.Executor, o Options) []model.Capability {
	now := time.Now().UTC()
	why := "host OS is " + runtime.GOOS + "; Linux network namespaces, tc netem and lab packet capture are kernel features that are not available here"
	return []model.Capability{
		capability(LabWorker, model.CapDegraded, "worker process is running but cannot build the laboratory on "+runtime.GOOS, linuxReq, now),
		capability(NetNS, model.CapUnavailable, why, linuxReq, now),
		capability(Netem, model.CapUnavailable, why, linuxReq, now),
		capability(Pcap, model.CapUnavailable, why, linuxReq, now),
		capability(UDP, model.CapUnknown, "not probed: lab UDP path requires namespaces", linuxReq, now),
		capability(TCPCC, model.CapUnavailable, why, linuxReq, now),
		binariesCap(o, now),
	}
}
