package ldapinv

import (
	"encoding/base64"
	"net"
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

func TestParseSlapdKeepsQuotedSpaces(t *testing.T) {
	suffixes := parseSlapd("suffix \"o=Example Company,c=US\"\n")
	if len(suffixes) != 1 || suffixes[0] != "o=Example Company,c=US" {
		t.Fatalf("suffixes: %v", suffixes)
	}
}

func TestParseLDIFDecodesBase64Suffix(t *testing.T) {
	encoded := base64.StdEncoding.EncodeToString([]byte("dc=example,dc=com"))
	suffixes := parseLDIFSuffixes("olcSuffix:: " + encoded + "\n")
	if len(suffixes) != 1 || suffixes[0] != "dc=example,dc=com" {
		t.Fatalf("suffixes: %v", suffixes)
	}
}

func TestParseLDIFPlainSuffix(t *testing.T) {
	suffixes := parseLDIFSuffixes("olcSuffix: dc=example,dc=com\n")
	if len(suffixes) != 1 || suffixes[0] != "dc=example,dc=com" {
		t.Fatalf("suffixes: %v", suffixes)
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

func TestTCPListeningDetectsLocalBinds(t *testing.T) {
	assertListening(t, "127.0.0.1:0")
	if ln, err := net.Listen("tcp", "[::1]:0"); err == nil {
		port := ln.Addr().(*net.TCPAddr).Port
		ok := tcpListening(port)
		_ = ln.Close()
		if !ok {
			t.Fatal("IPv6 loopback listener was not detected")
		}
	}
	if host := firstNonLoopbackIPv4(); host != "" {
		assertListening(t, net.JoinHostPort(host, "0"))
	}
}

func assertListening(t *testing.T, addr string) {
	t.Helper()
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ok := tcpListening(port)
	_ = ln.Close()
	if !ok {
		t.Fatalf("listener on %s was not detected", addr)
	}
}

func firstNonLoopbackIPv4() string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return ""
	}
	for _, addr := range addrs {
		network, ok := addr.(*net.IPNet)
		if !ok || network.IP == nil || network.IP.IsLoopback() {
			continue
		}
		if ip := network.IP.To4(); ip != nil {
			return ip.String()
		}
	}
	return ""
}
