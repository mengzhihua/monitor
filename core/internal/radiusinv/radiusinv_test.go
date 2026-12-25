package radiusinv

import (
	"strings"
	"testing"
)

func TestParseClientsOmitsSecret(t *testing.T) {
	clients := parseClients("client localhost {\n  ipaddr = 127.0.0.1\n  secret = testing123\n}\nclient nas {\n  ipaddr = 192.168.1.10\n  secret = hidden\n}\n")
	if len(clients) != 2 || clients[0].Name != "localhost" || clients[0].Address != "127.0.0.1" || clients[1].Address != "192.168.1.10" {
		t.Fatalf("clients: %+v", clients)
	}
	joined := clients[0].Name + clients[0].Address + clients[1].Name + clients[1].Address
	if strings.Contains(joined, "testing123") || strings.Contains(joined, "hidden") {
		t.Fatal("secret leaked")
	}
}

func TestInspectReturnsSlice(t *testing.T) {
	if Inspect().Clients == nil {
		t.Fatal("nil clients")
	}
}
