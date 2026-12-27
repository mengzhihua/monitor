package stream

import (
	"context"
	"testing"
)

func TestScanCancellationScopedToSessionAndCall(t *testing.T) {
	session, other := &clientSession{}, &clientSession{}
	register := func(s *clientSession, id uint64) context.Context {
		ctx, cancel := context.WithCancel(t.Context())
		t.Cleanup(cancel)
		s.scans.Store(id, cancel)
		return ctx
	}
	a, b, c := register(session, 5), register(session, 6), register(other, 5)
	session.cancelScan(5)
	session.cancelScan(5)
	session.cancelScan(100)
	if a.Err() != context.Canceled || b.Err() != nil || c.Err() != nil {
		t.Fatal("cancel affected unrelated requests")
	}
}
