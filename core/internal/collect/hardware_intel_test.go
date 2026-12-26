package collect

import (
	"context"
	"math"
	"slices"
	"testing"
	"time"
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
	ok := p.acquire() == nil // live sampler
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

func TestIntelSensorReconnect(t *testing.T) {
	var starts, stops, attempts int
	var released []uint64
	var pairs [][2]uint64
	var fail bool
	p := &intelPowerGadget{
		init:     func() bool { starts++; return starts != 1 },
		shutdown: func() bool { stops++; return true },
		packages: func(n *int32) bool { *n = 1; return true },
		cores:    func(int32, *int32) bool { return false },
		sample: func(_ int32, id *uint64) bool {
			*id = uint64(attempts)
			attempts++
			return !fail
		},
		release: func(id uint64) bool { released = append(released, id); return true },
		freq: func(a, b uint64, avg, lo, hi *float64) bool {
			pairs = append(pairs, [2]uint64{a, b})
			*avg = 2400
			return true
		},
		watt: func(a, b uint64, w, j *float64) bool { *w = 24; return true },
		dram: func(uint64, uint64, *float64, *float64) bool { return false },
		temp: func(_ uint64, temp *float64) bool { *temp = 62; return true },
	}
	sensor := p.sensor()
	start := time.Unix(1700000000, 0)
	read := func(sec int) hardwareSample {
		return sensor.read(t.Context(), start.Add(time.Duration(sec)*time.Second))
	}
	read(0)
	read(0)
	if starts != 1 || attempts != 0 || p.refs != 0 {
		t.Fatal("failed initialization bypassed backoff")
	}
	if s := read(1); s.temp != 62 || s.mean != 0 || s.power != nil {
		t.Fatal("first sample must only provide temperature")
	}
	if s := read(2); s.power["package"] != 24 || s.mean != 2400 {
		t.Fatal("initial pair unavailable")
	}
	fail = true
	for _, sec := range []int{3, 4, 5, 6} {
		if s := read(sec); s.mean != 0 || s.power != nil || s.temp != 0 {
			t.Fatal("replayed failed sample")
		}
	}
	if attempts != 5 || stops != 1 || p.refs != 0 {
		t.Fatalf("attempts %d stops %d refs %d", attempts, stops, p.refs)
	}
	fail = false
	read(8)
	if starts != 2 {
		t.Fatal("reopened before backoff expired")
	}
	if s := read(9); s.temp != 62 || s.mean != 0 || s.power != nil {
		t.Fatal("bridged two sessions")
	}
	if s := read(10); s.power["package"] != 24 || s.mean != 2400 {
		t.Fatal("no fresh delta after reconnect")
	}
	fail = true
	read(11)
	fail = false
	read(12)
	sensor.close()
	sensor.close()
	read(13)
	if starts != 3 || stops != 2 || p.refs != 0 || attempts != 9 ||
		!slices.Equal(released, []uint64{0, 1, 5, 6, 8}) || !slices.Equal(pairs, [][2]uint64{{0, 1}, {5, 6}}) {
		t.Fatalf("starts %d stops %d refs %d attempts %d releases %v pairs %v", starts, stops, p.refs, attempts, released, pairs)
	}
}

func TestIntelSensorExpiredReadAndSharedSession(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var stops, releases int
	p := &intelPowerGadget{
		init:     func() bool { return true },
		shutdown: func() bool { stops++; return true },
		packages: func(n *int32) bool { *n = 1; return true },
		cores:    func(int32, *int32) bool { return false },
		sample:   func(_ int32, id *uint64) bool { cancel(); return true },
		release:  func(uint64) bool { releases++; return true },
	}
	if err := p.acquire(); err != nil {
		t.Fatal(err)
	}
	sensor := p.sensor()
	start := time.Unix(1700000000, 0)
	sensor.read(ctx, start)
	if releases != 1 {
		t.Fatal("expired sample retained")
	}
	p.sample = func(int32, *uint64) bool { return false }
	sensor.read(t.Context(), start.Add(time.Second))
	sensor.read(t.Context(), start.Add(3*time.Second))
	sensor.close()
	if stops != 0 || p.refs != 1 || releases != 1 {
		t.Fatal("lost a shared session or released sample twice")
	}
	p.drop()
	if stops != 1 {
		t.Fatal("last owner did not shut down")
	}
}
