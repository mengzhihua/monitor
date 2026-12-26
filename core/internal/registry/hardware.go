package registry

// Hardware describes the host that produced the samples. It is immutable after
// startup and travels with the Host in the stream/MQTT hello and node metadata.
// Firmware identifiers (serial numbers, UUIDs and part numbers) are not shipped.
type Hardware struct {
	Machine       string         `json:"machine,omitempty"`
	CPUModel      string         `json:"cpu_model,omitempty"`
	PhysicalCores int            `json:"physical_cores,omitempty"`
	LogicalCPUs   int            `json:"logical_cpus,omitempty"`
	BaseMHz       int            `json:"base_mhz,omitempty"`
	MaxMHz        int            `json:"max_mhz,omitempty"`
	MemoryBytes   uint64         `json:"memory_bytes,omitempty"`
	MemoryType    string         `json:"memory_type,omitempty"`
	Modules       []MemoryModule `json:"modules,omitempty"`
	MemorySource  string         `json:"memory_source,omitempty"`
}

type MemoryModule struct {
	Slot         string `json:"slot,omitempty"`
	Type         string `json:"type,omitempty"`
	Bytes        uint64 `json:"bytes,omitempty"`
	RatedMT      int    `json:"rated_mt,omitempty"`
	ConfiguredMT int    `json:"configured_mt,omitempty"`
	ReportedMHz  int    `json:"reported_mhz,omitempty"`
}

const (
	FrequencyChart     = "hardware.cpu_frequency"
	CoreFrequencyChart = "hardware.core_frequency"
	PowerChart         = "hardware.power"
	TemperatureChart   = "hardware.cpu_temperature"
)

// Only carry compact, contemporaneous samples in host lists. Per-core detail
// is available from the usual chart APIs without bloating every node response.
type Reading struct {
	At          int64              `json:"at"`
	UpdateEvery int                `json:"update_every,omitempty"`
	Source      string             `json:"source,omitempty"`
	Values      map[string]float64 `json:"values,omitempty"`
	Stale       bool               `json:"stale,omitempty"`
}

type Readings map[string]Reading

func (r *Registry) HardwareReadings(now int64, online bool) Readings {
	return r.latestReadings(now, online, FrequencyChart, PowerChart, TemperatureChart)
}

// ResourceReadings is local to the resource monitor. Do not expand the
// readings included in node inventories or revisit the OS on each refresh.
// The second result includes collectors still waiting for their first sample.
func (r *Registry) ResourceReadings(now int64, disk, network bool) (Readings, bool) {
	readings := r.latestReadings(now, true, FrequencyChart, PowerChart, TemperatureChart, "system.cpu", "system.ram")
	// Take a snapshot of just the requested devices. Release the registry
	// lock before reading individual charts. No process, device or TSDB query.
	var devices []*Chart
	r.mu.RLock()
	active := len(readings) > 0 || r.charts["system.cpu"] != nil || r.charts["system.ram"] != nil
	if disk || network {
		for _, c := range r.charts {
			if ((disk && c.Module == "disk") || (network && c.Module == "net")) && c.resourceRate() {
				devices = append(devices, c)
			}
		}
	}
	r.mu.RUnlock()
	for _, chart := range devices {
		at, values := chart.LatestValues()
		if at <= 0 {
			continue
		}
		if readings == nil {
			readings = Readings{}
		}
		readings[chart.ID] = r.reading(chart, now, true, at, values)
	}
	return readings, active || len(devices) > 0
}

// Only the built-in bandwidth charts have the units and signs used by the
// resource monitor. A plugin sharing the context or ID prefix is insufficient.
func (c *Chart) resourceRate() bool {
	if c.Plugin != "system" {
		return false
	}
	switch c.Module {
	case "disk":
		return c.Context == "disk.io" && c.Units == "KiB/s" && c.ID == "disk."+c.Family
	case "net":
		return c.Context == "net.net" && c.Units == "kilobits/s" && c.ID == "net."+c.Family
	}
	return false
}

func (r *Registry) HasResourceRate(id string) bool {
	c, ok := r.Chart(id)
	return ok && c.resourceRate()
}

// An incremental CPU row is unusable until all counters have a baseline.
// Send only idle or used to the resource monitor, never the full breakdown.
func (c *Chart) usageReading(key string) (int64, map[string]float64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.last[key]
	if !ok || v < 0 || (key == "idle" && v > 100) {
		return c.lastT, nil
	}
	if key == "idle" {
		active := false
		for id, dim := range c.dimIx {
			if dim.sampleTS != c.lastT || c.last[id] < 0 {
				return c.lastT, nil
			}
			active = active || c.last[id] > 0
		}
		if !active {
			return c.lastT, nil
		}
	} else if c.dimIx[key].sampleTS != c.lastT {
		return c.lastT, nil
	}
	return c.lastT, map[string]float64{key: v}
}

func (r *Registry) latestReadings(now int64, online bool, ids ...string) Readings {
	var readings Readings
	for _, id := range ids {
		chart, ok := r.Chart(id)
		if !ok {
			continue
		}
		var at int64
		var values map[string]float64
		switch id {
		case "system.cpu":
			at, values = chart.usageReading("idle")
		case "system.ram":
			at, values = chart.usageReading("used")
		default:
			at, values = chart.LatestValues()
		}
		if at <= 0 {
			continue
		}
		if readings == nil {
			readings = Readings{}
		}
		sample := r.reading(chart, now, online, at, values)
		sample.Source = chart.LabelsSnapshot()["source"]
		readings[id] = sample
	}
	return readings
}

func (r *Registry) reading(chart *Chart, now int64, online bool, at int64, values map[string]float64) Reading {
	stale := !online || at > now+5 || now-at > int64(max(15, chart.UpdateEvery*3))
	if stale {
		values = nil
	}
	sample := Reading{At: at, Values: values, Stale: stale}
	if r.Host == nil || chart.UpdateEvery != r.Host.UpdateEvery {
		sample.UpdateEvery = chart.UpdateEvery
	}
	return sample
}
