// Package diskhealth decodes device readings for live charts and inventory snapshots.
package diskhealth

import (
	"strconv"
	"strings"
)

type Array struct {
	Name      string   `json:"name"`
	Level     string   `json:"level,omitempty"`
	State     string   `json:"state,omitempty"`
	Devices   []string `json:"devices,omitempty"`
	Detail    string   `json:"detail,omitempty"`
	ReadOnly  bool     `json:"read_only,omitempty"`
	Expected  int      `json:"expected,omitempty"`
	Active    int      `json:"active"`
	Failed    []string `json:"failed,omitempty"`
	Spares    []string `json:"spares,omitempty"`
	Operation string   `json:"operation,omitempty"`
	Progress  *float64 `json:"progress,omitempty"`
}

// ParseMDStat is shared by the live charts and the storage inventory. Keep
// a missing count distinct from a fully populated array (e.g. linear RAID).
func ParseMDStat(raw string) []Array {
	out := make([]Array, 0)
	var current *Array
	for line := range strings.SplitSeq(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "unused devices:") {
			current = nil
			continue
		}
		if name, rest, ok := strings.Cut(line, " : "); ok {
			current = nil
			if !strings.HasPrefix(name, "md") || strings.ContainsAny(name, "/ \\") {
				continue
			}
			fields := strings.Fields(rest)
			if len(fields) == 0 {
				continue
			}
			out = append(out, Array{Name: name, State: fields[0]})
			current = &out[len(out)-1]
			for _, f := range fields[1:] {
				dev, slot, member := strings.Cut(f, "[")
				switch {
				case member && dev != "" && strings.Contains(slot, "]"):
					current.Devices = append(current.Devices, dev)
					if strings.Contains(slot, "(F)") {
						current.Failed = append(current.Failed, dev)
					} else if strings.Contains(slot, "(S)") {
						current.Spares = append(current.Spares, dev)
					}
				case f == "(read-only)" || f == "(auto-read-only)":
					current.ReadOnly = true
				case strings.HasPrefix(f, "raid") || f == "linear" || f == "multipath" || f == "faulty":
					current.Level = f
				}
			}
		} else if current != nil {
			current.readDetail(line)
		}
	}
	return out
}

func (a *Array) readDetail(line string) {
	if strings.Contains(line, " blocks") {
		a.Detail = line
		for token := range strings.FieldsSeq(line) {
			if !strings.HasPrefix(token, "[") || !strings.HasSuffix(token, "]") {
				continue
			}
			raw := token[1 : len(token)-1]
			if total, active, ok := strings.Cut(raw, "/"); ok {
				n, err1 := strconv.Atoi(total)
				m, err2 := strconv.Atoi(active)
				if err1 == nil && err2 == nil && n > 0 && m >= 0 && m <= n {
					a.Expected, a.Active = n, m
				}
			} else if raw != "" && strings.Trim(raw, "U_") == "" {
				a.Expected, a.Active = len(raw), strings.Count(raw, "U")
			}
		}
		return
	}
	// The progress bar itself contains '=' signs. Read the action after it.
	if _, tail, ok := strings.Cut(line, "]"); ok {
		line = tail
	}
	action, rest, ok := strings.Cut(line, "=")
	if !ok {
		return
	}
	switch action = strings.TrimSpace(action); action {
	case "resync", "recovery", "reshape", "check", "repair":
		a.Operation = action
		if pct, _, ok := strings.Cut(rest, "%"); ok {
			if n, err := strconv.ParseFloat(strings.TrimSpace(pct), 64); err == nil && n >= 0 && n <= 100 {
				a.Progress = &n
			}
		}
	}
}
