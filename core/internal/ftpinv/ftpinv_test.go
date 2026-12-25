package ftpinv

import "testing"

func TestParseVSFTPD(t *testing.T) {
	snap := Snapshot{Port: 21}
	parseVSFTPD("listen_port=2121\nanonymous_enable=YES\nssl_enable=YES\nlocal_root=/srv/ftp\n", &snap)
	if snap.Port != 2121 || !snap.Anonymous || !snap.TLS || snap.Root != "/srv/ftp" {
		t.Fatalf("vsftpd: %+v", snap)
	}
}

func TestInspectDoesNotPanic(t *testing.T) {
	_ = Inspect()
}
