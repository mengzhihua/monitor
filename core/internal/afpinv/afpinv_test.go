package afpinv

import "testing"

func TestParseAFPShares(t *testing.T) {
	shares := parseAFP("[Global]\n  mimic model = RackMac\n[Homes]\n  path = /home\n[Media]\n  path = /data/media\n")
	if len(shares) != 2 || shares[1].Name != "Media" || shares[1].Path != "/data/media" {
		t.Fatalf("shares: %+v", shares)
	}
}

func TestInspectReturnsSlice(t *testing.T) {
	if Inspect().Shares == nil {
		t.Fatal("nil shares")
	}
}
