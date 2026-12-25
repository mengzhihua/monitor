// Package mailinv inventories the local mail server without credentials.
package mailinv

import (
	"os"
	"strings"
)

type Service struct {
	Name      string `json:"name"`
	Port      int    `json:"port"`
	Listening bool   `json:"listening"`
}

type Snapshot struct {
	Hostname     string    `json:"hostname,omitempty"`
	Domain       string    `json:"domain,omitempty"`
	Destinations []string  `json:"destinations"`
	Services     []Service `json:"services"`
	Reason       string    `json:"reason,omitempty"`
}

func Inspect() Snapshot {
	out := Snapshot{
		Destinations: []string{},
		Services: []Service{
			{Name: "smtp", Port: 25, Listening: tcpListening(25)},
			{Name: "submission", Port: 587, Listening: tcpListening(587)},
			{Name: "imap", Port: 143, Listening: tcpListening(143)},
			{Name: "imaps", Port: 993, Listening: tcpListening(993)},
		},
	}
	if raw, err := os.ReadFile("/etc/postfix/main.cf"); err == nil {
		out.Hostname, out.Domain, out.Destinations = parsePostfix(string(raw))
	}
	listening := false
	for _, service := range out.Services {
		if service.Listening {
			listening = true
			break
		}
	}
	if !listening && out.Hostname == "" && out.Domain == "" && len(out.Destinations) == 0 {
		out.Reason = "未检测到本机邮件服务"
	}
	return out
}

func parsePostfix(raw string) (string, string, []string) {
	hostname, domain := "", ""
	destinations := make([]string, 0)
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(strings.Split(line, "#")[0])
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.ToLower(strings.TrimSpace(key))
		value = strings.TrimSpace(value)
		switch key {
		case "myhostname":
			hostname = value
		case "mydomain":
			domain = value
		case "mydestination":
			for _, item := range strings.Split(value, ",") {
				item = strings.TrimSpace(item)
				if item != "" {
					destinations = append(destinations, item)
				}
			}
		}
	}
	return hostname, domain, destinations
}
