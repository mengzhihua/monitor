package collect

import (
	"context"
	"math"
	"os"
	"os/exec"
	"strconv"
	"sync"
	"time"

	"github.com/mengzhihua/monitor/core/internal/registry"
)

// Intel Power Gadget is optional. Load only Intel's signed framework, from
// the system location. Never install a driver or enable exclusive PMU access.
const pgLibrary = "/Library/Frameworks/IntelPowerGadget.framework/Versions/A/IntelPowerGadget"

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

var pg intelPowerGadget
var pgAvailable = sync.OnceValue(func() bool {
	info, err := os.Lstat(pgLibrary)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0022 != 0 {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if exec.CommandContext(ctx, "/usr/bin/codesign", "--verify", "--strict", `-R=anchor apple generic and identifier "com.intel.framework.PowerGadget" and certificate leaf[subject.OU] = "Z3L495V9L4"`, pgLibrary).Run() != nil {
		return false
	}
	return bindHardwareLibrary(pgLibrary, map[string]any{
		"PG_Initialize": &pg.init, "PG_Shutdown": &pg.shutdown, "PG_GetNumPackages": &pg.packages, "PG_GetNumCores": &pg.cores,
		"PG_ReadSample": &pg.sample, "PGSample_Release": &pg.release, "PGSample_GetIAFrequency": &pg.freq,
		"PGSample_GetIACoreFrequency": &pg.coreFreq, "PGSample_GetPackagePower": &pg.watt,
		"PGSample_GetDRAMPower": &pg.dram, "PGSample_GetPackageTemperature": &pg.temp,
		"PG_GetIAMaxFrequency": &pg.maxFrequency,
	}, "PG_GetIAMaxFrequency")
})

// Inventory and live sampling share a single native session. Hold the lock
// through each operation and shut down only after the last user leaves.
func (p *intelPowerGadget) acquire() bool {
	if p.refs == 0 {
		if !p.init() {
			return false
		}
		var count int32
		if !p.packages(&count) || count != 1 {
			p.shutdown()
			return false
		}
	}
	p.refs++
	return true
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
	if p.maxFrequency == nil || !p.acquire() {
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

func macProcessorInfo(h *registry.Hardware) {
	if pgAvailable() {
		h.MaxMHz = pg.maxMHz(h.BaseMHz)
	}
}

func macProcessorSensor(_ *registry.Hardware) *hardwareSensor {
	if !pgAvailable() {
		return nil
	}
	pg.Lock()
	defer pg.Unlock()
	if !pg.acquire() {
		return nil
	}
	var cores int32
	if !pg.cores(0, &cores) || cores > 256 {
		cores = 0
	}
	var prior uint64
	ready := pg.sample(0, &prior)
	var retry intelSampleRetry
	return &hardwareSensor{
		read: func(_ context.Context, now time.Time) hardwareSample {
			pg.Lock()
			defer pg.Unlock()
			const source = "Intel Power Gadget"
			s := hardwareSample{source: source, tempSource: source}
			if now.Before(retry.next) {
				return s
			}
			var next uint64
			if !pg.sample(0, &next) {
				// A failed native read must not bridge two unrelated sample windows.
				if ready {
					pg.release(prior)
					ready = false
				}
				retry.failed(now)
				return s
			}
			retry = intelSampleRetry{}
			if ready {
				var avg, lo, hi, w, j float64
				if pg.freq(prior, next, &avg, &lo, &hi) {
					s.mean, s.minimum, s.maximum = avg, lo, hi
				}
				for i := int32(0); i < cores; i++ {
					if pg.coreFreq(prior, next, i, &avg, &lo, &hi) {
						s.clock("cpu"+strconv.Itoa(int(i)), avg)
					}
				}
				if pg.watt(prior, next, &w, &j) {
					s.watts("package", w)
				}
				if pg.dram(prior, next, &w, &j) {
					s.watts("dram", w)
				}
				if len(s.power) > 0 {
					s.powerSource = source
				}
				pg.release(prior)
			}
			var temp float64
			if pg.temp(next, &temp) {
				s.temp = temp
			}
			prior, ready = next, true
			return s
		},
		close: func() {
			pg.Lock()
			defer pg.Unlock()
			if ready {
				pg.release(prior)
			}
			pg.drop()
		},
	}
}
