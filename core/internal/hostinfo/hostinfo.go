// Package hostinfo reports Info Center identity, time and NTP status.
package hostinfo

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/mem"
)

type NTP struct {
	Enabled      bool   `json:"enabled"`
	Synchronized bool   `json:"synchronized"`
	Timezone     string `json:"timezone,omitempty"`
	Detail       string `json:"detail,omitempty"`
}

type Snapshot struct {
	Hostname    string `json:"hostname"`
	OS          string `json:"os"`
	Platform    string `json:"platform,omitempty"`
	Kernel      string `json:"kernel,omitempty"`
	Arch        string `json:"arch"`
	Uptime      uint64 `json:"uptime"`
	BootTime    uint64 `json:"boot_time,omitempty"`
	Timezone    string `json:"timezone"`
	Now         int64  `json:"now"`
	CPUModel    string `json:"cpu_model,omitempty"`
	CPUCores    int    `json:"cpu_cores"`
	LogicalCPUs int    `json:"logical_cpus"`
	MemoryTotal uint64 `json:"memory_total"`
	NTP         NTP    `json:"ntp"`
}

func Inspect() Snapshot {
	now := time.Now()
	out := Snapshot{
		Arch:        runtime.GOARCH,
		Timezone:    now.Location().String(),
		Now:         now.Unix(),
		CPUCores:    runtime.NumCPU(),
		LogicalCPUs: runtime.NumCPU(),
	}
	if info, err := host.Info(); err == nil && info != nil {
		out.Hostname = info.Hostname
		out.OS = info.OS
		out.Platform = strings.TrimSpace(info.Platform + " " + info.PlatformVersion)
		out.Kernel = info.KernelVersion
		out.Uptime = info.Uptime
		out.BootTime = info.BootTime
	}
	if out.Hostname == "" {
		out.Hostname, _ = os.Hostname()
	}
	if cpus, err := cpu.Info(); err == nil && len(cpus) > 0 {
		out.CPUModel = cpus[0].ModelName
	}
	if n, err := cpu.Counts(false); err == nil && n > 0 {
		out.CPUCores = n
	}
	if n, err := cpu.Counts(true); err == nil && n > 0 {
		out.LogicalCPUs = n
	}
	if vm, err := mem.VirtualMemory(); err == nil && vm != nil {
		out.MemoryTotal = vm.Total
	}
	out.NTP = readNTP()
	if out.NTP.Timezone != "" {
		out.Timezone = out.NTP.Timezone
	}
	return out
}

func readNTP() NTP {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if raw, err := exec.CommandContext(ctx, "timedatectl", "show").Output(); err == nil {
		return parseTimedatectl(string(raw))
	}
	ntp := NTP{Detail: "未找到 timedatectl"}
	if zone, err := os.ReadFile("/etc/timezone"); err == nil {
		ntp.Timezone = strings.TrimSpace(string(zone))
	}
	return ntp
}

func parseTimedatectl(raw string) NTP {
	ntp := NTP{}
	for _, line := range strings.Split(raw, "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok {
			continue
		}
		switch key {
		case "Timezone":
			ntp.Timezone = value
		case "NTP":
			ntp.Enabled = value == "yes"
		case "NTPSynchronized":
			ntp.Synchronized = value == "yes"
		}
	}
	return ntp
}
