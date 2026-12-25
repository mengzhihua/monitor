package mailinv

import (
	"strings"
	"testing"
)

func TestParsePostfixOmitsPasswords(t *testing.T) {
	hostname, domain, destinations := parsePostfix("myhostname = mail.example.com\nmydomain = example.com\nmydestination = $myhostname, localhost\nsmtp_sasl_password_maps = hash:/etc/postfix/sasl_passwd\n")
	if hostname != "mail.example.com" || domain != "example.com" || len(destinations) != 2 {
		t.Fatalf("postfix: %s %s %v", hostname, domain, destinations)
	}
	if strings.Contains(strings.Join(destinations, ","), "sasl") {
		t.Fatal("password map leaked")
	}
}

func TestInspectReturnsSlices(t *testing.T) {
	snap := Inspect()
	if snap.Destinations == nil || snap.Services == nil {
		t.Fatal("nil slices")
	}
}
