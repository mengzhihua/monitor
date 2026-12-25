package sshinv

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseSSHDOmitsKeys(t *testing.T) {
	state := sshdState{Snapshot: Snapshot{Port: 22, PasswordAuth: true, PubkeyAuth: true, PermitRootLogin: "prohibit-password"}}
	parseSSHD("Port 2222\nPasswordAuthentication no\nPubkeyAuthentication yes\nPermitRootLogin no\nSubsystem sftp /usr/lib/openssh/sftp-server\nHostKey /etc/ssh/ssh_host_rsa_key\nMatch User backup\nPasswordAuthentication yes\n", "sshd_config", &state, 0)
	snap := state.Snapshot
	if snap.Port != 2222 || snap.PasswordAuth || !snap.PubkeyAuth || snap.PermitRootLogin != "no" || !snap.SFTP {
		t.Fatalf("sshd: %+v", snap)
	}
	if strings.Contains(snap.PermitRootLogin, "ssh_host") {
		t.Fatal("host key path leaked")
	}
}

func TestSSHDDropInFirstValueAndInclude(t *testing.T) {
	dir := t.TempDir()
	dropIns := filepath.Join(dir, "sshd_config.d")
	if err := os.Mkdir(dropIns, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dropIns, "10-policy.conf"), []byte("PasswordAuthentication no\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dropIns, "90-defaults.conf"), []byte("PasswordAuthentication yes\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	main := filepath.Join(dir, "sshd_config")
	if err := os.WriteFile(main, []byte("Include "+filepath.Join(dropIns, "*.conf")+"\nPasswordAuthentication yes\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	snap := inspectPath(main)
	if snap.PasswordAuth {
		t.Fatalf("first obtained drop-in should disable password auth: %+v", snap)
	}

	if err := os.WriteFile(main, []byte("PasswordAuthentication yes\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	snap = inspectPath(main)
	if !snap.PasswordAuth {
		t.Fatalf("drop-ins must not apply without Include: %+v", snap)
	}

	if err := os.WriteFile(main, []byte("PasswordAuthentication yes\nInclude "+filepath.Join(dropIns, "*.conf")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	snap = inspectPath(main)
	if !snap.PasswordAuth {
		t.Fatalf("value obtained before Include should win: %+v", snap)
	}
}

func TestInspectDoesNotPanic(t *testing.T) {
	_ = Inspect()
}
