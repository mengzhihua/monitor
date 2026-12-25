package avinv

import (
	"net"
	"os"
	"path/filepath"
	"testing"
)

func TestParseClamd(t *testing.T) {
	snap := Snapshot{}
	parseClamd("LocalSocket /var/run/clamav/clamd.ctl\nTCPSocket 3310\n", &snap)
	if snap.Socket != "/var/run/clamav/clamd.ctl" || snap.Port != 3310 {
		t.Fatalf("clamd: %+v", snap)
	}
}

func TestParseFreshclamDir(t *testing.T) {
	if got := parseFreshclamDir("DatabaseDirectory /var/lib/clamav\n"); got != "/var/lib/clamav" {
		t.Fatalf("dir: %s", got)
	}
}

func TestUnixListeningRequiresLiveSocket(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "clamd.ctl")
	if unixListening(path) {
		t.Fatal("missing socket reported as listening")
	}
	if err := os.WriteFile(path, []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}
	if unixListening(path) {
		t.Fatal("stale socket file reported as listening")
	}
	ln, err := net.Listen("unix", path+".live")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	if !unixListening(path + ".live") {
		t.Fatal("live unix listener not detected")
	}
}

func TestInspectDoesNotPanic(t *testing.T) {
	_ = Inspect()
}
