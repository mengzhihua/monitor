// Package ups inventories power supplies and optional UPS daemons.
package ups

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Supply struct {
	Name     string `json:"name"`
	Type     string `json:"type,omitempty"`
	Status   string `json:"status,omitempty"`
	Capacity *int   `json:"capacity,omitempty"`
	Model    string `json:"model,omitempty"`
}

type Daemon struct {
	Name    string `json:"name"`
	Status  string `json:"status,omitempty"`
	Charge  string `json:"charge,omitempty"`
	Runtime string `json:"runtime,omitempty"`
	Load    string `json:"load,omitempty"`
	Source  string `json:"source"`
}

type Snapshot struct {
	Supplies []Supply `json:"supplies"`
	UPS      []Daemon `json:"ups"`
	Reason   string   `json:"reason,omitempty"`
}

func Inspect() Snapshot {
	out := Snapshot{Supplies: supplies(), UPS: []Daemon{}}
	out.UPS = append(out.UPS, nutUPS()...)
	out.UPS = append(out.UPS, apcUPS()...)
	if len(out.Supplies) == 0 && len(out.UPS) == 0 {
		out.Reason = "未检测到电池、UPS 或 NUT/apcupsd"
	}
	return out
}

func supplies() []Supply {
	entries, err := os.ReadDir("/sys/class/power_supply")
	if err != nil {
		return []Supply{}
	}
	out := make([]Supply, 0, len(entries))
	for _, entry := range entries {
		base := filepath.Join("/sys/class/power_supply", entry.Name())
		item := Supply{
			Name:   entry.Name(),
			Type:   readTrim(filepath.Join(base, "type")),
			Status: readTrim(filepath.Join(base, "status")),
			Model:  firstNonEmpty(readTrim(filepath.Join(base, "model_name")), readTrim(filepath.Join(base, "manufacturer"))),
		}
		if raw := readTrim(filepath.Join(base, "capacity")); raw != "" {
			if n, err := strconv.Atoi(raw); err == nil {
				item.Capacity = &n
			}
		}
		out = append(out, item)
	}
	return out
}

func nutUPS() []Daemon {
	if _, err := exec.LookPath("upsc"); err != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	raw, err := exec.CommandContext(ctx, "upsc", "-l").Output()
	if err != nil {
		return nil
	}
	out := make([]Daemon, 0)
	for _, name := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		detail, err := exec.CommandContext(ctx, "upsc", name).Output()
		if err != nil {
			out = append(out, Daemon{Name: name, Source: "nut"})
			continue
		}
		item := parseUPSC(name, string(detail))
		out = append(out, item)
	}
	return out
}

func apcUPS() []Daemon {
	if _, err := exec.LookPath("apcaccess"); err != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	raw, err := exec.CommandContext(ctx, "apcaccess").Output()
	if err != nil {
		return nil
	}
	item := parseAPCAccess(string(raw))
	if item.Name == "" && item.Status == "" {
		return nil
	}
	return []Daemon{item}
}

func parseUPSC(name, raw string) Daemon {
	item := Daemon{Name: name, Source: "nut"}
	for _, line := range strings.Split(raw, "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		switch strings.TrimSpace(key) {
		case "ups.status":
			item.Status = value
		case "battery.charge":
			item.Charge = value
		case "battery.runtime":
			item.Runtime = value
		case "ups.load":
			item.Load = value
		}
	}
	return item
}

func parseAPCAccess(raw string) Daemon {
	item := Daemon{Name: "apcupsd", Source: "apcupsd"}
	for _, line := range strings.Split(raw, "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		switch strings.TrimSpace(key) {
		case "UPSNAME":
			item.Name = value
		case "STATUS":
			item.Status = value
		case "BCHARGE":
			item.Charge = value
		case "TIMELEFT":
			item.Runtime = value
		case "LOADPCT":
			item.Load = value
		}
	}
	return item
}

func readTrim(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
