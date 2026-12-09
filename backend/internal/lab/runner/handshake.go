package runner

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"protocolx/internal/lab/capture"
	"protocolx/internal/lab/netns"
	"protocolx/internal/lab/spec"
	"protocolx/internal/model"
)

// HandshakeResult wraps the client's HandshakeSession with lab evidence.
type HandshakeResult struct {
	Session          json.RawMessage  `json:"session"`
	Capture          *capture.Summary `json:"capture"`
	PcapPath         *string          `json:"pcapPath"`
	ObservationPoint string           `json:"observationPoint"`
	Configured       model.Impairment `json:"configured"`
	Applied          Applied          `json:"applied"`
	ServerQlogFiles  []string         `json:"serverQlogFiles"`
	Notes            []string         `json:"notes"`
}

func (r *Runner) captureAvailable() bool {
	_, ok := r.cfg.Tools["tcpdump"]
	return ok && !r.cfg.SkipCapture
}

func (r *Runner) handshake(ctx context.Context, p spec.HandshakeRequest, requireCapture bool, emit Emit) error {
	if err := p.Validate(); err != nil {
		return err
	}
	im := p.Impairment
	if p.ProfileID != "" && spec.IsZero(im) {
		if prof, ok := spec.ProfileByID(p.ProfileID); ok {
			im = prof.Impairment
		}
	}
	if requireCapture && !r.captureAvailable() {
		return errors.New("packet capture unavailable: tcpdump missing or disabled")
	}
	s, closeFn, err := r.open(ctx, emit, openOpts{impairment: im, qlog: true})
	if err != nil {
		return err
	}
	defer closeFn()

	res := HandshakeResult{Configured: im, Applied: s.applied,
		ObservationPoint: "router interface " + netns.IfRouterServer + " (server side of the impairment layer); client/server telemetry timestamps come from each endpoint's monotonic clock",
		Notes:            []string{"Passive capture shows only unencrypted headers; TLS 1.3 handshake messages after ServerHello and all QUIC payloads are encrypted."}}
	var sess *capture.Session
	if (p.Capture || requireCapture) && r.captureAvailable() {
		file := filepath.Join(s.dir, "handshake.pcap")
		sess, err = capture.Start(ctx, r.cfg.Tools, netns.NSRouter, netns.IfRouterServer, file, 5000)
		if err != nil {
			if requireCapture {
				return err
			}
			res.Notes = append(res.Notes, "packet capture could not start: "+err.Error())
		} else {
			logEv(emit, 9, "capturing lab traffic on "+netns.IfRouterServer)
		}
	}
	err = s.runCLI(ctx, emit, s.clientArgs("handshake", "--mode", p.Mode), func(typ string, raw json.RawMessage) {
		switch typ {
		case "session":
			var v struct {
				Session json.RawMessage `json:"session"`
			}
			if json.Unmarshal(raw, &v) == nil {
				res.Session = v.Session
			}
		default:
			var m map[string]any
			_ = json.Unmarshal(raw, &m)
			emit(m)
		}
	})
	if sess != nil {
		_ = sess.Stop()
		if sum, serr := capture.SummarizeFile(sess.File, netns.ServerIP); serr == nil {
			res.Capture = &sum
			res.PcapPath = &sess.File
			emit(map[string]any{"type": "log", "message": "capture summarised", "packets": sum.Packets})
		} else {
			res.Notes = append(res.Notes, "capture could not be parsed: "+serr.Error())
		}
	}
	if err != nil {
		return err
	}
	if res.Session == nil {
		return errors.New("lab client produced no handshake session")
	}
	if entries, e := os.ReadDir(filepath.Join(s.dir, "qlog")); e == nil {
		for _, en := range entries {
			res.ServerQlogFiles = append(res.ServerQlogFiles, filepath.Join(s.dir, "qlog", en.Name()))
		}
	}
	closeFn()
	emit(map[string]any{"type": "result", "result": res})
	return nil
}
