package storage

import "testing"

func TestUSBReturnsSlice(t *testing.T) {
	if USB() == nil {
		t.Fatal("nil usb list")
	}
}
