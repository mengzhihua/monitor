// Package cupsinv inventories local CUPS printers without credentials.
package cupsinv

import (
	"bufio"
	"net/url"
	"os"
	"strings"
)

type Printer struct {
	Name    string `json:"name"`
	URI     string `json:"uri,omitempty"`
	Info    string `json:"info,omitempty"`
	Default bool   `json:"default,omitempty"`
}

type Snapshot struct {
	Listening bool      `json:"listening"`
	Printers  []Printer `json:"printers"`
	Reason    string    `json:"reason,omitempty"`
}

func Inspect() Snapshot {
	out := Snapshot{Listening: tcpListening(631), Printers: []Printer{}}
	if raw, err := os.ReadFile("/etc/cups/printers.conf"); err == nil {
		out.Printers = parsePrinters(string(raw))
	}
	if !out.Listening && len(out.Printers) == 0 {
		out.Reason = "未检测到本机打印服务"
	}
	return out
}

func parsePrinters(raw string) []Printer {
	out := make([]Printer, 0)
	var current *Printer
	scanner := bufio.NewScanner(strings.NewReader(raw))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "<") && strings.HasSuffix(line, ">") {
			if current != nil {
				out = append(out, *current)
			}
			current = parsePrinterHeader(line)
			continue
		}
		if current == nil {
			continue
		}
		key, value, ok := strings.Cut(line, " ")
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		switch strings.ToLower(key) {
		case "deviceuri":
			current.URI = sanitizeURI(value)
		case "info":
			current.Info = value
		}
	}
	if current != nil {
		out = append(out, *current)
	}
	return out
}

func parsePrinterHeader(line string) *Printer {
	inner := strings.TrimSpace(line[1 : len(line)-1])
	fields := strings.Fields(inner)
	if len(fields) < 2 {
		return nil
	}
	kind := strings.ToLower(fields[0])
	if kind != "printer" && kind != "defaultprinter" {
		return nil
	}
	return &Printer{Name: strings.Join(fields[1:], " "), Default: kind == "defaultprinter"}
}

func sanitizeURI(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.User == nil {
		return raw
	}
	parsed.User = nil
	return parsed.String()
}
