package handshake

import (
	"context"
	"net/http/httptrace"
	"time"
)

func withTrace(ctx context.Context, reqWrite, respRead *time.Time) context.Context {
	return httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		WroteHeaders:         func() { *reqWrite = time.Now() },
		GotFirstResponseByte: func() { *respRead = time.Now() },
	})
}
