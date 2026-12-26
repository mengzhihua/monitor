package tminv

import "testing"

func TestParseAFPTimeMachineShares(t *testing.T) {
	targets, enabled := parseAFP("[Global]\ntime machine = yes\n\n[Backup]\npath = /srv/tm\ntime machine = yes\n\n[Media]\npath = /srv/media\n")
	if !enabled || len(targets) != 1 || targets[0].Name != "Backup" || targets[0].Path != "/srv/tm" {
		t.Fatalf("afp: enabled=%v targets=%+v", enabled, targets)
	}
}

func TestParseSMBTimeMachineShares(t *testing.T) {
	targets, enabled := parseSMB("[global]\nfruit:time machine = yes\n\n[TM]\npath = /srv/tm\nfruit:time machine = yes\nldap admin password = secret\n\n[media]\npath = /srv/media\n")
	if !enabled || len(targets) != 1 || targets[0].Name != "TM" || targets[0].Protocol != "smb" {
		t.Fatalf("smb: enabled=%v targets=%+v", enabled, targets)
	}
}

func TestInspectDoesNotPanic(t *testing.T) {
	_ = Inspect()
}
