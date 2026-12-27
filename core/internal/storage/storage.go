// Package storage inventories local disks, volumes, software RAID and SMART health.
package storage

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/mengzhihua/monitor/core/internal/diskhealth"
	"github.com/shirou/gopsutil/v4/disk"
)

type Disk struct {
	Name       string `json:"name"`
	Model      string `json:"model,omitempty"`
	Bus        string `json:"bus,omitempty"`
	Size       uint64 `json:"size"`
	Rotational *bool  `json:"rotational,omitempty"`
	diskhealth.SMARTReading
}

type Array = diskhealth.Array

type Volume struct {
	Mount    string `json:"mount"`
	Device   string `json:"device"`
	FSType   string `json:"fstype"`
	Total    uint64 `json:"total"`
	Free     uint64 `json:"free"`
	Used     uint64 `json:"used"`
	ReadOnly bool   `json:"read_only,omitempty"`
}

type Snapshot struct {
	Disks          []Disk   `json:"disks"`
	Volumes        []Volume `json:"volumes"`
	Arrays         []Array  `json:"arrays"`
	SmartAvailable bool     `json:"smart_available"`
	SmartReason    string   `json:"smart_reason,omitempty"`
}

func Inspect(ctx context.Context) Snapshot {
	out := Snapshot{Disks: []Disk{}, Volumes: []Volume{}, Arrays: []Array{}}
	out.Volumes = volumes()
	out.Disks = disks(ctx)
	if runtime.GOOS == "linux" {
		out.Arrays = diskhealth.ParseMDStat(readTrim("/proc/mdstat"))
	}
	fillSMART(ctx, &out)
	return out
}

func virtualMount(fs string) bool {
	switch strings.ToLower(fs) {
	case "autofs", "devfs", "devpts", "fdescfs", "proc", "procfs", "sysfs", "cgroup", "cgroup2", "securityfs":
		return true
	}
	return false
}

func volumes() []Volume {
	parts, err := disk.Partitions(false)
	if err != nil {
		return []Volume{}
	}
	out := make([]Volume, 0, len(parts))
	seen := map[string]bool{}
	for _, part := range parts {
		if part.Mountpoint == "" || seen[part.Mountpoint] || virtualMount(part.Fstype) {
			continue
		}
		seen[part.Mountpoint] = true
		usage, err := disk.Usage(part.Mountpoint)
		item := Volume{Mount: part.Mountpoint, Device: part.Device, FSType: part.Fstype, ReadOnly: slices.Contains(part.Opts, "ro")}
		if err == nil && usage != nil {
			item.Total, item.Free, item.Used = usage.Total, usage.Free, usage.Used
		}
		out = append(out, item)
	}
	return out
}

func fillSMART(ctx context.Context, snap *Snapshot) {
	if len(snap.Disks) == 0 {
		return
	}
	if _, err := exec.LookPath("smartctl"); err != nil {
		snap.SmartAvailable = slices.ContainsFunc(snap.Disks, func(d Disk) bool { return d.Smart == "passed" || d.Smart == "failed" })
		if !snap.SmartAvailable {
			snap.SmartReason = "未读取到系统健康状态，且未找到 smartctl"
		}
		return
	}
	snap.SmartAvailable = true
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	for i := range snap.Disks {
		d := &snap.Disks[i]
		if ctx.Err() != nil || i >= 8 {
			break
		}
		r := readSMART(ctx, d.Name)
		if d.Smart == "failed" || d.Smart == "passed" && r.Smart != "failed" {
			r.Smart = d.Smart
		}
		d.SMARTReading = r
	}
}

func readSMART(ctx context.Context, name string) diskhealth.SMARTReading {
	dev := name
	if !strings.HasPrefix(dev, "/dev/") && !strings.Contains(dev, `\`) {
		dev = "/dev/" + name
	}
	cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, "smartctl", "-n", diskhealth.StandbyMode, "-H", "-A", dev)
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	return diskhealth.ParseSMART(out, err)
}

func readTrim(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}
