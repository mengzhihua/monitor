package webinv

import "testing"

func TestParseNginxReadsRootAndSkipsKeys(t *testing.T) {
	sites := parseNginx("server {\n listen 80;\n server_name nas.local;\n root /var/www/html;\n ssl_certificate_key /etc/nginx/secret.key;\n}\n")
	if len(sites) != 1 || sites[0].Name != "nas.local" || sites[0].Root != "/var/www/html" || len(sites[0].Listen) != 1 {
		t.Fatalf("nginx: %+v", sites)
	}
}

func TestParseApacheReadsDocumentRoot(t *testing.T) {
	sites := parseApache("<VirtualHost *:80>\nServerName web.local\nDocumentRoot /var/www/web\nSSLCertificateKeyFile /etc/ssl/secret.key\n</VirtualHost>\n")
	if len(sites) != 1 || sites[0].Name != "web.local" || sites[0].Root != "/var/www/web" {
		t.Fatalf("apache: %+v", sites)
	}
}

func TestInspectDoesNotPanic(t *testing.T) {
	_ = Inspect()
}
