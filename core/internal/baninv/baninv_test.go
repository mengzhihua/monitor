package baninv

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseJailsOmitsActions(t *testing.T) {
	jails, _ := parseJails("[DEFAULT]\nenabled = false\n[sshd]\nenabled = true\naction = iptables[secret]\n[nginx]\nenabled = false\n", "jail.local")
	if len(jails) != 2 || jails[0].Name != "sshd" || !jails[0].Enabled || jails[1].Name != "nginx" || jails[1].Enabled {
		t.Fatalf("jails: %+v", jails)
	}
	if strings.Contains(jails[0].Name+jails[0].Source, "secret") {
		t.Fatal("action leaked")
	}
}

func TestMergeKeepsEnabledWhenLaterFileOmitsIt(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "jail.conf"), "[sshd]\nenabled = true\n")
	writeFile(t, filepath.Join(root, "jail.local"), "[sshd]\nmaxretry = 3\n")
	snap := loadJails(root)
	if len(snap.Jails) != 1 || snap.Jails[0].Name != "sshd" || !snap.Jails[0].Enabled {
		t.Fatalf("merged jail: %+v", snap.Jails)
	}
}

func TestConfigFilesFollowFail2banPrecedence(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "jail.conf"), "[sshd]\nenabled = false\n")
	if err := os.Mkdir(filepath.Join(root, "jail.d"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "jail.d", "defaults-debian.conf"), "[sshd]\nenabled = true\n")
	writeFile(t, filepath.Join(root, "jail.local"), "[sshd]\nenabled = false\n")
	writeFile(t, filepath.Join(root, "jail.d", "override.local"), "[sshd]\nmaxretry = 5\n")
	files := configFiles(root)
	want := []string{
		filepath.Join(root, "jail.conf"),
		filepath.Join(root, "jail.d", "defaults-debian.conf"),
		filepath.Join(root, "jail.local"),
		filepath.Join(root, "jail.d", "override.local"),
	}
	if strings.Join(files, "\n") != strings.Join(want, "\n") {
		t.Fatalf("order: %v", files)
	}
	snap := loadJails(root)
	if len(snap.Jails) != 1 || snap.Jails[0].Enabled {
		t.Fatalf("jail.local should win over jail.d/*.conf: %+v", snap.Jails)
	}
}

func TestInspectReturnsSlice(t *testing.T) {
	if Inspect().Jails == nil {
		t.Fatal("nil jails")
	}
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}
