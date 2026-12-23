package collect

import (
	"context"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/mengzhihua/monitor/core/internal/registry"
)

// Separate the filesystem root from the platform wrapper so fixture tests can
// exercise the real parser on all build hosts.
func sysfsRead(path string, limit int64) []byte {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(b)) > limit {
		return nil
	}
	return b
}
func sysfsText(path string) string { return strings.TrimSpace(string(sysfsRead(path, 4096))) }
func sysfsNum(path string) (uint64, bool) {
	n, err := strconv.ParseUint(sysfsText(path), 10, 64)
	return n, err == nil
}

func linuxInventory(root string, h *registry.Hardware) {
	h.Machine = hardwareText(sysfsText(filepath.Join(root, "sys/class/dmi/id/product_name")))
	if h.Machine == "" {
		h.Machine = hardwareText(sysfsText(filepath.Join(root, "proc/device-tree/model")))
	}
	prefix := filepath.Join(root, "sys/devices/system/cpu/cpu0/cpufreq")
	if v, ok := sysfsNum(filepath.Join(prefix, "base_frequency")); ok && v <= 100000000 {
		h.BaseMHz = int(v / 1000)
	}
	if v, ok := sysfsNum(filepath.Join(prefix, "cpuinfo_max_freq")); ok && v <= 100000000 {
		h.MaxMHz = int(v / 1000)
	}
	h.Modules = memoryDevices(sysfsRead(filepath.Join(root, "sys/firmware/dmi/tables/DMI"), 4<<20))
	if len(h.Modules) > 0 {
		h.MemorySource = "SMBIOS"
		return
	}
	// EDAC reports installed capacities and memory types, not configured speeds.
	for _, dir := range sensorPaths(root, "sys/devices/system/edac/mc/mc*/dimm[0-9]*") {
		size, ok := sysfsNum(filepath.Join(dir, "size"))
		if !ok || size == 0 || size > 1<<31 {
			continue
		}
		slot := hardwareText(sysfsText(filepath.Join(dir, "dimm_label")))
		if slot == "" {
			slot = filepath.Base(filepath.Dir(dir)) + "/" + filepath.Base(dir)
		}
		h.Modules = append(h.Modules, registry.MemoryModule{Slot: slot, Type: hardwareText(sysfsText(filepath.Join(dir, "dimm_mem_type"))), Bytes: size << 20})
		h.MemorySource = "EDAC"
	}
}

func sensorPaths(root, pattern string) []string {
	paths, _ := filepath.Glob(filepath.Join(root, pattern))
	if len(paths) > 256 {
		paths = paths[:256]
	}
	return paths
}

type energyCounter struct {
	path            string
	last, maxEnergy uint64
	at              time.Time
}

func (c *energyCounter) sample(now time.Time) (float64, bool) {
	uj, ok := sysfsNum(c.path)
	if !ok {
		c.at = time.Time{}
		return 0, false
	}
	previous, at := c.last, c.at
	c.last, c.at = uj, now
	if at.IsZero() || !now.After(at) || now.Sub(at) > time.Minute {
		return 0, false
	}
	if uj < previous {
		// A real wrap passes the high and low ends of the advertised range.
		// Treat driver reset, lost range and inconsistent counters as a gap.
		if c.maxEnergy == 0 || previous > c.maxEnergy || previous < c.maxEnergy-c.maxEnergy/4 || uj > c.maxEnergy/4 {
			return 0, false
		}
		uj += c.maxEnergy - previous
	} else {
		uj -= previous
	}
	return float64(uj) / 1e6 / now.Sub(at).Seconds(), true
}

// Two kernel interfaces (e.g. MSR and MMIO) can describe the same sockets.
// Sum only complete groups from one driver, preferring the standard RAPL tree.
type energyDomain struct {
	name, driver string
}
type clockPath struct{ id, path string }
type sysfsProbe struct {
	root, clockSource      string
	discovered             time.Time
	clocks                 []clockPath
	domains                map[energyDomain][]*energyCounter
	batteries, temperature []string
	direct                 map[string][]string
}

