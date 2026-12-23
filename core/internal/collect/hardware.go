package collect

import (
	"context"
	"math"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/mengzhihua/monitor/core/internal/registry"
	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/mem"
)

// HostHardware is captured before publishing the host or starting collectors.
// cpu.Info().Mhz is intentionally unused: on several OSes it is a constant.
func HostHardware() *registry.Hardware {
	h := &registry.Hardware{}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if vm, err := mem.VirtualMemoryWithContext(ctx); err == nil {
		h.MemoryBytes = vm.Total
	}
	h.LogicalCPUs, _ = cpu.CountsWithContext(ctx, true)
	h.PhysicalCores, _ = cpu.CountsWithContext(ctx, false)
	if h.LogicalCPUs <= 0 {
		h.LogicalCPUs = runtime.NumCPU()
	}
	if h.PhysicalCores < 0 || h.PhysicalCores > h.LogicalCPUs {
		h.PhysicalCores = 0
	}
	detectPlatformHardware(ctx, h)
	h.CPUModel = hardwareText(h.CPUModel)
	h.Machine = hardwareText(h.Machine)
	if h.CPUModel == "" {
		if items, err := cpu.InfoWithContext(ctx); err == nil {
			for _, item := range items {
				if name := hardwareText(item.ModelName); name != "" {
					h.CPUModel = name
					break
				}
			}
		}
	}
	return h
}

func hardwareText(v string) string {
	v = strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(v, ""))), " ")
	switch strings.ToLower(v) {
	case "unknown", "none", "not specified", "default string", "system product name", "to be filled by o.e.m.", "n/a":
		return ""
	}
	if s := []rune(v); len(s) > 120 {
		return string(s[:120])
	}
	return v
}

// The cpu collector drives these optional probes. They have no independent
// access to the network or TSDB and cannot disable normal usage collection.
type hardwareSensor struct {
	background bool
	pending    *hardwareRead
	read       func(context.Context, time.Time) hardwareSample
	close      func()
	interval   time.Duration
	last       time.Time
}

type hardwareSample struct {
	source, powerSource, tempSource string
	mean, minimum, maximum, temp    float64
	cores                           map[string]float64
	power                           map[string]float64
}

func validClock(v float64) bool { return v > 0 && v <= 100000 }
func (s *hardwareSample) clock(id string, mhz float64) {
	if !validClock(mhz) {
		return
	}
	if s.cores == nil {
		s.cores = make(map[string]float64)
	}
	s.cores[id] = mhz
}

func (s *hardwareSample) watts(id string, w float64) {
	if w < 0 || w > 1000000 || math.IsNaN(w) {
		return
	}
	if s.power == nil {
		s.power = make(map[string]float64)
	}
	s.power[id] = w
}

func (s *hardwareSample) frequencies() map[string]float64 {
	if !validClock(s.mean) && len(s.cores) > 0 {
		total, low, high := 0.0, math.Inf(1), 0.0
		for _, v := range s.cores {
			total += v
			low = min(low, v)
			high = max(high, v)
		}
		s.mean, s.minimum, s.maximum = total/float64(len(s.cores)), low, high
	}
	if !validClock(s.mean) {
		return nil
	}
	values := map[string]float64{"average": s.mean}
	if validClock(s.minimum) && s.minimum <= s.mean {
		values["min"] = s.minimum
	}
	if validClock(s.maximum) && s.maximum >= s.mean {
		values["max"] = s.maximum
	}
	return values
}

var hardwareNames = map[string]string{
	"average": "Average", "min": "Minimum", "max": "Maximum", "package": "CPU package", "system": "System load",
	"dram": "DRAM", "battery_charge": "Battery charging", "battery_discharge": "Battery discharging",
	"cpu": "CPU", "efficiency": "Efficiency cluster", "performance": "Performance cluster",
}

