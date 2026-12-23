package collect

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"time"

	"github.com/mengzhihua/monitor/core/internal/registry"
)

// macProcessStates requests only the state column. No PID, command line,
// user name or environment is needed for these host-wide counters.
func macProcessStates(ctx context.Context) ([]byte, error) {
	return exec.CommandContext(ctx, "/bin/ps", "-axo", "state=").Output()
}

func countProcessStates(rows []byte) (map[string]float64, error) {
	states := bytes.Fields(rows)
	if len(states) == 0 {
		return nil, errors.New("ps returned no process states")
	}
	var running, blocked int
	for _, state := range states {
		// The first letter is the state. Subsequent characters are flags.
		switch state[0] {
		case 'R':
			running++
		case 'U':
			blocked++
		}
	}
	return map[string]float64{"running": float64(running), "blocked": float64(blocked), "total": float64(len(states))}, nil
}

type processStateRead struct {
	at     time.Time
	done   chan struct{}
	cancel context.CancelFunc
	values map[string]float64
	err    error
}

// On macOS a single ps can take longer than the entire collector tick. Keep
// one request at most, on the same cadence as the kernel load average. Only
// the scheduler publishes results and it preserves the original sample time.
func (c *loadCollector) collectProcessStates(ctx context.Context, reg *registry.Registry, now time.Time, due bool) error {
	var err error
	if r := c.pending; r != nil {
		select {
		case <-r.done:
			c.pending = nil
			if r.err != nil {
				err = fmt.Errorf("process states: %w", r.err)
			} else {
				err = reg.Collect("system.processes", r.at, r.values)
			}
		default:
			return nil
		}
	}
	if due && ctx.Err() == nil {
		// The scheduler cancels the tick on return. Keep its deadline and
		// transfer cancellation ownership to Stop until this read finishes.
		deadline, ok := ctx.Deadline()
		if !ok {
			deadline = time.Now().Add(5 * time.Second)
		}
		job, cancel := context.WithDeadline(context.Background(), deadline)
		r := &processStateRead{at: now, done: make(chan struct{}), cancel: cancel}
		c.pending = r
		read := c.readStates
		go func() {
			defer close(r.done)
			defer cancel()
			rows, e := read(job)
			if job.Err() != nil {
				r.err = job.Err()
			} else if e != nil {
				r.err = e
			} else {
				r.values, r.err = countProcessStates(rows)
			}
		}()
	}
	return err
}

func (c *loadCollector) Stop() {
	if c.pending != nil {
		c.pending.cancel()
		c.pending = nil
	}
}
