//go:build !linux

package runner

import (
	"context"

	"protocolx/internal/lab/netns"
)

// OSStarter is unavailable outside Linux.
type OSStarter struct{ Tools map[string]string }

func (s OSStarter) Start(ctx context.Context, c netns.Cmd) (Proc, error) {
	return nil, netns.ErrUnsupported
}
