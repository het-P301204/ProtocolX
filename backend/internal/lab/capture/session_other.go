//go:build !linux

package capture

import (
	"context"

	"protocolx/internal/lab/netns"
)

// Session is unavailable outside Linux.
type Session struct{ File string }

// Start always fails outside Linux.
func Start(ctx context.Context, tools map[string]string, ns, dev, outFile string, maxPackets int) (*Session, error) {
	return nil, netns.ErrUnsupported
}

// Stop is a no-op.
func (s *Session) Stop() error { return nil }

// Remove is a no-op.
func (s *Session) Remove() {}