func (p *sysfsProbe) discover(now time.Time) {
	previous := make(map[string]*energyCounter)
	for _, meters := range p.domains {
		for _, meter := range meters {
			previous[meter.path] = meter
		}
	}
	*p = sysfsProbe{root: p.root, discovered: now, domains: map[energyDomain][]*energyCounter{}, direct: map[string][]string{}}
	// cpuinfo_cur_freq comes from hardware when provided. scaling_cur_freq
	// can reflect a driver request. Keep that distinction in chart metadata.
	dirs := sensorPaths(p.root, "sys/devices/system/cpu/cpu[0-9]*/cpufreq")
	for _, field := range []string{"cpuinfo_cur_freq", "scaling_cur_freq"} {
		for _, dir := range dirs {
			path := filepath.Join(dir, field)
			if v, ok := sysfsNum(path); ok && v > 0 {
				p.clocks = append(p.clocks, clockPath{filepath.Base(filepath.Dir(dir)), path})
			}
		}
		if len(p.clocks) > 0 {
			p.clockSource = field
			break
		}
	}
	if len(p.clocks) == 0 {
		p.clockSource = "/proc/cpuinfo"
	}
	coverage := make(map[string]int)
	for _, dir := range sensorPaths(p.root, "sys/class/powercap/*:*") {
		name := sysfsText(filepath.Join(dir, "name"))
		domain := ""
		switch {
		case strings.HasPrefix(name, "package-"):
			domain = "package"
		case name == "dram":
			domain = "dram"
		case name == "psys":
			domain = "system"
		default:
			continue
		}
		path := filepath.Join(dir, "energy_uj")
		maxRange, _ := sysfsNum(filepath.Join(dir, "max_energy_range_uj"))
		meter := previous[path]
		if meter == nil || meter.maxEnergy != maxRange {
			meter = &energyCounter{path: path, maxEnergy: maxRange}
		}
		driver, _, _ := strings.Cut(filepath.Base(dir), ":")
		group := energyDomain{name: domain, driver: driver}
		p.domains[group] = append(p.domains[group], meter)
		coverage[domain] = max(coverage[domain], len(p.domains[group]))
	}
	// A mirrored interface may expose only the first socket. Never use
	// such a partial group to fill a gap in a multi-socket total.
	for group, meters := range p.domains {
		if len(meters) < coverage[group.name] {
			delete(p.domains, group)
		}
	}
	for _, dir := range sensorPaths(p.root, "sys/class/power_supply/*") {
		if sysfsText(filepath.Join(dir, "type")) == "Battery" {
			p.batteries = append(p.batteries, dir)
		}
	}
	for _, dir := range sensorPaths(p.root, "sys/class/hwmon/hwmon*") {
		for _, path := range sensorPaths(dir, "power*_input") {
			label := strings.ToLower(sysfsText(strings.TrimSuffix(path, "_input") + "_label"))
			key := ""
			switch label {
			case "cpu power", "package power", "cpu package", "socket power":
				key = "package"
			case "psys", "system power", "system":
				key = "system"
			case "dram power", "dram":
				key = "dram"
			default:
				continue
			}
			p.direct[key] = append(p.direct[key], path)
		}
		for _, path := range sensorPaths(dir, "temp*_input") {
			label := strings.ToLower(sysfsText(strings.TrimSuffix(path, "_input") + "_label"))
			if strings.HasPrefix(label, "package id ") || label == "tdie" || label == "cpu" || label == "cpu package" {
				p.temperature = append(p.temperature, path)
			}
		}
	}
	if len(p.temperature) == 0 {
		for _, dir := range sensorPaths(p.root, "sys/class/thermal/thermal_zone*") {
			switch sysfsText(filepath.Join(dir, "type")) {
			case "x86_pkg_temp", "cpu-thermal", "cpu_thermal":
				p.temperature = append(p.temperature, filepath.Join(dir, "temp"))
			}
		}
	}
}

