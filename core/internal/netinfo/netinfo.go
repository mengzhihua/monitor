// Package netinfo inventories local network interfaces, gateway and DNS.
package netinfo

import (
	"bufio"
	"encoding/hex"
	"net"
	"os"
	"strings"

	gnet "github.com/shirou/gopsutil/v4/net"
)

type Iface struct {
	Name  string   `json:"name"`
	MAC   string   `json:"mac,omitempty"`
	Flags []string `json:"flags,omitempty"`
	Addrs []string `json:"addrs"`
	MTU   int      `json:"mtu,omitempty"`
}

type Snapshot struct {
	Interfaces []Iface  `json:"interfaces"`
	Gateway    string   `json:"gateway,omitempty"`
	DNS        []string `json:"dns"`
}

func Inspect() Snapshot {
	out := Snapshot{Interfaces: []Iface{}, DNS: []string{}}
	ifaces, err := gnet.Interfaces()
	if err == nil {
		for _, iface := range ifaces {
			item := Iface{Name: iface.Name, MAC: iface.HardwareAddr, Flags: iface.Flags, MTU: iface.MTU, Addrs: []string{}}
			for _, addr := range iface.Addrs {
				item.Addrs = append(item.Addrs, addr.Addr)
			}
			out.Interfaces = append(out.Interfaces, item)
		}
	}
	out.Gateway = gateway()
	out.DNS = dnsServers()
	return out
}

func gateway() string {
	raw, err := os.ReadFile("/proc/net/route")
	if err != nil {
		return ""
	}
	scanner := bufio.NewScanner(strings.NewReader(string(raw)))
	if scanner.Scan() {
		// header
	}
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 3 || fields[1] != "00000000" {
			continue
		}
		raw, err := hex.DecodeString(fields[2])
		if err != nil || len(raw) != 4 {
			continue
		}
		return net.IPv4(raw[3], raw[2], raw[1], raw[0]).String()
	}
	return ""
}

func dnsServers() []string {
	raw, err := os.ReadFile("/etc/resolv.conf")
	if err != nil {
		return []string{}
	}
	out := make([]string, 0)
	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == "nameserver" {
			out = append(out, fields[1])
		}
	}
	return out
}
