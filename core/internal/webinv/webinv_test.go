package webinv

import "testing"

func TestParseNginxReadsRootAndSkipsKeys(t *testing.T) {
	sites := parseNginx("server {\n listen 80;\n server_name nas.local;\n root /var/www/html;\n ssl_certificate_key /etc/nginx/secret.key;\n}\n")
	if len(sites) != 1 || sites[0].Name != "nas.local" || sites[0].Root != "/var/www/html" || len(sites[0].Listen) != 1 {
		t.Fatalf("nginx: %+v", sites)
	}
}

func TestParseNginxKeepsServerRootOverLocationRoot(t *testing.T) {
	sites := parseNginx("server {\n listen 80;\n server_name nas.local;\n root /srv/site;\n location /assets {\n  root /srv/assets;\n }\n}\n")
	if len(sites) != 1 || sites[0].Root != "/srv/site" {
		t.Fatalf("nginx nested root: %+v", sites)
	}
}

func TestParseNginxUsesLocationRootWhenServerHasNone(t *testing.T) {
	sites := parseNginx("server {\n listen 80;\n server_name nas.local;\n location / {\n  root /srv/only;\n }\n}\n")
	if len(sites) != 1 || sites[0].Root != "/srv/only" {
		t.Fatalf("nginx location fallback: %+v", sites)
	}
}

func TestParseApacheReadsDocumentRoot(t *testing.T) {
	sites := parseApache("<VirtualHost *:80>\nServerName web.local\nDocumentRoot /var/www/web\nSSLCertificateKeyFile /etc/ssl/secret.key\n</VirtualHost>\n")
	if len(sites) != 1 || sites[0].Name != "web.local" || sites[0].Root != "/var/www/web" || len(sites[0].Listen) != 1 || sites[0].Listen[0] != "*:80" {
		t.Fatalf("apache: %+v", sites)
	}
}

func TestParseApacheReadsVirtualHostListenAddresses(t *testing.T) {
	sites := parseApache("<VirtualHost *:8080 [2001:db8::1]:8443>\nServerName web.local\nDocumentRoot /var/www/web\n</VirtualHost>\n")
	if len(sites) != 1 || len(sites[0].Listen) != 2 || sites[0].Listen[0] != "*:8080" || sites[0].Listen[1] != "[2001:db8::1]:8443" {
		t.Fatalf("apache listen: %+v", sites)
	}
}

func TestInspectDoesNotPanic(t *testing.T) {
	_ = Inspect()
}
