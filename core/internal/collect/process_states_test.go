package collect

import (
	"context"
	"errors"
	"runtime"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mengzhihua/monitor/core/internal/registry"
)

func TestProcessStateCounts(t *testing.T) {
	values, err := countProcessStates([]byte(" R+\nUs\n S< \nZ\nR\nT\n"))
	if err != nil || values["running"] != 2 || values["blocked"] != 1 || values["total"] != 6 {
		t.Fatalf("unexpected counts %v, err %v", values, err)
	}
	if v, err := countProcessStates([]byte("\n \t")); err == nil || v != nil {
		t.Fatalf("empty output became a measurement %v", v)
	}
}

func TestProcessStateReadDeadlineRecoveryAndStop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		reg := registry.New(&registry.Host{UpdateEvery: 1}, nil)
		chart := reg.AddChart(&registry.Chart{ID: "system.processes", UpdateEvery: 5,
			Dimensions: []*registry.Dimension{{ID: "running"}, {ID: "blocked"}, {ID: "total"}}})
		var calls int
		c := &loadCollector{readStates: func(ctx context.Context) ([]byte, error) {
			calls++
			if calls == 2 {
				return []byte("R\nS\nU\n"), nil
			}
			<-ctx.Done()
			// A slow command may return data even after timing out.
			return []byte("R\n"), nil
		}}
		poll := func(due bool) error {
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			return c.collectProcessStates(ctx, reg, time.Now(), due)
		}
		if err := poll(true); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		time.Sleep(5 * time.Second)
		if err := poll(true); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if calls != 1 {
			t.Fatalf("overlapping reads: %d", calls)
		}
		time.Sleep(3 * time.Second)
		synctest.Wait()
		if err := poll(false); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("lost deadline: %v", err)
		}
		if ts, _ := chart.LatestValues(); ts != 0 {
			t.Fatal("published a late result")
		}
		time.Sleep(2 * time.Second)
		when := time.Now().Unix()
		if err := poll(true); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		time.Sleep(time.Second)
		if err := poll(false); err != nil {
			t.Fatal(err)
		}
		if ts, v := chart.LatestValues(); ts != when || v["total"] != 3 || v["blocked"] != 1 || v["running"] != 1 {
			t.Fatalf("bad recovery sample %d %v", ts, v)
		}
		if calls != 2 || c.pending != nil {
			t.Fatal("started a read between load samples")
		}
		if err := poll(true); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		pending := c.pending
		c.Stop()
		c.Stop()
		synctest.Wait()
		select {
		case <-pending.done:
			if !errors.Is(pending.err, context.Canceled) || c.pending != nil {
				t.Fatalf("stop: %v", pending.err)
			}
		default:
			t.Fatal("pending read not cancelled")
		}
		if ts, v := chart.LatestValues(); ts != when || v["total"] != 3 {
			t.Fatal("stop published an extra sample")
		}
	})
}

func TestMacProcessStateCadence(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS process chart")
	}
	reg := registry.New(&registry.Host{UpdateEvery: 1}, nil)
	var c loadCollector
	if err := c.Init(reg); err != nil {
		t.Fatal(err)
	}
	defer c.Stop()
	if chart, ok := reg.Chart("system.processes"); !ok || chart.UpdateEvery != 5 || c.readStates == nil || c.pending != nil {
		t.Fatal("expected an idle process sampler at the load cadence")
	}
	if _, ok := reg.Chart("system.ctxt"); ok {
		t.Fatal("unsupported switch counter")
	}
}
