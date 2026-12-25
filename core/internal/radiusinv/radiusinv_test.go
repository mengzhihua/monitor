package radiusinv

import (
	"net"
	"os"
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

func TestParseClientsIPv6Addr(t *testing.T) {
	clients := parseClients("client v6 {\n  ipv6addr = 2001:db8::10\n  secret = hidden\n}\nclient dual {\n  ipv4addr = 192.0.2.8\n  ipv6addr = 2001:db8::20\n  secret = also-hidden\n}\n")
	if len(clients) != 2 || clients[0].Address != "2001:db8::10" || clients[1].Address != "192.0.2.8" {
		t.Fatalf("clients: %+v", clients)
	}
	joined := clients[0].Address + clients[1].Address + clients[0].Name + clients[1].Name
	if strings.Contains(joined, "hidden") {
		t.Fatal("secret leaked")
	}
}

func TestInspectReturnsSlice(t *testing.T) {
	snap := Inspect()
	if snap.Clients == nil {
		t.Fatal("nil clients")
	}
	if _, err := os.Stat("/proc/net/udp"); err == nil && !snap.ListenAvailable {
		t.Fatal("linux udp inspection should be available")
	}
}

func TestUDPListenStateDetectsLocalSocket(t *testing.T) {
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	port := conn.LocalAddr().(*net.UDPAddr).Port
	listening, available := udpListenState(port)
	if !available {
		t.Fatal("udp inspection unavailable")
	}
	if !listening {
		t.Fatalf("port %d not reported as listening", port)
	}
}

func TestUDPListenStateFallsBackWhenProcMissing(t *testing.T) {
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	port := conn.LocalAddr().(*net.UDPAddr).Port
	orig := procUDPPaths
	procUDPPaths = []string{"/no/such/udp", "/no/such/udp6"}
	defer func() { procUDPPaths = orig }()
	listening, available := udpListenState(port)
	if !available {
		t.Fatal("fallback inspection should be available")
	}
	if !listening {
		t.Fatalf("fallback missed listening port %d", port)
	}
}

func TestProcUDPHasPort(t *testing.T) {
	raw := []byte("  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode\n   0: 00000000:0714 00000000:0000 07 00000000:00000000 00:00000000 00000000     0        0 1 1 0000000000000000 0\n")
	if !procUDPHasPort(raw, 1812) {
		t.Fatal("expected port 1812")
	}
	if procUDPHasPort(raw, 1813) {
		t.Fatal("did not expect port 1813")
	}
}
