package tftpinv

import (
	"net"
	"os"
	"testing"
)

func TestParseTFTPDDirectory(t *testing.T) {
	if got := parseTFTPD("TFTP_USERNAME=\"tftp\"\nTFTP_DIRECTORY=\"/srv/tftp\"\n"); got != "/srv/tftp" {
		t.Fatalf("root: %s", got)
	}
}

func TestInspectDoesNotPanic(t *testing.T) {
	snap := Inspect()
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
	raw := []byte("  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode\n   0: 00000000:0045 00000000:0000 07 00000000:00000000 00:00000000 00000000     0        0 1 1 0000000000000000 0\n")
	if !procUDPHasPort(raw, 69) {
		t.Fatal("expected port 69")
	}
	if procUDPHasPort(raw, 70) {
		t.Fatal("did not expect port 70")
	}
}
