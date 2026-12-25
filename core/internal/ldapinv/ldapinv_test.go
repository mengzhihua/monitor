package ldapinv

import (
	"strings"
	"testing"
)

func TestParseSlapdOmitsPassword(t *testing.T) {
	suffixes := parseSlapd("suffix \"dc=example,dc=com\"\nrootpw secret\n")
	if len(suffixes) != 1 || suffixes[0] != "dc=example,dc=com" {
		t.Fatalf("suffixes: %v", suffixes)
	}
	if strings.Contains(strings.Join(suffixes, ","), "secret") {
		t.Fatal("password leaked")
	}
}

func TestInspectReturnsSlice(t *testing.T) {
	if Inspect().Suffixes == nil {
		t.Fatal("nil suffixes")
	}
}

func TestUniqueSuffixes(t *testing.T) {
	got := unique([]string{"dc=example,dc=com", "dc=example,dc=com", ""})
	if len(got) != 1 || got[0] != "dc=example,dc=com" {
		t.Fatalf("unique: %v", got)
	}
}
