// Package sharesvc inventories local file-sharing services and share definitions.
package sharesvc

import (
	"bufio"
	"crypto/x509"
	"encoding/pem"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

type Service struct {
	Name      string `json:"name"`
	Port      int    `json:"port"`
	Listening bool   `json:"listening"`
}

type Share struct {
	FilePath string `json:"file_path,omitempty"`
	Name     string `json:"name"`
	Path     string `json:"path,omitempty"`
}

type Export struct {
	FilePath string `json:"file_path,omitempty"`
	Path     string `json:"path"`
	Clients  string `json:"clients,omitempty"`
}

type User struct {
	Name string `json:"name"`
	Role string `json:"role"`
}

type Certificate struct {
	Configured bool   `json:"configured"`
	Subject    string `json:"subject,omitempty"`
	NotAfter   int64  `json:"not_after,omitempty"`
	DaysLeft   int    `json:"days_left,omitempty"`
	Error      string `json:"error,omitempty"`
}

type Snapshot struct {
	FileRoot    string      `json:"file_root"`
	Services    []Service   `json:"services"`
	SMBShares   []Share     `json:"smb_shares"`
	NFSExports  []Export    `json:"nfs_exports"`
	Users       []User      `json:"users"`
	Certificate Certificate `json:"certificate"`
}

func Inspect(fileRoot, certFile string, users []User) Snapshot {
	return Snapshot{
		FileRoot:    fileRoot,
		Services:    services(),
		SMBShares:   parseSMB(readFile("/etc/samba/smb.conf")),
		NFSExports:  parseExports(readFile("/etc/exports")),
		Users:       users,
		Certificate: certInfo(certFile),
	}
}

func services() []Service {
	ports := []struct {
		name string
		port int
	}{{"smb", 445}, {"nfs", 2049}, {"ftp", 21}, {"webdav", 5005}}
	out := make([]Service, 0, len(ports))
	for _, item := range ports {
		conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(item.port)), 200*time.Millisecond)
		listening := err == nil
		if conn != nil {
			_ = conn.Close()
		}
		out = append(out, Service{Name: item.name, Port: item.port, Listening: listening})
	}
	return out
}

func parseSMB(raw string) []Share {
	out := make([]Share, 0)
	var current *Share
	scanner := bufio.NewScanner(strings.NewReader(raw))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			name := strings.TrimSpace(line[1 : len(line)-1])
			if current != nil {
				out = append(out, *current)
			}
			current = nil
			if name != "" && !strings.EqualFold(name, "global") && !strings.EqualFold(name, "homes") && !strings.EqualFold(name, "printers") {
				current = &Share{Name: name}
			}
			continue
		}
		if current == nil {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if ok && strings.EqualFold(strings.TrimSpace(key), "path") {
			current.Path = strings.TrimSpace(value)
		}
	}
	if current != nil {
		out = append(out, *current)
	}
	return out
}

func parseExports(raw string) []Export {
	out := make([]Export, 0)
	scanner := bufio.NewScanner(strings.NewReader(raw))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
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

func certInfo(path string) Certificate {
	if path == "" {
		return Certificate{}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return Certificate{Configured: true, Error: "无法读取证书"}
	}
	block, _ := pem.Decode(raw)
	if block == nil {
		return Certificate{Configured: true, Error: "证书不是 PEM"}
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return Certificate{Configured: true, Error: "无法解析证书"}
	}
	left := int(time.Until(cert.NotAfter).Hours() / 24)
	return Certificate{Configured: true, Subject: cert.Subject.String(), NotAfter: cert.NotAfter.Unix(), DaysLeft: left}
}

func readFile(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(raw)
}
