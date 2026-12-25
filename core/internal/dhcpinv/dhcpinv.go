// Package dhcpinv inventories local DHCP ranges and leases.
package dhcpinv

import (
	"bufio"
	"os"
	"strings"
)

type Range struct {
	Source string `json:"source"`
	Subnet string `json:"subnet,omitempty"`
	Start  string `json:"start,omitempty"`
	End    string `json:"end,omitempty"`
}

type Lease struct {
	Address  string `json:"address"`
	Hostname string `json:"hostname,omitempty"`
	MAC      string `json:"mac,omitempty"`
}

type Snapshot struct {
	Ranges []Range `json:"ranges"`
	Leases []Lease `json:"leases"`
	Reason string  `json:"reason,omitempty"`
}

func Inspect() Snapshot {
	out := Snapshot{Ranges: []Range{}, Leases: []Lease{}}
	if raw, err := os.ReadFile("/etc/dhcp/dhcpd.conf"); err == nil {
		out.Ranges = append(out.Ranges, parseDHCPD(string(raw))...)
	}
	for _, path := range []string{"/etc/dnsmasq.conf"} {
		if raw, err := os.ReadFile(path); err == nil {
			out.Ranges = append(out.Ranges, parseDnsmasq(path, string(raw))...)
		}
	}
	if entries, err := os.ReadDir("/etc/dnsmasq.d"); err == nil {
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			path := "/etc/dnsmasq.d/" + entry.Name()
			if raw, err := os.ReadFile(path); err == nil {
				out.Ranges = append(out.Ranges, parseDnsmasq(path, string(raw))...)
			}
		}
	}
	out.Leases = append(out.Leases, parseDHCPLeases(readFile("/var/lib/dhcp/dhcpd.leases"))...)
	out.Leases = append(out.Leases, parseDnsmasqLeases(readFile("/var/lib/misc/dnsmasq.leases"))...)
	if len(out.Ranges) == 0 && len(out.Leases) == 0 {
		out.Reason = "未找到 DHCP 配置或租约"
	}
	return out
}

func parseDHCPD(raw string) []Range {
	out := make([]Range, 0)
	subnet := ""
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(strings.Split(line, "#")[0])
		fields := strings.Fields(strings.TrimSuffix(line, ";"))
		if len(fields) >= 2 && fields[0] == "subnet" {
			subnet = fields[1]
		}
		if len(fields) >= 3 && fields[0] == "range" {
			start, end := fields[1], fields[2]
			if fields[1] == "dynamic-bootp" && len(fields) >= 4 {
				start, end = fields[2], fields[3]
			}
			out = append(out, Range{Source: "dhcpd", Subnet: subnet, Start: start, End: end})
		}
	}
	return out
}

func parseDnsmasq(source, raw string) []Range {
	out := make([]Range, 0)
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(strings.Split(line, "#")[0])
		if !strings.HasPrefix(line, "dhcp-range=") {
			continue
		}
		value := strings.TrimPrefix(line, "dhcp-range=")
		parts := strings.Split(value, ",")
		item := Range{Source: source}
		if len(parts) >= 1 {
			item.Start = parts[0]
		}
		if len(parts) >= 2 {
			item.End = parts[1]
		}
		out = append(out, item)
	}
	return out
}

func parseDHCPLeases(raw string) []Lease {
	out := make([]Lease, 0)
	var current Lease
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "lease ") {
			current = Lease{Address: strings.TrimSuffix(strings.TrimPrefix(line, "lease "), " {")}
		}
		if strings.HasPrefix(line, "hardware ethernet ") {
			current.MAC = strings.TrimSuffix(strings.TrimPrefix(line, "hardware ethernet "), ";")
		}
		if strings.HasPrefix(line, "client-hostname ") {
			current.Hostname = strings.Trim(strings.TrimSuffix(strings.TrimPrefix(line, "client-hostname "), ";"), `"`)
		}
		if line == "}" && current.Address != "" {
			out = append(out, current)
			current = Lease{}
			if len(out) >= 200 {
				break
			}
		}
	}
	return out
}

func parseDnsmasqLeases(raw string) []Lease {
	out := make([]Lease, 0)
	scanner := bufio.NewScanner(strings.NewReader(raw))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 3 {
			continue
		}
		item := Lease{MAC: fields[1], Address: fields[2]}
		if len(fields) >= 4 && fields[3] != "*" {
			item.Hostname = fields[3]
		}
		out = append(out, item)
		if len(out) >= 200 {
			break
		}
	}
	return out
}

func readFile(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(raw)
}
