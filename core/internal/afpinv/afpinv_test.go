package afpinv

import (
	"net"
	"testing"
)

func TestParseAFPShares(t *testing.T) {
	shares := parseAFP("[Global]\n  mimic model = RackMac\n[Homes]\n  path = /home\n[Media]\n  path = /data/media\n")
	if len(shares) != 2 || shares[1].Name != "Media" || shares[1].Path != "/data/media" {
		t.Fatalf("shares: %+v", shares)
	}
}

func TestInspectReturnsSlice(t *testing.T) {
	if Inspect().Shares == nil {
		t.Fatal("nil shares")
	}
}

func TestTCPListeningDetectsLocalBinds(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ok := tcpListening(port)
	_ = ln.Close()
	if !ok {
		t.Fatal("loopback AFP listener was not detected")
	}
	if host := firstNonLoopbackIPv4(); host != "" {
		ln, err := net.Listen("tcp", net.JoinHostPort(host, "0"))
		if err != nil {
			t.Fatal(err)
		}
		port := ln.Addr().(*net.TCPAddr).Port
		ok := tcpListening(port)
		_ = ln.Close()
		if !ok {
			t.Fatalf("LAN listener on %s was not detected", host)
		}
	}
}

func firstNonLoopbackIPv4() string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return ""
	}
	for _, addr := range addrs {
		network, ok := addr.(*net.IPNet)
		if !ok || network.IP == nil || network.IP.IsLoopback() {
			continue
		}
		if ip := network.IP.To4(); ip != nil {
			return ip.String()
		}
	}
	return ""
}
