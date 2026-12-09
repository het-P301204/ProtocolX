//go:build !linux

package netns

import (
	"context"
	"time"
)

// OSExecutor is unavailable outside Linux; every Run returns ErrUnsupported.
type OSExecutor struct {
	Tools   map[string]string
	Timeout time.Duration
}

// NewOSExecutor returns an executor that always reports ErrUnsupported.
func NewOSExecutor() *OSExecutor { return &OSExecutor{Tools: map[string]string{}} }

func (e *OSExecutor) Run(ctx context.Context, c Cmd) ([]byte, error) { return nil, ErrUnsupported }
