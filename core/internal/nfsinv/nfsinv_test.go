package nfsinv

import "testing"

func TestParseNFSConfVersions(t *testing.T) {
	got := parseNFSConf("[nfsd]\nvers3 = y\nvers4 = y\nvers4.1 = n\nvers4.2 = y\n")
	if len(got) != 3 || got[0] != "3" || got[1] != "4" || got[2] != "4.2" {
		t.Fatalf("versions: %v", got)
	}
}

func TestParseExports(t *testing.T) {
	got := parseExports("/srv/nfs 192.168.1.0/24(rw,sync)\n# comment\n/srv/media *(ro)\n")
	if len(got) != 2 || got[0].Path != "/srv/nfs" || got[1].Clients != "*(ro)" {
		t.Fatalf("exports: %+v", got)
	}
}

func TestInspectDoesNotPanic(t *testing.T) {
	_ = Inspect()
}
