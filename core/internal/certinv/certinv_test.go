package certinv

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestParseCertPathsSkipsPrivateKeys(t *testing.T) {
	paths := parseCertPaths("ssl_certificate /etc/nginx/certs/site.pem;\nssl_certificate_key /etc/nginx/certs/site.key;\nSSLCertificateFile /etc/apache2/ssl/site.crt\nSSLCertificateKeyFile /etc/apache2/ssl/site.key\n")
	if len(paths) != 2 || paths[0] != "/etc/nginx/certs/site.pem" || paths[1] != "/etc/apache2/ssl/site.crt" {
		t.Fatalf("paths: %v", paths)
	}
	joined := strings.Join(paths, " ")
	if strings.Contains(joined, ".key") || strings.Contains(joined, "privkey") {
		t.Fatal("private key path leaked")
	}
}

func TestInspectReturnsSlice(t *testing.T) {
	if Inspect().Certificates == nil {
		t.Fatal("nil certificates")
	}
}

func TestCertJSONKeepsZeroDaysLeft(t *testing.T) {
	raw, err := json.Marshal(Cert{Path: "/tmp/cert.pem", DaysLeft: 0})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"days_left":0`) {
		t.Fatalf("json: %s", raw)
	}
}
