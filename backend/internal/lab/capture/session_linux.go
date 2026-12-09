//go:build linux

package capture

import (
	"context"
	"os"
	"os/exec"
	"syscall"
	"time"

	"protocolx/internal/lab/netns"
)

// Session is a running tcpdump.
type Session struct {
	cmd  *exec.Cmd
	File string
	done chan error
}

// Start launches tcpdump inside ns on dev, writing to outFile. The capture
// stops on Stop, when ctx ends, after MaxDuration, or after maxPackets.
func Start(ctx context.Context, tools map[string]string, ns, dev, outFile string, maxPackets int) (*Session, error) {
	args, err := Args(ns, dev, outFile, maxPackets)
	if err != nil {
		return nil, err
	}
	bin, argv, err := netns.Resolve(tools, netns.Cmd{Tool: "ip", Args: args})
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, MaxDuration)
	cmd := exec.CommandContext(ctx, bin, argv...)
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGINT) }
	cmd.WaitDelay = 3 * time.Second
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, err
	}
	s := &Session{cmd: cmd, File: outFile, done: make(chan error, 1)}
	go func() { s.done <- cmd.Wait(); cancel() }()
	// Give tcpdump a moment to attach before traffic starts.
	time.Sleep(300 * time.Millisecond)
	return s, nil
}

// Stop ends the capture (SIGINT lets tcpdump flush) and waits for it.
func (s *Session) Stop() error {
	if s.cmd.Process != nil {
		_ = s.cmd.Process.Signal(syscall.SIGINT)
	}
	select {
	case <-s.done:
	case <-time.After(5 * time.Second):
		_ = s.cmd.Process.Kill()
		<-s.done
	}
	if st, err := os.Stat(s.File); err == nil && st.Size() > MaxFileSize {
		return os.Truncate(s.File, MaxFileSize)
	}
	return nil
}

// Remove deletes the capture file.
func (s *Session) Remove() { _ = os.Remove(s.File) }
