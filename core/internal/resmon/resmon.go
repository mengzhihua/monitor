// Package resmon reports a Resource Monitor snapshot of CPU, memory, disk, network and processes.
package resmon

import (
	"sort"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/mem"
	gnet "github.com/shirou/gopsutil/v4/net"
	"github.com/shirou/gopsutil/v4/process"
)

type DiskIO struct {
	Name  string `json:"name"`
	Read  uint64 `json:"read"`
	Write uint64 `json:"write"`
}

type NetIO struct {
	Name string `json:"name"`
	Recv uint64 `json:"recv"`
	Sent uint64 `json:"sent"`
}

type Proc struct {
	PID    int32   `json:"pid"`
	Name   string  `json:"name"`
	CPU    float64 `json:"cpu"`
	Memory uint64  `json:"memory"`
}

type Snapshot struct {
	CPUPercent    float64  `json:"cpu_percent"`
	MemoryUsed    uint64   `json:"memory_used"`
	MemoryTotal   uint64   `json:"memory_total"`
	MemoryPercent float64  `json:"memory_percent"`
	Disks         []DiskIO `json:"disks"`
	Networks      []NetIO  `json:"networks"`
	Processes     []Proc   `json:"processes"`
}

func Inspect() Snapshot {
	out := Snapshot{Disks: []DiskIO{}, Networks: []NetIO{}, Processes: []Proc{}}
	if percents, err := cpu.Percent(200*time.Millisecond, false); err == nil && len(percents) > 0 {
		out.CPUPercent = percents[0]
	}
	if vm, err := mem.VirtualMemory(); err == nil && vm != nil {
		out.MemoryUsed, out.MemoryTotal, out.MemoryPercent = vm.Used, vm.Total, vm.UsedPercent
	}
	if counters, err := disk.IOCounters(); err == nil {
		for name, item := range counters {
			out.Disks = append(out.Disks, DiskIO{Name: name, Read: item.ReadBytes, Write: item.WriteBytes})
		}
		sort.Slice(out.Disks, func(i, j int) bool { return out.Disks[i].Name < out.Disks[j].Name })
	}
	if counters, err := gnet.IOCounters(true); err == nil {
		for _, item := range counters {
			out.Networks = append(out.Networks, NetIO{Name: item.Name, Recv: item.BytesRecv, Sent: item.BytesSent})
		}
	}
	out.Processes = topProcesses(20)
	return out
}

func topProcesses(limit int) []Proc {
	procs, err := process.Processes()
	if err != nil {
		return []Proc{}
	}
	out := make([]Proc, 0, len(procs))
	for _, proc := range procs {
		name, _ := proc.Name()
		cpuPercent, _ := proc.CPUPercent()
		var rss uint64
		if memInfo, err := proc.MemoryInfo(); err == nil && memInfo != nil {
			rss = memInfo.RSS
		}
		out = append(out, Proc{PID: proc.Pid, Name: name, CPU: cpuPercent, Memory: rss})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CPU == out[j].CPU {
			return out[i].Memory > out[j].Memory
		}
		return out[i].CPU > out[j].CPU
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}
