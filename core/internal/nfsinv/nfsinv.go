// Package nfsinv inventories the local NFS service.
package nfsinv

import (
	"os"
	"path/filepath"
	"strings"
)

type Export struct {
	Path    string `json:"path"`
	Clients string `json:"clients,omitempty"`
}

type Snapshot struct {
	Listening bool     `json:"listening"`
	Rpcbind   bool     `json:"rpcbind"`
	Versions  []string `json:"versions"`
	Exports   []Export `json:"exports"`
	Reason    string   `json:"reason,omitempty"`
}

func Inspect() Snapshot {
	out := Snapshot{
		Listening: tcpListening(2049),
		Rpcbind:   tcpListening(111),
		Versions:  []string{},
		Exports:   []Export{},
	}
	if raw, err := os.ReadFile("/etc/nfs.conf"); err == nil {
		out.Versions = parseNFSConf(string(raw))
	}
	out.Exports = append(out.Exports, parseExports(readFile("/etc/exports"))...)
	matches, _ := filepath.Glob("/etc/exports.d/*.exports")
	for _, path := range matches {
		out.Exports = append(out.Exports, parseExports(readFile(path))...)
	}
	if !out.Listening && !out.Rpcbind && len(out.Exports) == 0 {
		out.Reason = "未检测到本机 NFS 服务"
	}
	return out
}

func parseNFSConf(raw string) []string {
	section := ""
	enabled := map[string]bool{}
	order := []string{"vers3", "vers4", "vers4.1", "vers4.2"}
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.ToLower(strings.TrimSpace(line[1 : len(line)-1]))
			continue
		}
		if section != "nfsd" {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.ToLower(strings.TrimSpace(key))
		if key == "vers3" || key == "vers4" || key == "vers4.1" || key == "vers4.2" {
			enabled[key] = yes(value)
		}
	}
	out := make([]string, 0)
	for _, key := range order {
		if enabled[key] {
			out = append(out, strings.TrimPrefix(key, "vers"))
		}
	}
	return out
}

func parseExports(raw string) []Export {
	out := make([]Export, 0)
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		item := Export{Path: fields[0]}
		if len(fields) > 1 {
			item.Clients = strings.Join(fields[1:], " ")
		}
		out = append(out, item)
	}
	return out
}

func yes(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "yes", "true", "on", "1", "y":
		return true
	default:
		return false
	}
}

func readFile(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(raw)
}
