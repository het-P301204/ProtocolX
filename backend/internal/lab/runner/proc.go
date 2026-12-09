package runner

import (
	"context"
	"io"
	"sync"

	"protocolx/internal/lab/netns"
)

// Proc is a running lab process (test server or instrumented client).
type Proc interface {
	Stdout() io.Reader
	Stderr() string // last few KiB
	Wait() error
	Interrupt()
}

// Starter launches long-running commands. The Linux implementation uses
// exec.CommandContext with fixed tool paths; tests use a fake.
type Starter interface {
	Start(ctx context.Context, c netns.Cmd) (Proc, error)
}

// ringBuffer keeps the last n bytes written.
type ringBuffer struct {
	mu  sync.Mutex
	n   int
	buf []byte
}

func newRing(n int) *ringBuffer { return &ringBuffer{n: n} }

func (r *ringBuffer) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.buf = append(r.buf, p...)
	if len(r.buf) > r.n {
		r.buf = r.buf[len(r.buf)-r.n:]
	}
	return len(p), nil
}

func (r *ringBuffer) String() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return string(r.buf)
}
