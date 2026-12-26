// Package smbinv inventories the local SMB service without credentials.
package smbinv

import (
	"os"
	"strings"
)

type Share struct {
	Name  string `json:"name"`
	Path  string `json:"path,omitempty"`
	Guest bool   `json:"guest,omitempty"`
}

type Snapshot struct {
	Listening   bool    `json:"listening"`
	NetBIOS     bool    `json:"netbios"`
	Workgroup   string  `json:"workgroup,omitempty"`
	ServerName  string  `json:"server_name,omitempty"`
	MinProtocol string  `json:"min_protocol,omitempty"`
	MaxProtocol string  `json:"max_protocol,omitempty"`
	Signing     string  `json:"signing,omitempty"`
	Shares      []Share `json:"shares"`
	Reason      string  `json:"reason,omitempty"`
}

func Inspect() Snapshot {
	out := Snapshot{
		Listening: tcpListening(445),
		NetBIOS:   tcpListening(139),
		Shares:    []Share{},
	}
	raw := readFirst("/etc/samba/smb.conf", "/etc/smb.conf")
	if raw != "" {
		parseSMB(raw, &out)
	}
	if !out.Listening && !out.NetBIOS && out.Workgroup == "" && len(out.Shares) == 0 {
		out.Reason = "未检测到本机 SMB 服务"
	}
	return out
}

func parseSMB(raw string, out *Snapshot) {
	section := ""
	var current *Share
	flush := func() {
		if current != nil {
			out.Shares = append(out.Shares, *current)
			current = nil
		}
	}
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			flush()
			section = strings.TrimSpace(line[1 : len(line)-1])
			if section != "" && !strings.EqualFold(section, "global") && !strings.EqualFold(section, "homes") && !strings.EqualFold(section, "printers") {
				current = &Share{Name: section}
			}
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.ToLower(strings.TrimSpace(key))
		value = strings.TrimSpace(value)
		if secretKey(key) {
			continue
		}
		if strings.EqualFold(section, "global") || section == "" {
			switch key {
			case "workgroup":
				out.Workgroup = value
			case "netbios name":
				out.ServerName = value
			case "server min protocol", "min protocol":
				out.MinProtocol = value
			case "server max protocol", "max protocol":
				out.MaxProtocol = value
			case "server signing", "signing":
				out.Signing = value
			}
			continue
		}
		if current == nil {
			continue
		}
		switch key {
		case "path":
			current.Path = value
		case "guest ok", "public":
			current.Guest = yes(value)
		}
	}
	flush()
}

func secretKey(key string) bool {
	return strings.Contains(key, "password") || strings.Contains(key, "passwd") || strings.Contains(key, "secret")
}

func yes(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "yes", "true", "on", "1":
		return true
	default:
		return false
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
