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
func (r *Registry) ResourceReadings(now int64) Readings {
	return r.latestReadings(now, true, FrequencyChart, PowerChart, TemperatureChart, "system.cpu", "system.ram")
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
		stale := !online || at > now+5 || now-at > int64(max(15, chart.UpdateEvery*3))
		if stale {
			values = nil
		}
		if readings == nil {
			readings = Readings{}
		}
		sample := Reading{At: at, Source: chart.LabelsSnapshot()["source"], Values: values, Stale: stale}
		if r.Host == nil || chart.UpdateEvery != r.Host.UpdateEvery {
			sample.UpdateEvery = chart.UpdateEvery
		}
		readings[id] = sample
	}
	return readings
}