func recordHardware(reg *registry.Registry, now time.Time, id, title, units, source string, priority int, values map[string]float64) {
	if len(values) == 0 {
		return
	}
	chart, ok := reg.Chart(id)
	if !ok {
		chart = reg.AddChart(&registry.Chart{ID: id, Family: "hardware", Title: title, Units: units, Type: registry.Line,
			Priority: priority, Plugin: "system", Module: "cpu", Labels: map[string]string{"source": source}})
	} else if chart.LabelsSnapshot()["source"] != source {
		chart.MergeLabels(map[string]string{"source": source})
	}
	// A transient read failure leaves a gap, never a zero or a repeated sample.
	var newIDs []string
	for key := range values {
		if chart.Dimension(key) == nil {
			newIDs = append(newIDs, key)
		}
	}
	sort.Slice(newIDs, func(i, j int) bool {
		a, b := newIDs[i], newIDs[j]
		if strings.HasPrefix(a, "cpu") && strings.HasPrefix(b, "cpu") && len(a) != len(b) {
			return len(a) < len(b)
		}
		return a < b
	})
	for _, key := range newIDs {
		name := hardwareNames[key]
		if strings.HasPrefix(key, "cpu") {
			if n, err := strconv.Atoi(key[3:]); err == nil {
				name = "CPU " + strconv.Itoa(n)
			}
		}
		if name == "" {
			name = key
		}
		chart.AddDimension(&registry.Dimension{ID: key, Name: name})
	}
	_ = reg.Collect(id, now, values)
}

// A native sensor can remain blocked in the kernel after its deadline. One
// read may outlive a tick, but it never publishes to the registry itself.
type hardwareRead struct {
	at     time.Time
	result chan hardwareSample
	stop   chan struct{}
	cancel context.CancelFunc
}

const sensorWait = 10 * time.Millisecond

func (s *hardwareSensor) startRead(ctx context.Context, at time.Time) {
	// The scheduler cancels ctx immediately after Collect. Keep the earlier
	// deadline and let Stop own cancellation while the read is in flight.
	deadline := time.Now().Add(5 * time.Second)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	job, cancel := context.WithDeadline(context.Background(), deadline)
	p := &hardwareRead{at: at, result: make(chan hardwareSample), stop: make(chan struct{}), cancel: cancel}
	s.pending = p
	go func() {
		sample := s.read(job, at)
		if job.Err() != nil || !time.Now().Before(deadline) {
			sample = hardwareSample{}
		}
		cancel()
		// Transfer ownership to the scheduler, or release the driver here if
		// Stop ran during an uninterruptible read. Never close a busy driver.
		select {
		case p.result <- sample:
		case <-p.stop:
			if s.close != nil {
				s.close()
			}
		}
	}()
}

func (c *cpuCollector) sampleHardware(ctx context.Context, reg *registry.Registry, now time.Time) {
	s := c.sensor
	if s == nil || ctx.Err() != nil {
		return
	}
	if p := s.pending; p != nil {
		select {
		case sample := <-p.result:
			s.pending = nil
			recordHardwareSample(reg, p.at, sample)
		default:
			return
		}
	}
	if !sampleDue(&s.last, now, s.interval) {
		return
	}
	if !s.background {
		recordHardwareSample(reg, now, s.read(ctx, now))
		return
	}
	// Deliver fast readings immediately. A slow reading is picked up on a
	// later tick, with its original timestamp, without holding up other charts.
	s.startRead(ctx, now)
	select {
	case sample := <-s.pending.result:
		s.pending = nil
		recordHardwareSample(reg, now, sample)
	case <-ctx.Done():
	case <-time.After(sensorWait):
	}
}

func recordHardwareSample(reg *registry.Registry, now time.Time, s hardwareSample) {
	recordHardware(reg, now, registry.FrequencyChart, "CPU clock frequency", "MHz", s.source, 102, s.frequencies())
	recordHardware(reg, now, registry.CoreFrequencyChart, "CPU frequency by core", "MHz", s.source, 105, s.cores)
	recordHardware(reg, now, registry.PowerChart, "Hardware power by domain", "W", s.powerSource, 103, s.power)
	if s.temp > 0 && s.temp <= 150 {
		recordHardware(reg, now, registry.TemperatureChart, "CPU package temperature", "°C", s.tempSource, 104, map[string]float64{"cpu": s.temp})
	}
}

func (c *cpuCollector) Stop() {
	s := c.sensor
	c.sensor = nil
	if s == nil {
		return
	}
	if p := s.pending; p != nil {
		p.cancel()
		close(p.stop)
	} else if s.close != nil {
		s.close()
	}
}
