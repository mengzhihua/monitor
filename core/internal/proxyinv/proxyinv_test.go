package proxyinv

import "testing"

func TestParseNginxAndCaddy(t *testing.T) {
	nginx := parseNginx("site.conf", "server {\n  listen 443 ssl;\n  server_name nas.example.com;\n  location / {\n    proxy_pass http://127.0.0.1:19999;\n  }\n}\n")
	if len(nginx) != 1 || nginx[0].Name != "nas.example.com" || nginx[0].Listen[0] != "443" || nginx[0].Upstream[0] != "http://127.0.0.1:19999" {
		t.Fatalf("nginx: %+v", nginx)
	}
	caddy := parseCaddy("Caddyfile", "nas.example.com {\n  reverse_proxy 127.0.0.1:19999\n}\n")
	if len(caddy) != 1 || caddy[0].Name != "nas.example.com" || caddy[0].Upstream[0] != "127.0.0.1:19999" {
		t.Fatalf("caddy: %+v", caddy)
	}
	nested := parseCaddy("Caddyfile", "nas.example.com {\n  handle /api/* {\n    reverse_proxy 127.0.0.1:19999\n  }\n}\n")
	if len(nested) != 1 || nested[0].Name != "nas.example.com" || len(nested[0].Upstream) != 1 || nested[0].Upstream[0] != "127.0.0.1:19999" {
		t.Fatalf("nested caddy: %+v", nested)
	}
}

func TestInspectReturnsSlice(t *testing.T) {
	if Inspect().Sites == nil {
		t.Fatal("nil sites")
	}
}
