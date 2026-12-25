package iscsi

import "testing"

func TestInspectReturnsSlice(t *testing.T) {
	if Inspect().Targets == nil {
		t.Fatal("nil targets")
	}
}
