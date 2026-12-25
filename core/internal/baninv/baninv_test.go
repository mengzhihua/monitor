package baninv

import (
	"strings"
	"testing"
)

func TestParseJailsOmitsActions(t *testing.T) {
	jails := parseJails("[DEFAULT]\nenabled = false\n[sshd]\nenabled = true\naction = iptables[secret]\n[nginx]\nenabled = false\n", "jail.local")
	if len(jails) != 2 || jails[0].Name != "sshd" || !jails[0].Enabled || jails[1].Name != "nginx" || jails[1].Enabled {
		t.Fatalf("jails: %+v", jails)
	}
	if strings.Contains(jails[0].Name+jails[0].Source, "secret") {
		t.Fatal("action leaked")
	}
}

func TestInspectReturnsSlice(t *testing.T) {
	if Inspect().Jails == nil {
		t.Fatal("nil jails")
	}
}
