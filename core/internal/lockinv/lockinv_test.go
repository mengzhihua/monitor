package lockinv

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseFaillock(t *testing.T) {
	snap := Snapshot{}
	parseFaillock("deny = 5\nunlock_time = 600\nfail_interval = 900\n", &snap)
	if snap.Deny != 5 || snap.UnlockTime != 600 || snap.FailInterval != 900 {
		t.Fatalf("faillock: %+v", snap)
	}
}

func TestParsePAMIgnoresCommentedModules(t *testing.T) {
	engine, args := parsePAM("# auth required pam_faillock.so preauth deny=5\nauth required pam_unix.so\n")
	if engine != "" || len(args) != 0 {
		t.Fatalf("commented pam: engine=%s args=%v", engine, args)
	}
}

func TestParsePAMReadsTally2Args(t *testing.T) {
	engine, args := parsePAM("auth required pam_tally2.so deny=5 unlock_time=600\n")
	if engine != "tally2" || args["deny"] != 5 || args["unlock_time"] != 600 {
		t.Fatalf("tally2: engine=%s args=%v", engine, args)
	}
}

func TestInspectUsesActivePAMArgs(t *testing.T) {
	dir := t.TempDir()
	pam := filepath.Join(dir, "common-auth")
	if err := os.WriteFile(pam, []byte("# auth required pam_tally2.so deny=3\nauth required pam_tally2.so deny=5 unlock_time=600\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	snap := inspectPaths(filepath.Join(dir, "missing-faillock.conf"), []string{pam})
	if !snap.Enabled || snap.Engine != "tally2" || snap.Deny != 5 || snap.UnlockTime != 600 {
		t.Fatalf("inspect: %+v", snap)
	}
}

func TestInspectDoesNotMixFaillockConfIntoTally2(t *testing.T) {
	dir := t.TempDir()
	conf := filepath.Join(dir, "faillock.conf")
	pam := filepath.Join(dir, "system-auth")
	if err := os.WriteFile(conf, []byte("deny = 3\nunlock_time = 60\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pam, []byte("auth required pam_tally2.so deny=5 unlock_time=600\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	snap := inspectPaths(conf, []string{pam})
	if !snap.Enabled || snap.Engine != "tally2" || snap.Deny != 5 || snap.UnlockTime != 600 {
		t.Fatalf("mixed engines: %+v", snap)
	}
}

func TestInspectDoesNotPanic(t *testing.T) {
	_ = Inspect()
}
