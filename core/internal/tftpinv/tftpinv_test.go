package tftpinv

import "testing"

func TestParseTFTPDDirectory(t *testing.T) {
	if got := parseTFTPD("TFTP_USERNAME=\"tftp\"\nTFTP_DIRECTORY=\"/srv/tftp\"\n"); got != "/srv/tftp" {
		t.Fatalf("root: %s", got)
	}
}

func TestInspectDoesNotPanic(t *testing.T) {
	_ = Inspect()
}
