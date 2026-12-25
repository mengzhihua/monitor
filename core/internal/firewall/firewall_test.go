package firewall

import "testing"

func TestParseLinesSkipsStatus(t *testing.T) {
	rules := parseLines("ufw", "Status: active\n\n[ 1] 22/tcp ALLOW IN Anywhere\n")
	if len(rules) != 1 || rules[0].Text != "[ 1] 22/tcp ALLOW IN Anywhere" {
		t.Fatalf("rules: %+v", rules)
	}
}

func TestInspectReturnsSlice(t *testing.T) {
	if Inspect().Rules == nil {
		t.Fatal("nil rules")
	}
}
