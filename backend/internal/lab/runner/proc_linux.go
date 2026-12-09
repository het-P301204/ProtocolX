//go:build linux

package runner

import (
	"context"
	"io"
	"os/exec"
	"syscall"
	"time"

	"protocolx/internal/lab/netns"
)

// OSStarter starts processes with fixed tool paths and no shell.
type OSStarter struct{ Tools map[string]string }

type osProc struct {
	cmd    *exec.Cmd
	stdout io.Reader
	stderr *ringBuffer
}

func (s OSStarter) Start(ctx context.Context, c netns.Cmd) (Proc, error) {
	bin, args, err := netns.Resolve(s.Tools, c)
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGINT) }
	cmd.WaitDelay = 5 * time.Second
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	p := &osProc{cmd: cmd, stdout: out, stderr: newRing(8 << 10)}
	cmd.Stderr = p.stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return p, nil
}

func (p *osProc) Stdout() io.Reader { return p.stdout }
func (p *osProc) Stderr() string    { return p.stderr.String() }
func (p *osProc) Wait() error       { return p.cmd.Wait() }
func (p *osProc) Interrupt() {
	if p.cmd.Process != nil {
		_ = p.cmd.Process.Signal(syscall.SIGINT)
	}
}
