package collect

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"strconv"
	"sync"
	"time"
)

// Only the signed macOS framework binds these functions. Keeping the session
// independent of the loader lets every CI architecture exercise recovery.
type intelPowerGadget struct {
	sync.Mutex
	refs           int
	init, shutdown func() bool
	packages       func(*int32) bool
	maxFrequency   func(int32, *float64) bool
	cores          func(int32, *int32) bool
	sample         func(int32, *uint64) bool
	release        func(uint64) bool
	freq           func(uint64, uint64, *float64, *float64, *float64) bool
	coreFreq       func(uint64, uint64, int32, *float64, *float64, *float64) bool
	watt, dram     func(uint64, uint64, *float64, *float64) bool
	temp           func(uint64, *float64) bool
}

var errIntelMultiPackage = errors.New("multiple CPU packages")

// Inventory and live sampling share a single native session. Hold the lock
// through each operation and shut down only after the last user leaves.
func (p *intelPowerGadget) acquire() error {
	if p.refs == 0 {
		if !p.init() {
			return errors.New("PG_Initialize")
		}
		var count int32
		if !p.packages(&count) || count < 1 {
			p.shutdown()
			return errors.New("PG_GetNumPackages")
		}
		if count != 1 {
			p.shutdown()
			return errIntelMultiPackage
		}
	}
	p.refs++
	return nil
}

func (p *intelPowerGadget) drop() {
	p.refs--
	if p.refs == 0 {
		p.shutdown()
	}
}

func (p *intelPowerGadget) maxMHz(base int) int {
	p.Lock()
	defer p.Unlock()
	if p.maxFrequency == nil || p.acquire() != nil {
		return 0
	}
	defer p.drop()
	// XCPM's power limit changes with load and can fall below base clock.
	// Use the optional single-core turbo specification, never a sampled peak.
	var mhz float64
	if p.maxFrequency(0, &mhz) && validClock(mhz) && mhz >= float64(base) {
		return int(math.Round(mhz))
	}
	return 0
}

// Intel Power Gadget can temporarily lose access to its energy driver. Probe
// again on a later collector tick, with short waits during the first 30s.
// Persistent failures back off to at most one native call per minute.
type intelSampleRetry struct {
	since, next time.Time
	delay       time.Duration
}

func (r *intelSampleRetry) failed(now time.Time) {
	if r.since.IsZero() {
		r.since = now
	}
	if now.Sub(r.since) < 30*time.Second {
		r.delay = min(5*time.Second, r.delay+time.Second)
	} else {
		r.delay = min(time.Minute, r.delay*2)
	}
	r.next = now.Add(r.delay)
}

// All fields are protected by the device lock, including ownership of the
// baseline sample. Zero is not used as a sentinel for native sample IDs.
type intelSampler struct {
	device                  *intelPowerGadget
	retry                   intelSampleRetry
	cores                   int32
	prior                   uint64
	ready, acquired, closed bool
	failures                int
}

func (p *intelPowerGadget) sensor() *hardwareSensor {
	// Initializing the driver on the worker lets a transient startup failure
	// follow the same retry policy as a lost session.
	s := &intelSampler{device: p}
	return &hardwareSensor{read: s.read, close: s.close}
}

func (s *intelSampler) discard() {
	if s.ready {
		s.device.release(s.prior)
		s.ready = false
	}
}

func (s *intelSampler) reset() {
	s.discard()
	if s.acquired {
		s.device.drop()
		s.acquired = false
	}
}

func (s *intelSampler) close() {
	s.device.Lock()
	defer s.device.Unlock()
	s.closed = true
	s.reset()
}

func (s *intelSampler) failed(now time.Time, stage string) {
	s.discard()
	s.failures++
	s.retry.failed(now)
	if s.failures == 1 {
		slog.Warn("Intel Power Gadget sampling interrupted", "stage", stage, "retry_in", s.retry.delay)
	}
	// Avoid reopening the library for a single missed tick. Drop only our
	// reference; other collectors may still own samples from this session.
	if s.acquired && s.failures%3 == 0 {
		s.reset()
		if s.failures == 3 {
			slog.Warn("Intel Power Gadget sampler released for retry", "retry_in", s.retry.delay)
		}
	}
}

func (s *intelSampler) read(ctx context.Context, now time.Time) hardwareSample {
	p := s.device
	p.Lock()
	defer p.Unlock()
	if s.closed || ctx.Err() != nil || now.Before(s.retry.next) {
		return hardwareSample{}
	}
	if !s.acquired {
		if err := p.acquire(); err != nil {
			if err == errIntelMultiPackage {
				s.closed = true
				return hardwareSample{}
			}
			s.failed(now, err.Error())
			return hardwareSample{}
		}
		s.acquired = true
		if !p.cores(0, &s.cores) || s.cores > 256 || s.cores < 0 {
			s.cores = 0
		}
	}
	var next uint64
	if ctx.Err() != nil {
		s.failed(now, "timeout")
		return hardwareSample{}
	}
	if !p.sample(0, &next) {
		s.failed(now, "PG_ReadSample")
		return hardwareSample{}
	}
	var out hardwareSample
	if ctx.Err() == nil {
		out = s.measure(next)
	}
	if ctx.Err() != nil {
		p.release(next)
		s.failed(now, "timeout")
		return hardwareSample{}
	}
	if s.ready {
		s.discard()
		if s.failures > 0 && (validClock(out.mean) || len(out.cores) > 0 || len(out.power) > 0) {
			slog.Info("Intel Power Gadget sampling resumed", "failures", s.failures, "interruption", now.Sub(s.retry.since))
			s.retry = intelSampleRetry{}
			s.failures = 0
		}
	}
	s.prior, s.ready = next, true
	return out
}

// Temperature is instantaneous. Frequency and power require two valid samples
// in the same session, including after a timeout or a failed read.
func (s *intelSampler) measure(next uint64) hardwareSample {
	p := s.device
	const source = "Intel Power Gadget"
	out := hardwareSample{source: source, tempSource: source}
	if s.ready {
		var avg, lo, hi, w, j float64
		if p.freq(s.prior, next, &avg, &lo, &hi) {
			out.mean, out.minimum, out.maximum = avg, lo, hi
		}
		for i := int32(0); i < s.cores; i++ {
			if p.coreFreq(s.prior, next, i, &avg, &lo, &hi) {
				out.clock("cpu"+strconv.Itoa(int(i)), avg)
			}
		}
		if p.watt(s.prior, next, &w, &j) {
			out.watts("package", w)
		}
		if p.dram(s.prior, next, &w, &j) {
			out.watts("dram", w)
		}
		if len(out.power) > 0 {
			out.powerSource = source
		}
	}
	var temp float64
	if p.temp(next, &temp) {
		out.temp = temp
	}
	return out
}
