package snmpinv

import (
	"strings"
	"testing"
)

func TestParseSNMPDOmitsCommunity(t *testing.T) {
	location, contact := parseSNMPD("rocommunity public\nsysLocation rack-a\nsysContact noc@example.com\n")
	if location != "rack-a" || contact != "noc@example.com" {
		t.Fatalf("snmp: %s %s", location, contact)
	}
	if strings.Contains(location+contact, "public") {
		t.Fatal("community leaked")
	}
}

func TestInspectDoesNotPanic(t *testing.T) {
	_ = Inspect()
}

func TestUDPPortParsesPaddedHex(t *testing.T) {
	if udpPort("00000000:00A1") != 161 || udpPort("00000000000000000000000000000000:00A1") != 161 {
		t.Fatal("padded SNMP port was not recognized")
	}
}
