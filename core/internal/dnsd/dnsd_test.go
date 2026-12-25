package dnsd

import "testing"

func TestParseNamedZones(t *testing.T) {
	zones := parseNamed("zone \"example.com\" {\n  type master;\n};\nzone \"1.168.192.in-addr.arpa\" IN {\n};\n")
	if len(zones) != 2 || zones[0] != "example.com" {
		t.Fatalf("zones: %v", zones)
	}
}

func TestInspectReturnsSlice(t *testing.T) {
	if Inspect().Zones == nil {
		t.Fatal("nil zones")
	}
}
