package tminv

import "testing"

func TestParseAFPTimeMachineShares(t *testing.T) {
	targets, enabled := parseAFP("[Global]\ntime machine = yes\n\n[Backup]\npath = /srv/tm\ntime machine = yes\n\n[Media]\npath = /srv/media\n")
	if !enabled || len(targets) != 2 || targets[0].Name != "Backup" || targets[0].Path != "/srv/tm" || targets[1].Name != "Media" || targets[1].Path != "/srv/media" {
		t.Fatalf("afp: enabled=%v targets=%+v", enabled, targets)
	}
}

func TestParseSMBTimeMachineShares(t *testing.T) {
	targets, enabled := parseSMB("[global]\nfruit:time machine = yes\n\n[TM]\npath = /srv/tm\nfruit:time machine = yes\nldap admin password = secret\n\n[media]\npath = /srv/media\n")
	if !enabled || len(targets) != 2 || targets[0].Name != "TM" || targets[0].Protocol != "smb" || targets[1].Name != "media" || targets[1].Path != "/srv/media" {
		t.Fatalf("smb: enabled=%v targets=%+v", enabled, targets)
	}
}

func TestParseAFPGlobalInheritanceAndOverrides(t *testing.T) {
	inherited, enabled := parseAFP("[Global]\ntime machine = yes\n\n[Backup]\npath = /srv/backup\n")
	if !enabled || len(inherited) != 1 || inherited[0].Name != "Backup" || inherited[0].Path != "/srv/backup" {
		t.Fatalf("afp inherit: enabled=%v targets=%+v", enabled, inherited)
	}
	disabled, enabled := parseAFP("[Global]\ntime machine = yes\n\n[Backup]\npath = /srv/backup\n\n[Media]\npath = /srv/media\ntime machine = no\n")
	if !enabled || len(disabled) != 1 || disabled[0].Name != "Backup" {
		t.Fatalf("afp disable: enabled=%v targets=%+v", enabled, disabled)
	}
	shareOnly, enabled := parseAFP("[Backup]\npath = /srv/backup\ntime machine = yes\n\n[Media]\npath = /srv/media\n")
	if !enabled || len(shareOnly) != 1 || shareOnly[0].Name != "Backup" {
		t.Fatalf("afp share-only: enabled=%v targets=%+v", enabled, shareOnly)
	}
}

func TestParseSMBGlobalInheritanceAndOverrides(t *testing.T) {
	inherited, enabled := parseSMB("[global]\nfruit:time machine = yes\n\n[Backup]\npath = /srv/backup\n")
	if !enabled || len(inherited) != 1 || inherited[0].Name != "Backup" || inherited[0].Path != "/srv/backup" {
		t.Fatalf("smb inherit: enabled=%v targets=%+v", enabled, inherited)
	}
	disabled, enabled := parseSMB("[global]\nfruit:time machine = yes\n\n[Backup]\npath = /srv/backup\n\n[media]\npath = /srv/media\nfruit:time machine = no\n")
	if !enabled || len(disabled) != 1 || disabled[0].Name != "Backup" {
		t.Fatalf("smb disable: enabled=%v targets=%+v", enabled, disabled)
	}
	shareOnly, enabled := parseSMB("[Backup]\npath = /srv/backup\nfruit:time machine = yes\n\n[media]\npath = /srv/media\n")
	if !enabled || len(shareOnly) != 1 || shareOnly[0].Name != "Backup" {
		t.Fatalf("smb share-only: enabled=%v targets=%+v", enabled, shareOnly)
	}
}

func TestInspectDoesNotPanic(t *testing.T) {
	_ = Inspect()
}
