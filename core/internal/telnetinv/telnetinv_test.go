package telnetinv

import "testing"

func TestParseXinetdEnabled(t *testing.T) {
	if parseXinetdEnabled("service telnet\n{\n  disable = yes\n}\n") {
		t.Fatal("expected disabled")
	}
	if !parseXinetdEnabled("service telnet\n{\n  disable = no\n}\n") {
		t.Fatal("expected enabled")
	}
}

func TestParseInetd(t *testing.T) {
	enabled, found := parseInetd("#telnet stream tcp nowait root /usr/sbin/tcpd in.telnetd\n")
	if !found || enabled {
		t.Fatalf("commented inetd: enabled=%v found=%v", enabled, found)
	}
	enabled, found = parseInetd("telnet stream tcp nowait root /usr/sbin/tcpd in.telnetd\n")
	if !found || !enabled {
		t.Fatalf("active inetd: enabled=%v found=%v", enabled, found)
	}
}

func TestInspectDoesNotPanic(t *testing.T) {
	_ = Inspect()
}
