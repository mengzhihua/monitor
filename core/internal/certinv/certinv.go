// Package certinv inventories local TLS certificates without private keys.
package certinv

import (
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Cert struct {
	Path     string `json:"path"`
	Subject  string `json:"subject,omitempty"`
	NotAfter int64  `json:"not_after,omitempty"`
	DaysLeft int    `json:"days_left,omitempty"`
}

type Snapshot struct {
	Certificates []Cert `json:"certificates"`
	Reason       string `json:"reason,omitempty"`
}

func Inspect() Snapshot {
	out := Snapshot{Certificates: []Cert{}}
	seen := map[string]bool{}
	for _, path := range configuredCerts() {
		addCert(path, seen, &out)
	}
	_ = filepath.Walk("/etc/letsencrypt/live", func(path string, info os.FileInfo, err error) error {
		if err != nil || info == nil || info.IsDir() {
			return nil
		}
		if info.Name() == "cert.pem" || info.Name() == "fullchain.pem" {
			addCert(path, seen, &out)
		}
		return nil
	})
	if len(out.Certificates) == 0 {
		out.Reason = "未检测到本机证书"
	}
	return out
}

func configuredCerts() []string {
	out := make([]string, 0)
	for _, dir := range []string{"/etc/nginx", "/etc/apache2", "/etc/httpd"} {
		_ = filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
			if err != nil || info == nil || info.IsDir() {
				return nil
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				return nil
			}
			out = append(out, parseCertPaths(string(raw))...)
			return nil
		})
	}
	return out
}

func parseCertPaths(raw string) []string {
	out := make([]string, 0)
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(strings.Split(line, "#")[0])
		fields := strings.Fields(strings.TrimSuffix(line, ";"))
		if len(fields) < 2 {
			continue
		}
		key := strings.ToLower(fields[0])
		if key != "ssl_certificate" && key != "sslcertificatefile" {
			continue
		}
		path := strings.Trim(fields[1], `"'`)
		if path == "" || strings.Contains(strings.ToLower(path), "privkey") || strings.Contains(strings.ToLower(filepath.Base(path)), "key") {
			continue
		}
		out = append(out, path)
	}
	return out
}

func addCert(path string, seen map[string]bool, out *Snapshot) {
	if path == "" || seen[path] {
		return
	}
	seen[path] = true
	raw, err := os.ReadFile(path)
	if err != nil {
		return
	}
	block, _ := pem.Decode(raw)
	if block == nil || block.Type != "CERTIFICATE" {
		return
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return
	}
	out.Certificates = append(out.Certificates, Cert{
		Path:     path,
		Subject:  cert.Subject.String(),
		NotAfter: cert.NotAfter.Unix(),
		DaysLeft: int(time.Until(cert.NotAfter).Hours() / 24),
	})
}
