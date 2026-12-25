package sysloginv

import "testing"

func TestParseRsyslogForwards(t *testing.T) {
	forwards := parseRsyslog("*.* @@192.168.1.10:514\n*.* @log.example.com\n# *.* @@ignored\n")
	if len(forwards) != 2 || forwards[0] != "192.168.1.10:514" || forwards[1] != "log.example.com" {
		t.Fatalf("forwards: %v", forwards)
	}
}

func TestInspectReturnsSlice(t *testing.T) {
	if Inspect().Forwards == nil {
		t.Fatal("nil forwards")
	}
}
