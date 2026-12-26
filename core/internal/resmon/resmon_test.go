package resmon

import (
	"context"
	"slices"
	"testing"

	"github.com/shirou/gopsutil/v4/process"
)

func TestInspectHasMemoryAndProcesses(t *testing.T) {
	snap := Inspect(t.Context(), nil)
	if snap.MemoryTotal == 0 || snap.Processes == nil || snap.Disks == nil || snap.Networks == nil {
		t.Fatal("incomplete resource snapshot")
	}
	if snap.MemoryPIDs == nil || len(snap.Processes) > 20 || len(snap.MemoryPIDs) > 20 || len(snap.MemoryOnly) > len(snap.MemoryPIDs) {
		t.Fatal("unbounded process list")
	}
	details := make(map[int32]Proc)
	for _, row := range append(snap.Processes, snap.MemoryOnly...) {
		if _, exists := details[row.PID]; exists {
			t.Fatal("duplicate process detail")
		}
		details[row.PID] = row
	}
	for i, pid := range snap.MemoryPIDs {
		row, ok := details[pid]
		if !ok || row.MemoryUnavailable || i > 0 && row.Memory > details[snap.MemoryPIDs[i-1]].Memory {
			t.Fatal("invalid memory ranking")
		}
	}
	for i := 1; i < len(snap.Processes); i++ {
		prev, next := snap.Processes[i-1], snap.Processes[i]
		if prev.CPU < next.CPU || prev.CPU == next.CPU && prev.Memory < next.Memory {
			t.Fatal("processes not ordered by CPU then RSS")
		}
	}
}

func TestIndependentProcessRanks(t *testing.T) {
	rows := []candidate{
		{proc: &process.Process{Pid: 1}, cpu: 120, cpuOK: true},
		{proc: &process.Process{Pid: 2}, cpu: 10, memory: 60, cpuOK: true, memoryOK: true},
		{proc: &process.Process{Pid: 3}, cpu: 0, memory: 100, cpuOK: true, memoryOK: true},
		{proc: &process.Process{Pid: 4}, memory: 120, memoryOK: true},
		{proc: &process.Process{Pid: 5}, cpu: 10, memory: 10, cpuOK: true, memoryOK: true},
		{proc: &process.Process{Pid: 6}, cpu: 1, memory: 10, cpuOK: true, memoryOK: true},
	}
	var s Snapshot
	var lookedUp []int32
	s.rankProcesses(t.Context(), rows, 3, func(p *process.Process) string {
		lookedUp = append(lookedUp, p.Pid)
		return "worker"
	})
	if len(s.Processes) != 3 || s.Processes[0].PID != 1 || s.Processes[1].PID != 2 || s.Processes[2].PID != 5 ||
		!slices.Equal(s.MemoryPIDs, []int32{4, 3, 2}) || len(s.MemoryOnly) != 2 {
		t.Fatalf("ranked a truncated list: %+v", s)
	}
	if !s.Processes[0].MemoryUnavailable || !s.MemoryOnly[0].CPUUnavailable || s.MemoryOnly[1].CPUUnavailable {
		t.Fatal("missing measurement confused with real zero")
	}
	if !slices.Equal(lookedUp, []int32{1, 2, 5, 4, 3}) {
		t.Fatalf("unexpected lookups: %v", lookedUp)
	}
}

func TestInspectCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got := Inspect(ctx, nil); got.MemoryTotal != 0 || len(got.Processes)+len(got.Disks)+len(got.Networks) != 0 {
		t.Fatal("abandoned request still scanned the host")
	}
}
