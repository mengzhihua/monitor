package dlnainv

import "testing"

func TestParseMiniDLNA(t *testing.T) {
	name, port, dirs := parseMiniDLNA("friendly_name=Living Room\nport=8201\nmedia_dir=A,/mnt/audio\nmedia_dir=/mnt/video\n")
	if name != "Living Room" || port != 8201 || len(dirs) != 2 || dirs[0] != "A,/mnt/audio" {
		t.Fatalf("dlna: %s %d %v", name, port, dirs)
	}
}

func TestInspectReturnsSlice(t *testing.T) {
	if Inspect().MediaDirs == nil {
		t.Fatal("nil media dirs")
	}
}
