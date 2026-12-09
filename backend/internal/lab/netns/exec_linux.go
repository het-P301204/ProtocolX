//go:build linux

package netns

import (
	"bytes"
	"context"
	"os/exec"
	"time"
)

// OSExecutor runs commands with exec.CommandContext. No shell is involved.
type OSExecutor struct {
	Tools   map[string]string
	Timeout time.Duration
}

// NewOSExecutor resolves tool paths from fixed system directories.
func NewOSExecutor() *OSExecutor {
	return &OSExecutor{Tools: ResolveTools(), Timeout: 15 * time.Second}
}

func (e *OSExecutor) Run(ctx context.Context, c Cmd) ([]byte, error) {
	bin, args, err := Resolve(e.Tools, c)
	if err != nil {
		return nil, err
	}
	if e.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, e.Timeout)
		defer cancel()
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err = cmd.Run()
	return buf.Bytes(), err
}
