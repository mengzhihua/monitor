package webdavinv

import "testing"

func TestParseApacheRoot(t *testing.T) {
	roots := parseApacheRoot("Alias /webdav /srv/webdav\nDav On\n")
	if len(roots) != 1 || roots[0] != "/srv/webdav" {
		t.Fatalf("roots: %v", roots)
	}
}

func TestParseNginxRoot(t *testing.T) {
	roots := parseNginxRoot("location /dav {\n  dav_methods PUT DELETE;\n  root /srv/dav;\n}\n")
	if len(roots) != 1 || roots[0] != "/srv/dav" {
		t.Fatalf("roots: %v", roots)
	}
}

func TestInspectReturnsSlice(t *testing.T) {
	if Inspect().Roots == nil {
		t.Fatal("nil roots")
	}
}
