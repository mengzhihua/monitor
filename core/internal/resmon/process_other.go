//go:build !darwin

package resmon

import (
	"context"
	"math"

	"github.com/shirou/gopsutil/v4/process"
)

func (s *Snapshot) inspectProcesses(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	procs, err := process.ProcessesWithContext(ctx)
	if err != nil {
		return
	}
	rows := make([]candidate, 0, len(procs))
	for _, proc := range procs {
		if ctx.Err() != nil {
			return
		}
		row := candidate{pid: proc.Pid}
		if pct, err := proc.CPUPercentWithContext(ctx); err == nil && pct >= 0 && !math.IsNaN(pct) && !math.IsInf(pct, 0) {
			row.cpu, row.cpuOK = pct, true
		}
		if info, err := proc.MemoryInfoWithContext(ctx); err == nil && info != nil {
			row.memory, row.memoryOK = info.RSS, true
		}
		if row.cpuOK || row.memoryOK {
			rows = append(rows, row)
		}
	}
	s.rankProcesses(ctx, rows, 20, func(pid int32) string {
		p := &process.Process{Pid: pid}
		name, _ := p.NameWithContext(ctx)
		return name
	})
}
