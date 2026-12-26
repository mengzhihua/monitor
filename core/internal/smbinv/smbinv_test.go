package smbinv

import (
	"strings"
	"testing"
)

func TestParseSMBReadsGlobalAndSharesWithoutSecrets(t *testing.T) {
	snap := Snapshot{Shares: []Share{}}
	parseSMB("[global]\nworkgroup = WORKGROUP\nnetbios name = NAS\nserver min protocol = SMB2\nserver signing = mandatory\nldap admin password = secret\n\n[homes]\npath = /home\n\n[media]\npath = /srv/media\nguest ok = yes\n", &snap)
	if snap.Workgroup != "WORKGROUP" || snap.ServerName != "NAS" || snap.MinProtocol != "SMB2" || snap.Signing != "mandatory" {
		t.Fatalf("global: %+v", snap)
	}
	if len(snap.Shares) != 1 || snap.Shares[0].Name != "media" || snap.Shares[0].Path != "/srv/media" || !snap.Shares[0].Guest {
		t.Fatalf("shares: %+v", snap.Shares)
	}
	if strings.Contains(snap.Workgroup, "secret") {
		t.Fatal("secret leaked")
	}
}

func TestInspectDoesNotPanic(t *testing.T) {
	_ = Inspect()
}
