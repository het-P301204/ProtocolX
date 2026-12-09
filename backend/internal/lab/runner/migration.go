package runner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"protocolx/internal/lab/netns"
	"protocolx/internal/lab/spec"
	"protocolx/internal/model"
)

// TCPComparison matches MigrationResult.tcpComparison.
type TCPComparison struct {
	Survived    bool     `json:"survived"`
	ReconnectMs *float64 `json:"reconnectMs"`
	Note        string   `json:"note"`
}

// Path descriptions shown in the UI. These are simulated paths, not carrier networks.
var (
	PathADesc = fmt.Sprintf("Network A — Wi-Fi-like (simulated): %s via %s", netns.ClientIP, netns.IfClient)
	PathBDesc = fmt.Sprintf("Network B — cellular-like (simulated): %s via %s", netns.ClientBIP, netns.IfClientB)
)

// restorePathACmds brings path A back after it was taken down; the kernel
// removes routes when a link goes down, so they are re-added (errors such as
// "File exists" are ignored).
func restorePathACmds() []netns.Cmd {
	up, _ := netns.LinkCmd(netns.NSClient, netns.IfClient, true)
	return []netns.Cmd{up,
		{Tool: "ip", Args: []string{"-n", netns.NSClient, "route", "add", "default", "via", netns.RouterCIP}, IgnoreErr: true},
		{Tool: "ip", Args: []string{"-n", netns.NSClient, "route", "add", "default", "via", netns.RouterCIP, "dev", netns.IfClient, "table", "101"}, IgnoreErr: true},
	}
}

// runMigrationPhase runs `protocolx migrate --mode M` while taking path A down
// after pathSwitchAfterMs. It returns the client's result object and the
// measured time at which the link actually went down.
func (s *labSession) runMigrationPhase(ctx context.Context, emit Emit, mode string, switchAfter int) (json.RawMessage, *float64, error) {
	args := s.clientArgs("migrate", "--mode", mode, "--local-a", netns.ClientIP, "--local-b", netns.ClientBIP,
		"--switch-after-ms", strconv.Itoa(switchAfter))
	start := time.Now()
	var downAt *float64
	timerDone := make(chan struct{})
	timer := time.AfterFunc(time.Duration(switchAfter)*time.Millisecond, func() {
		defer close(timerDone)
		c, _ := netns.LinkCmd(netns.NSClient, netns.IfClient, false)
		if _, err := s.r.cfg.Exec.Run(ctx, c); err == nil {
			d := float64(time.Since(start).Microseconds()) / 1000
			downAt = &d
			emit(map[string]any{"type": "event", "event": model.ProtocolEvent{
				ID: "lab-link-down-" + mode, T: d, Protocol: "app", Type: "path_down", Direction: model.DirLocal,
				Src: netns.ClientIP, Detail: map[string]any{"interface": netns.IfClient, "phase": mode},
				Evidence: model.EvidenceObserved, Confidence: model.ConfidenceHigh, Visibility: "client"}})
			logEv(emit, 9, fmt.Sprintf("[%s] path A (%s) taken down at %.1f ms", mode, netns.IfClient, d))
		}
	})
	var result json.RawMessage
	err := s.runCLI(ctx, emit, args, func(typ string, raw json.RawMessage) {
		if typ == "result" {
			var v struct {
				Result json.RawMessage `json:"result"`
			}
			if json.Unmarshal(raw, &v) == nil {
				result = v.Result
			}
			return
		}
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		emit(m)
	})
	if timer.Stop() {
		close(timerDone)
	}
	<-timerDone
	for _, c := range restorePathACmds() {
		_, _ = s.r.cfg.Exec.Run(context.WithoutCancel(ctx), c)
	}
	if err == nil && result == nil {
		err = errors.New("lab client produced no migration result")
	}
	return result, downAt, err
}

func (r *Runner) migration(ctx context.Context, p spec.MigrationRequest, emit Emit) error {
	if err := p.Validate(); err != nil {
		return err
	}
	s, closeFn, err := r.open(ctx, emit, openOpts{topo: netns.Topology{PathB: true}, qlog: true})
	if err != nil {
		return err
	}
	defer closeFn()
	logEv(emit, 6, "two client paths ready: "+PathADesc+" | "+PathBDesc)

	raw, downAt, err := s.runMigrationPhase(ctx, emit, "quic", p.PathSwitchAfterMs)
	if err != nil {
		return err
	}
	var res map[string]any
	if err := json.Unmarshal(raw, &res); err != nil {
		return fmt.Errorf("invalid migration result: %w", err)
	}
	setDefault(res, "id", newID())
	setDefault(res, "pathA", PathADesc)
	setDefault(res, "pathB", PathBDesc)
	res["linkDownAtMs"] = downAt
	res["evidence"] = "Client QUIC telemetry (quic-go Path.Probe/Switch, qlog) with path A disabled by the lab at the recorded time."

	if p.CompareTCP {
		tcpRaw, _, terr := s.runMigrationPhase(ctx, emit, "tcp", p.PathSwitchAfterMs)
		var tc TCPComparison
		if terr != nil {
			tc.Note = "TCP comparison failed: " + terr.Error()
		} else if err := json.Unmarshal(tcpRaw, &tc); err != nil {
			tc.Note = "invalid TCP comparison result"
		}
		res["tcpComparison"] = tc
	} else {
		setDefault(res, "tcpComparison", nil)
	}
	closeFn()
	emit(map[string]any{"type": "result", "result": res})
	return nil
}

func setDefault(m map[string]any, k string, v any) {
	if _, ok := m[k]; !ok {
		m[k] = v
	}
}
