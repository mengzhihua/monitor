// Package vpninv inventories local WireGuard and OpenVPN configuration names.
package vpninv

import (
	"os"
	"path/filepath"
	"strings"
)

type Tunnel struct {
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	Source string `json:"source,omitempty"`
}

type Snapshot struct {
	Tunnels []Tunnel `json:"tunnels"`
	Reason  string   `json:"reason,omitempty"`
}

func Inspect() Snapshot {
	out := Snapshot{Tunnels: []Tunnel{}}
	out.Tunnels = append(out.Tunnels, listConfs("/etc/wireguard", "wireguard")...)
	out.Tunnels = append(out.Tunnels, listConfs("/etc/openvpn", "openvpn")...)
	out.Tunnels = append(out.Tunnels, listConfs("/etc/openvpn/server", "openvpn")...)
	out.Tunnels = append(out.Tunnels, listConfs("/etc/openvpn/client", "openvpn")...)
	if len(out.Tunnels) == 0 {
		out.Reason = "未找到 WireGuard 或 OpenVPN 配置"
	}
	return out
}

func listConfs(dir, kind string) []Tunnel {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	out := make([]Tunnel, 0)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if kind == "wireguard" && !strings.HasSuffix(name, ".conf") {
			continue
		}
		if kind == "openvpn" && !strings.HasSuffix(name, ".conf") && !strings.HasSuffix(name, ".ovpn") {
			continue
		}
		out = append(out, Tunnel{Name: strings.TrimSuffix(strings.TrimSuffix(name, ".conf"), ".ovpn"), Kind: kind, Source: filepath.Join(dir, name)})
	}
	return out
}
