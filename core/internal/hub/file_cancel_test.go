package hub

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/mengzhihua/monitor/core/internal/stream"
)

func TestCancelFileScansOnly(t *testing.T) {
	for _, tc := range []struct {
		action                  string
		supported, mqtt, cancel bool
	}{
		{"analyze", true, false, true}, {"analyze", true, true, true},
		{"search", true, false, true}, {"list", true, true, true}, {"analyze", false, false, false}, {"upload", true, false, false},
	} {
		s := &session{files: true, cancelScan: tc.supported, mqtt: tc.mqtt, out: make(chan []byte, 2), done: make(chan struct{})}
		n := &Node{conn: s, calls: make(map[uint64]chan stream.Frame)}
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if _, err := n.Files(ctx, tc.action, map[string]string{"window": "1"}); !errors.Is(err, context.Canceled) || len(n.calls) != 0 {
			t.Fatalf("call not retired %v", err)
		}
		read := func() stream.Frame {
			t.Helper()
			if len(s.out) == 0 {
				t.Fatal("missing frame")
			}
			b := <-s.out
			if tc.mqtt {
				p, err := stream.ParseMQTTPacket(b)
				if err != nil {
					t.Fatal(err)
				}
				_, b, err = stream.DecodeMQTTPublish(p)
				if err != nil {
					t.Fatal(err)
				}
			}
			var f stream.Frame
			if err := json.Unmarshal(b, &f); err != nil {
				t.Fatal(err)
			}
			return f
		}
		call := read()
		if call.Type != stream.TypeFileCall || call.Name != tc.action || call.CallID == 0 {
			t.Fatal("unexpected file call")
		}
		if tc.cancel {
			if stop := read(); stop.Type != stream.TypeFileCancel || stop.CallID != call.CallID || stop.Args != nil {
				t.Fatal("cancel did not target original request")
			}
		}
		if len(s.out) != 0 {
			t.Fatal("unexpected frame")
		}
	}
}
