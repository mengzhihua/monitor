package collect

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/mengzhihua/monitor/core/internal/registry"
)

// Intel Power Gadget can temporarily lose access to its energy driver. Probe
// again on a later collector tick, with short waits during the first 30s.
// Persistent failures back off to at most one native call per minute.
type intelSampleRetry struct {
	since, next time.Time
	delay       time.Duration
}

func (r *intelSampleRetry) failed(now time.Time) {
	if r.since.IsZero() {
		r.since = now
	}
	if now.Sub(r.since) < 30*time.Second {
		r.delay = min(5*time.Second, r.delay+time.Second)
	} else {
		r.delay = min(time.Minute, r.delay*2)
	}
	r.next = now.Add(r.delay)
}

func appleMemory(data []byte, h *registry.Hardware) {
	type bank struct {
		Kind  string `json:"dimm_type"`
		Speed string `json:"dimm_speed"`
		Slot  string `json:"_name"`
		Size  string `json:"dimm_size"`
	}
	var info struct {
		Memory []struct {
			Kind  string `json:"dimm_type"`
			Banks []bank `json:"_items"`
		} `json:"SPMemoryDataType"`
	}
	if json.Unmarshal(data, &info) != nil {
		return
	}
	for _, group := range info.Memory {
		if kind := hardwareText(group.Kind); kind != "" {
			h.MemoryType = kind
		}
		for _, b := range group.Banks {
			if len(h.Modules) >= 256 {
				break
			}
			size, unit, _ := strings.Cut(b.Size, " ")
			n, e := strconv.ParseUint(size, 10, 32)
			if e != nil || n == 0 {
				continue
			}
			switch unit {
			case "GB":
				n <<= 30
			case "MB":
				n <<= 20
			default:
				continue
			}
			m := registry.MemoryModule{Type: hardwareText(b.Kind), Slot: hardwareText(b.Slot), Bytes: n}
			if val, ok := strings.CutSuffix(b.Speed, " MHz"); ok {
				if v, err := strconv.Atoi(val); err == nil && v > 0 && v <= 100000 {
					m.ReportedMHz = v
				}
			}
			h.Modules = append(h.Modules, m)
		}
	}
	if h.MemoryType != "" || len(h.Modules) > 0 {
		h.MemorySource = "system_profiler"
	}
}

func applePower(text string) hardwareSample {
	s := hardwareSample{source: "powermetrics"}
	for _, line := range strings.Split(text, "\n") {
		name, raw, ok := strings.Cut(strings.TrimSpace(line), ":")
		if !ok {
			continue
		}
		fields := strings.Fields(raw)
		if len(fields) < 2 {
			continue
		}
		value, err := strconv.ParseFloat(fields[0], 64)
		if err != nil {
			continue
		}
		if name == "CPU Power" && fields[1] == "mW" && value > 0 {
			s.watts("cpu", value/1000)
			s.powerSource = "powermetrics"
		}
		if fields[1] != "MHz" || !validClock(value) {
			continue
		}
		switch name {
		case "CPU HW active frequency", "CPU active frequency":
			s.mean = value
		case "E-Cluster HW active frequency":
			s.clock("efficiency", value)
		case "P-Cluster HW active frequency":
			s.clock("performance", value)
		}
	}
	return s
}
