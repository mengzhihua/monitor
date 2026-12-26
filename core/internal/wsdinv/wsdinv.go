// Package wsdinv inventories the local WS-Discovery service.
package wsdinv

import (
	"os"
	"strings"
)

type Snapshot struct {
	Listening       bool   `json:"listening"`
	ListenAvailable bool   `json:"listen_available"`
	Engine          string `json:"engine,omitempty"`
	Hostname        string `json:"hostname,omitempty"`
	Workgroup       string `json:"workgroup,omitempty"`
	Reason          string `json:"reason,omitempty"`
}

func Inspect() Snapshot {
	listening, available := udpListenState(3702)
	out := Snapshot{Listening: listening, ListenAvailable: available}
	if raw := readFirst("/etc/wsdd.conf", "/etc/wsdd2.conf", "/etc/default/wsdd", "/etc/default/wsdd2"); raw != "" {
		parseWSD(raw, &out)
	}
	if out.Engine == "" {
		if _, err := os.Stat("/usr/sbin/wsdd"); err == nil {
			out.Engine = "wsdd"
		} else if _, err := os.Stat("/usr/sbin/wsdd2"); err == nil {
			out.Engine = "wsdd2"
		}
	}
	if !out.ListenAvailable {
		out.Reason = "当前平台无法读取 UDP 监听状态"
		return out
	}
	if !out.Listening && out.Hostname == "" && out.Workgroup == "" && out.Engine == "" {
		out.Reason = "未检测到本机 WS-Discovery 服务"
	}
	return out
}

func parseWSD(raw string, out *Snapshot) {
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			fields := strings.Fields(line)
			for i, field := range fields {
				if (field == "-n" || field == "--hostname") && i+1 < len(fields) && out.Hostname == "" {
					out.Hostname = strings.Trim(fields[i+1], `"'`)
				}
				if (field == "-w" || field == "--workgroup") && i+1 < len(fields) && out.Workgroup == "" {
					out.Workgroup = strings.Trim(fields[i+1], `"'`)
				}
			}
			continue
		}
		key = strings.ToLower(strings.TrimSpace(key))
		value = strings.Trim(strings.TrimSpace(value), `"'`)
		if strings.Contains(key, "password") || strings.Contains(key, "secret") {
			continue
		}
		switch key {
		case "hostname", "name", "netbios name":
			if out.Hostname == "" {
				out.Hostname = value
			}
		case "workgroup", "domain":
			if out.Workgroup == "" {
				out.Workgroup = value
			}
		case "wsdd_params", "wsdd2_params":
			parseWSD(value, out)
		}
	}
}

func readFirst(paths ...string) string {
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err == nil {
			return string(raw)
		}
	}
	return ""
}
