// Package resmon reports a Resource Monitor snapshot of CPU, memory, disk, network and processes.
package resmon

import (
	"context"
	"math"
	"sort"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/mem"
	gnet "github.com/shirou/gopsutil/v4/net"
	"github.com/shirou/gopsutil/v4/process"
)

type DiskIO struct {
	Name    string `json:"name"`
	HasRate bool   `json:"has_rate,omitempty"`
	Read    uint64 `json:"read"`
	Write   uint64 `json:"write"`
}

type NetIO struct {
	Name    string `json:"name"`
	HasRate bool   `json:"has_rate,omitempty"`
	Recv    uint64 `json:"recv"`
	Sent    uint64 `json:"sent"`
}

type Proc struct {
	PID               int32   `json:"pid"`
	Name              string  `json:"name"`
	CPU               float64 `json:"cpu"`
	Memory            uint64  `json:"memory"`
	CPUUnavailable    bool    `json:"cpu_unavailable,omitempty"`
	MemoryUnavailable bool    `json:"memory_unavailable,omitempty"`
}

type Snapshot struct {
	CPUPercent     float64  `json:"cpu_percent"`
	CPUUnavailable bool     `json:"cpu_unavailable,omitempty"`
	MemoryUsed     uint64   `json:"memory_used"`
	MemoryTotal    uint64   `json:"memory_total"`
	MemoryPercent  float64  `json:"memory_percent"`
	Disks          []DiskIO `json:"disks"`
	Networks       []NetIO  `json:"networks"`
	Processes      []Proc   `json:"processes"`
	// The original list remains the CPU top 20 for existing clients. Only send
	// additional process details for RSS leaders outside that list.
	MemoryPIDs []int32 `json:"memory_pids"`
	MemoryOnly []Proc  `json:"memory_only,omitempty"`
}

// Inspect reuses a complete recent CPU sample when available. Hosts without
// a CPU collector still have an on-demand measurement.
func Inspect(ctx context.Context, recentCPU *float64) Snapshot {
	out := Snapshot{Disks: []DiskIO{}, Networks: []NetIO{}, Processes: []Proc{}, MemoryPIDs: []int32{}}
	if ctx.Err() != nil {
		return out
	}
	if recentCPU != nil {
		out.CPUPercent = *recentCPU
	} else if percents, err := cpu.PercentWithContext(ctx, 200*time.Millisecond, false); err == nil && len(percents) > 0 && percents[0] >= 0 && percents[0] <= 100 {
		out.CPUPercent = percents[0]
	} else {
		out.CPUUnavailable = true
	}
	if ctx.Err() != nil {
		return out
	}
	if vm, err := mem.VirtualMemoryWithContext(ctx); err == nil && vm != nil {
		out.MemoryUsed, out.MemoryTotal, out.MemoryPercent = vm.Used, vm.Total, vm.UsedPercent
	}
	if counters, err := disk.IOCountersWithContext(ctx); err == nil {
		for name, item := range counters {
			out.Disks = append(out.Disks, DiskIO{Name: name, Read: item.ReadBytes, Write: item.WriteBytes})
		}
		sort.Slice(out.Disks, func(i, j int) bool { return out.Disks[i].Name < out.Disks[j].Name })
	}
	if counters, err := gnet.IOCountersWithContext(ctx, true); err == nil {
		for _, item := range counters {
			out.Networks = append(out.Networks, NetIO{Name: item.Name, Recv: item.BytesRecv, Sent: item.BytesSent})
		}
	}
	out.inspectProcesses(ctx)
	return out
}

type candidate struct {
	proc            *process.Process
	cpu             float64
	memory          uint64
	cpuOK, memoryOK bool
}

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
		row := candidate{proc: proc}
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
	s.rankProcesses(ctx, rows, 20, func(p *process.Process) string {
		name, _ := p.NameWithContext(ctx)
		return name
	})
}

func (s *Snapshot) rankProcesses(ctx context.Context, rows []candidate, limit int, name func(*process.Process) string) {
	// Each rank is computed over all readable rows. Defer potentially expensive
	// name lookups until selection, once per PID in the union of the two lists.
	detail := func(row candidate) Proc {
		return Proc{PID: row.proc.Pid, Name: name(row.proc), CPU: row.cpu, Memory: row.memory,
			CPUUnavailable: !row.cpuOK, MemoryUnavailable: !row.memoryOK}
	}
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.cpuOK != b.cpuOK {
			return a.cpuOK
		}
		if a.cpu != b.cpu {
			return a.cpu > b.cpu
		}
		if a.memory != b.memory {
			return a.memory > b.memory
		}
		return a.proc.Pid < b.proc.Pid
	})
	selected := make(map[int32]bool, limit)
	for _, row := range rows[:min(limit, len(rows))] {
		if ctx.Err() != nil {
			return
		}
		if !row.cpuOK {
			break
		}
		selected[row.proc.Pid] = true
		s.Processes = append(s.Processes, detail(row))
	}
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.memoryOK != b.memoryOK {
			return a.memoryOK
		}
		if a.memory != b.memory {
			return a.memory > b.memory
		}
		return a.proc.Pid < b.proc.Pid
	})
	for _, row := range rows[:min(limit, len(rows))] {
		if ctx.Err() != nil || !row.memoryOK {
			return
		}
		s.MemoryPIDs = append(s.MemoryPIDs, row.proc.Pid)
		if !selected[row.proc.Pid] {
			s.MemoryOnly = append(s.MemoryOnly, detail(row))
		}
	}
}
