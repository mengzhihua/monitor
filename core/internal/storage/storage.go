// Package storage inventories local disks, volumes, software RAID and SMART health.
package storage

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/shirou/gopsutil/v4/disk"
)

type Disk struct {
	Name        string `json:"name"`
	Model       string `json:"model,omitempty"`
	Size        uint64 `json:"size"`
	Rotational  *bool  `json:"rotational,omitempty"`
	Smart       string `json:"smart,omitempty"`
	Temperature *int   `json:"temperature,omitempty"`
}

type Volume struct {
	Mount  string `json:"mount"`
	Device string `json:"device"`
	FSType string `json:"fstype"`
	Total  uint64 `json:"total"`
	Free   uint64 `json:"free"`
	Used   uint64 `json:"used"`
}

type Array struct {
	Name    string   `json:"name"`
	Level   string   `json:"level,omitempty"`
	State   string   `json:"state,omitempty"`
	Devices []string `json:"devices,omitempty"`
	Detail  string   `json:"detail,omitempty"`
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
	out.Disks = disks()
	out.Arrays = arrays()
	fillSMART(ctx, &out)
	return out
}

func volumes() []Volume {
	parts, err := disk.Partitions(false)
	if err != nil {
		return []Volume{}
	}
	out := make([]Volume, 0, len(parts))
	seen := map[string]bool{}
	for _, part := range parts {
		if part.Mountpoint == "" || seen[part.Mountpoint] {
			continue
		}
		seen[part.Mountpoint] = true
		usage, err := disk.Usage(part.Mountpoint)
		item := Volume{Mount: part.Mountpoint, Device: part.Device, FSType: part.Fstype}
		if err == nil && usage != nil {
			item.Total, item.Free, item.Used = usage.Total, usage.Free, usage.Used
		}
		out = append(out, item)
	}
	return out
}

func fillSMART(ctx context.Context, snap *Snapshot) {
	if _, err := exec.LookPath("smartctl"); err != nil {
		snap.SmartReason = "未找到 smartctl，无法读取磁盘健康"
		return
	}
	snap.SmartAvailable = true
	limit := len(snap.Disks)
	if limit > 8 {
		limit = 8
	}
	for i := 0; i < limit; i++ {
		health, temp := readSMART(ctx, snap.Disks[i].Name)
		snap.Disks[i].Smart = health
		snap.Disks[i].Temperature = temp
	}
}

func readSMART(ctx context.Context, name string) (string, *int) {
	dev := name
	if !strings.HasPrefix(dev, "/dev/") && !strings.Contains(dev, `\`) {
		dev = "/dev/" + name
	}
	cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, "smartctl", "-H", "-A", dev)
	out, err := cmd.CombinedOutput()
	text := string(out)
	health := "unknown"
	switch {
	case strings.Contains(text, "PASSED") || strings.Contains(strings.ToLower(text), "health status: ok"):
		health = "passed"
	case strings.Contains(text, "FAILED") || strings.Contains(text, "FAILING"):
		health = "failed"
	case err != nil && len(out) == 0:
		health = "unavailable"
	}
	return health, parseTemperature(text)
}

func parseTemperature(text string) *int {
	for _, line := range strings.Split(text, "\n") {
		lower := strings.ToLower(line)
		if !strings.Contains(lower, "temperature") {
			continue
		}
		if _, raw, ok := strings.Cut(line, " - "); ok {
			if n := firstInt(raw); n != nil {
				return n
			}
		}
		fields := strings.Fields(line)
		for i := 0; i < len(fields); i++ {
			if n := atoiTemp(fields[i]); n != nil {
				return n
			}
		}
	}
	return nil
}

func firstInt(raw string) *int {
	for _, field := range strings.Fields(raw) {
		if n := atoiTemp(strings.Trim(field, "(),")); n != nil {
			return n
		}
	}
	return nil
}

func atoiTemp(raw string) *int {
	n := 0
	if raw == "" {
		return nil
	}
	for _, c := range raw {
		if c < '0' || c > '9' {
			return nil
		}
		n = n*10 + int(c-'0')
	}
	if n > 0 && n < 120 {
		return &n
	}
	return nil
}

func readTrim(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}
