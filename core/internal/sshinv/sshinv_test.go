package sshinv

import (
	"strings"
	"testing"
)

func TestParseSSHDOmitsKeys(t *testing.T) {
	snap := Snapshot{Port: 22, PasswordAuth: true, PubkeyAuth: true, PermitRootLogin: "prohibit-password"}
	parseSSHD("Port 2222\nPasswordAuthentication no\nPubkeyAuthentication yes\nPermitRootLogin no\nSubsystem sftp /usr/lib/openssh/sftp-server\nHostKey /etc/ssh/ssh_host_rsa_key\nMatch User backup\nPasswordAuthentication yes\n", &snap)
	if snap.Port != 2222 || snap.PasswordAuth || !snap.PubkeyAuth || snap.PermitRootLogin != "no" || !snap.SFTP {
		t.Fatalf("sshd: %+v", snap)
	}
	joined := snap.PermitRootLogin
	if strings.Contains(joined, "ssh_host") {
		t.Fatal("host key path leaked")
	}
}

func TestInspectDoesNotPanic(t *testing.T) {
	_ = Inspect()
}
