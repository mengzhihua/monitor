package mariadbinv

import (
	"net"
	"os"
	"path/filepath"
	"testing"
)

func TestParseMyCnfReadsListenSettingsWithoutSecrets(t *testing.T) {
	snap := Snapshot{Port: 3306}
	parseMyCnf("[client]\npassword = secret\n\n[mysqld]\nport = 3307\nbind-address = 127.0.0.1\nsocket = /run/mysqld/mysqld.sock\ndatadir = /var/lib/mysql\nssl-key = /etc/mysql/server.key\n", &snap)
	if snap.Port != 3307 || snap.BindAddress != "127.0.0.1" || snap.Socket != "/run/mysqld/mysqld.sock" || snap.DataDir != "/var/lib/mysql" {
		t.Fatalf("cnf: %+v", snap)
	}
}

// macOS sockaddr_un paths are limited to 104 bytes, so mock sockets cannot live
// under the long per-test TempDir names.
func shortUnixSocket(t *testing.T, name string) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "mdb")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return filepath.Join(dir, name)
}

func TestApplyListenKeepsTCPStatusSeparateFromSocket(t *testing.T) {
	stale := shortUnixSocket(t, "stale.sock")
	if err := os.WriteFile(stale, []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}
	snap := Snapshot{Port: 1, Socket: stale}
	applyListen(&snap)
	if snap.Listening != tcpListening(1) {
		t.Fatalf("tcp listening changed: %+v", snap)
	}
	if snap.SocketListening {
		t.Fatal("stale socket path reported as listening")
	}

	live := shortUnixSocket(t, "live.sock")
	ln, err := net.Listen("unix", live)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	snap = Snapshot{Port: 1, Socket: live}
	applyListen(&snap)
	if snap.Listening != tcpListening(1) {
		t.Fatalf("live socket changed tcp listening: %+v", snap)
	}
	if !snap.SocketListening {
		t.Fatal("live unix socket not detected")
	}
}

func TestUnixListeningRequiresLiveSocket(t *testing.T) {
	path := shortUnixSocket(t, "missing.sock")
	if unixListening(path) {
		t.Fatal("missing socket reported as listening")
	}
	if err := os.WriteFile(path, []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}
	if unixListening(path) {
		t.Fatal("stale socket file reported as listening")
	}
}

func TestInspectDoesNotPanic(t *testing.T) {
	_ = Inspect()
}
