package cupsinv

import (
	"strings"
	"testing"
)

func TestParsePrintersOmitsURIPassword(t *testing.T) {
	printers := parsePrinters("<DefaultPrinter Office>\nDeviceURI smb://alice:secret@nas/Office\nInfo Front desk\n</Printer>\n<Printer USB>\nDeviceURI usb://HP/Laser\n</Printer>\n")
	if len(printers) != 2 || printers[0].Name != "Office" || !printers[0].Default || printers[0].Info != "Front desk" {
		t.Fatalf("printers: %+v", printers)
	}
	if strings.Contains(printers[0].URI, "secret") || strings.Contains(printers[0].URI, "alice") {
		t.Fatalf("credential leaked: %s", printers[0].URI)
	}
	if printers[1].Name != "USB" || printers[1].URI != "usb://HP/Laser" {
		t.Fatalf("usb printer: %+v", printers[1])
	}
}

func TestInspectReturnsSlice(t *testing.T) {
	if Inspect().Printers == nil {
		t.Fatal("nil printers")
	}
}