func procClocks(data []byte, s *hardwareSample) {
	id := ""
	for _, line := range strings.Split(string(data), "\n") {
		key, val, ok := strings.Cut(line, ":")
		if !ok {
			if strings.TrimSpace(line) == "" {
				id = ""
			}
			continue
		}
		val = strings.TrimSpace(val)
		switch strings.TrimSpace(key) {
		case "processor":
			id = ""
			if i, e := strconv.ParseUint(val, 10, 16); e == nil {
				id = "cpu" + strconv.Itoa(int(i))
			}
		case "cpu MHz":
			if v, e := strconv.ParseFloat(val, 64); e == nil && id != "" {
				s.clock(id, v)
			}
		}
		if len(s.cores) >= 256 {
			return
		}
	}
}

// power_now is in microwatts. Some laptop drivers expose microvolts and
// signed microamps instead. Charge direction is read separately from status.
func batteryPower(dir string) (watts float64, estimated, ok bool) {
	if uw, ok := sysfsNum(filepath.Join(dir, "power_now")); ok {
		return float64(uw) / 1e6, false, true
	}
	ua, err := strconv.ParseInt(sysfsText(filepath.Join(dir, "current_now")), 10, 64)
	if err != nil {
		return 0, false, false
	}
	uv, ok := sysfsNum(filepath.Join(dir, "voltage_now"))
	if !ok || uv == 0 {
		return 0, false, false
	}
	return float64(uv) * math.Abs(float64(ua)) / 1e12, true, true
}

func (p *sysfsProbe) sample(ctx context.Context, now time.Time) hardwareSample {
	if p.discovered.IsZero() || now.Sub(p.discovered) >= 5*time.Minute {
		p.discover(now)
	}
	s := hardwareSample{source: p.clockSource, tempSource: "Linux hwmon / thermal"}
	if len(p.clocks) == 0 {
		procClocks(sysfsRead(filepath.Join(p.root, "proc/cpuinfo"), 4<<20), &s)
	} else {
		for _, sensor := range p.clocks {
			if ctx.Err() != nil {
				return hardwareSample{}
			}
			if khz, ok := sysfsNum(sensor.path); ok {
				s.clock(sensor.id, float64(khz)/1000)
			}
		}
	}
	for _, path := range p.temperature {
		if mc, ok := sysfsNum(path); ok && mc <= 150000 {
			s.temp = max(s.temp, float64(mc)/1000)
		}
	}
	// Add sockets of the same domain only when all counters are present.
	// Never add package, DRAM, system or charging power to one another.
	var sources []string
	for domain, meters := range p.domains {
		watts, complete := 0.0, true
		for _, c := range meters {
			w, ok := c.sample(now)
			complete = complete && ok
			watts += w
		}
		if _, have := s.power[domain.name]; complete && (!have || domain.driver == "intel-rapl") {
			s.watts(domain.name, watts)
		}
	}
	if len(s.power) > 0 {
		sources = append(sources, "powercap")
	}
	hwmon := false
	for domain, paths := range p.direct {
		if _, ok := s.power[domain]; ok || len(paths) != 1 {
			continue
		}
		if uw, ok := sysfsNum(paths[0]); ok {
			s.watts(domain, float64(uw)/1e6)
			hwmon = true
		}
	}
	if hwmon {
		sources = append(sources, "hwmon")
	}
	var battery, computedPower bool
	for _, dir := range p.batteries {
		var key string
		switch sysfsText(filepath.Join(dir, "status")) {
		case "Charging":
			key = "battery_charge"
		case "Discharging":
			key = "battery_discharge"
		default:
			continue
		}
		if watts, estimated, ok := batteryPower(dir); ok {
			s.watts(key, s.power[key]+watts)
			battery = true
			computedPower = computedPower || estimated
		}
	}
	if battery {
		name := "power_supply"
		if computedPower {
			name += " (V × I)"
		}
		sources = append(sources, name)
	}
	s.powerSource = strings.Join(sources, " + ")
	return s
}
