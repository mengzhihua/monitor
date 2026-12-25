package ddns

import (
	"strings"
	"testing"
)

func TestParseRedactsSecrets(t *testing.T) {
	client := parse("ddclient", "/etc/ddclient.conf", "protocol=cloudflare\nlogin=user@example.com\npassword=super-secret\nhostname=nas.example.com\n")
	if client.Provider != "cloudflare" || len(client.Hosts) != 2 {
		t.Fatalf("client: %+v", client)
	}
	joined := strings.Join(client.Hosts, ",")
	if strings.Contains(joined, "super-secret") || strings.Contains(client.Provider, "super-secret") {
		t.Fatal("secret leaked")
	}
}

func TestInspectReturnsSlice(t *testing.T) {
	if Inspect().Clients == nil {
		t.Fatal("nil clients")
	}
}
