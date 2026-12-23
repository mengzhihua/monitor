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
	At     int64              `json:"at"`
	Source string             `json:"source,omitempty"`
	Values map[string]float64 `json:"values,omitempty"`
	Stale  bool               `json:"stale,omitempty"`
}

type Readings map[string]Reading

func (r *Registry) HardwareReadings(now int64, online bool) Readings {
	var readings Readings
	for _, id := range []string{FrequencyChart, PowerChart, TemperatureChart} {
		chart, ok := r.Chart(id)
		if !ok {
			continue
		}
		at, values := chart.LatestValues()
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
		readings[id] = Reading{At: at, Source: chart.LabelsSnapshot()["source"], Values: values, Stale: stale}
	}
	return readings
}
