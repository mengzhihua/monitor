package storage

import "strings"

func parseMDStat(raw string) []Array {
	lines := strings.Split(raw, "\n")
	out := make([]Array, 0)
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if line == "" || strings.HasPrefix(line, "Personalities") || strings.HasPrefix(line, "unused") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 3 || !strings.HasPrefix(fields[0], "md") {
			continue
		}
		item := Array{Name: fields[0], State: fields[2]}
		start := 3
		if len(fields) > 3 && raidLevel(fields[3]) {
			item.Level = fields[3]
			start = 4
		}
		for _, field := range fields[start:] {
			name := field
			if cut := strings.IndexByte(name, '['); cut > 0 {
				name = name[:cut]
			}
			item.Devices = append(item.Devices, name)
		}
		if i+1 < len(lines) {
			item.Detail = strings.TrimSpace(lines[i+1])
		}
		out = append(out, item)
	}
	return out
}

func raidLevel(token string) bool {
	return strings.HasPrefix(token, "raid") || token == "linear" || token == "multipath" || token == "faulty"
}
