// Package snmpinv inventories local SNMP daemon settings without community strings.
package snmpinv

import (
	"bufio"
	"os"
	"strconv"
	"strings"
)

type Snapshot struct {
	Listening bool   `json:"listening"`
	Location  string `json:"location,omitempty"`
	Contact   string `json:"contact,omitempty"`
	Reason    string `json:"reason,omitempty"`
}

func Inspect() Snapshot {
	out := Snapshot{Listening: udpListening(161)}
	raw, err := os.ReadFile("/etc/snmp/snmpd.conf")
	if err != nil {
		if !out.Listening {
			out.Reason = "未找到 snmpd 配置，且本机 161 端口未监听"
		}
		return out
	}
	out.Location, out.Contact = parseSNMPD(string(raw))
	return out
}

func parseSNMPD(raw string) (string, string) {
	location, contact := "", ""
	scanner := bufio.NewScanner(strings.NewReader(raw))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		switch strings.ToLower(fields[0]) {
		case "syslocation":
			location = strings.Join(fields[1:], " ")
		case "syscontact":
			contact = strings.Join(fields[1:], " ")
		}
	}
	return location, contact
}

func udpListening(port int) bool {
	for _, path := range []string{"/proc/net/udp", "/proc/net/udp6"} {
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		scanner := bufio.NewScanner(strings.NewReader(string(raw)))
		if scanner.Scan() {
		}
		for scanner.Scan() {
			fields := strings.Fields(scanner.Text())
			if len(fields) < 2 {
				continue
			}
			if udpPort(fields[1]) == port {
				return true
			}
		}
	}
	return false
}

func udpPort(local string) int {
	_, portHex, ok := strings.Cut(local, ":")
	if !ok {
		return -1
	}
	port, err := strconv.ParseInt(portHex, 16, 32)
	if err != nil {
		return -1
	}
	return int(port)
}
