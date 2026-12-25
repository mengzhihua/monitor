package accounts

import "testing"

func TestParsePasswdAndGroup(t *testing.T) {
	users, err := parsePasswd("root:x:0:0:root:/root:/bin/bash\nalice:x:1000:1000::/home/alice:/bin/sh\n")
	if err != nil || len(users) != 2 || users[1].Name != "alice" || users[1].Home != "/home/alice" {
		t.Fatalf("users: %+v %v", users, err)
	}
	groups, err := parseGroup("sudo:x:27:alice,bob\nusers:x:100:\n")
	if err != nil || len(groups) != 2 || len(groups[0].Members) != 2 || groups[1].Members == nil {
		t.Fatalf("groups: %+v %v", groups, err)
	}
}

func TestInspectReturnsSlices(t *testing.T) {
	snap := Inspect()
	if snap.Users == nil || snap.Groups == nil {
		t.Fatalf("nil slices: %+v", snap)
	}
}
