package collect

import (
	"math"
	"testing"
)

func TestIntelMaxFrequency(t *testing.T) {
	var starts, stops int
	p := &intelPowerGadget{
		init:     func() bool { starts++; return true },
		shutdown: func() bool { stops++; return true },
		packages: func(n *int32) bool { *n = 1; return true },
	}
	if p.maxMHz(2600) != 0 || starts != 0 {
		t.Fatal("a missing optional symbol must leave the sensor untouched")
	}
	var value float64
	p.maxFrequency = func(socket int32, mhz *float64) bool { *mhz = value; return socket == 0 }
	for _, value = range []float64{1900, 0, math.NaN(), math.Inf(1)} {
		if got := p.maxMHz(2600); got != 0 || p.refs != 0 || stops != starts {
			t.Fatalf("invalid maximum %g produced %d MHz or leaked a session", value, got)
		}
	}
	value = 4500
	p.maxFrequency = func(_ int32, mhz *float64) bool { *mhz = value; return false }
	if p.maxMHz(2600) != 0 {
		t.Fatal("trusted a failed native read")
	}
	p.maxFrequency = func(_ int32, mhz *float64) bool { *mhz = value; return true }
	p.packages = func(n *int32) bool { *n = 2; return true }
	if p.maxMHz(2600) != 0 || stops != starts {
		t.Fatal("used a single package on a multi-socket host")
	}
	p.packages = func(n *int32) bool { *n = 1; return true }
	p.Lock()
	ok := p.acquire() // live sampler
	p.Unlock()
	before := starts
	if !ok || p.maxMHz(2600) != 4500 || starts != before || stops != before-1 || p.refs != 1 {
		t.Fatal("inventory interrupted live readings")
	}
	p.Lock()
	p.drop()
	p.Unlock()
	if stops != starts || p.refs != 0 {
		t.Fatal("sampler session leaked")
	}
}
