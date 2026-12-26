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
	PID    int32   `json:"pid"`
	Name   string  `json:"name"`
	CPU    float64 `json:"cpu"`
	Memory uint64  `json:"memory"`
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
}

// Inspect reuses a complete recent CPU sample when available. Hosts without
// a CPU collector still have an on-demand measurement.
func Inspect(ctx context.Context, recentCPU *float64) Snapshot {
	out := Snapshot{Disks: []DiskIO{}, Networks: []NetIO{}, Processes: []Proc{}}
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
	out.Processes = topProcesses(ctx, 20)
	return out
}

type candidate struct {
	proc   *process.Process
	cpu    float64
	memory uint64
}

func topProcesses(ctx context.Context, limit int) []Proc {
	out := make([]Proc, 0, limit)
	if ctx.Err() != nil {
		return out
	}
	procs, err := process.ProcessesWithContext(ctx)
	if err != nil {
		return out
	}
	rows := make([]candidate, 0, len(procs))
	for _, proc := range procs {
		if ctx.Err() != nil {
			return out
		}
		percent, err := proc.CPUPercentWithContext(ctx)
		if err != nil || percent < 0 || math.IsNaN(percent) || math.IsInf(percent, 0) {
			continue
		}
		var rss uint64
		if memInfo, err := proc.MemoryInfoWithContext(ctx); err == nil && memInfo != nil {
			rss = memInfo.RSS
		}
		rows = append(rows, candidate{proc, percent, rss})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].cpu == rows[j].cpu {
			return rows[i].memory > rows[j].memory
		}
		return rows[i].cpu > rows[j].cpu
	})
	// Name lookup can require an extra OS query or a command line read.
	// Only do that work for the processes actually shown.
	for _, row := range rows[:min(limit, len(rows))] {
		if ctx.Err() != nil {
			break
		}
		name, _ := row.proc.NameWithContext(ctx)
		out = append(out, Proc{PID: row.proc.Pid, Name: name, CPU: row.cpu, Memory: row.memory})
	}
	return out
}
