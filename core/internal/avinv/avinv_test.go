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

// macOS sockaddr_un paths are limited to 104 bytes, so mock sockets cannot live
// under the long per-test TempDir names.
func shortUnixSocket(t *testing.T, name string) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "av")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return filepath.Join(dir, name)
}

func TestUnixListeningRequiresLiveSocket(t *testing.T) {
	path := shortUnixSocket(t, "c.ctl")
	if unixListening(path) {
		t.Fatal("missing socket reported as listening")
	}
	if err := os.WriteFile(path, []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}
	if unixListening(path) {
		t.Fatal("stale socket file reported as listening")
	}
	live := shortUnixSocket(t, "c.live")
	ln, err := net.Listen("unix", live)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	if !unixListening(live) {
		t.Fatal("live unix listener not detected")
	}
}

func TestInspectDoesNotPanic(t *testing.T) {
	_ = Inspect()
}
