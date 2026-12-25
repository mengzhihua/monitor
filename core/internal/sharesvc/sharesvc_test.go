package sharesvc

import "testing"

func TestParseSMBAndExports(t *testing.T) {
	shares := parseSMB(`
[global]
   workgroup = WORK
[homes]
[media]
   path = /volume1/media
[docs]
   path = /volume1/docs
`)
	if len(shares) != 2 || shares[0].Name != "media" || shares[0].Path != "/volume1/media" || shares[1].Name != "docs" {
		t.Fatalf("smb: %+v", shares)
	}
	exports := parseExports("# comment\n/srv/nfs 192.168.1.0/24(rw,sync)\n")
	if len(exports) != 1 || exports[0].Path != "/srv/nfs" || exports[0].Clients == "" {
		t.Fatalf("exports: %+v", exports)
	}
}

func TestInspectAlwaysListsServices(t *testing.T) {
	snap := Inspect("/data/files", "", []User{{Name: "alice", Role: "admin"}})
	if snap.FileRoot != "/data/files" || len(snap.Services) != 4 || len(snap.Users) != 1 {
		t.Fatalf("snapshot: %+v", snap)
	}
	if snap.Certificate.Configured {
		t.Fatal("empty cert should be unconfigured")
	}
}
