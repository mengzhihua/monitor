package collect

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/mengzhihua/monitor/core/internal/registry"
)

// smbiosMemoryConfig is collectors.modules.smbios_memory (`dmidecode -t memory`).
type smbiosMemoryConfig struct {
	Command string        `yaml:"command"`
	Timeout time.Duration `yaml:"timeout"`
}

type smbiosDIMM struct {
	locator                              string
	size, speed, configured, reportedMHz float64
}

type smbiosMemoryCollector struct {
	cfg  smbiosMemoryConfig
	run  func(ctx context.Context, name string, args ...string) ([]byte, error)
	last time.Time
}

const smbiosEvery = 5 * time.Minute

func init() {
	Register("smbios_memory", func() Collector { return &smbiosMemoryCollector{} })
}

func (s *smbiosMemoryCollector) Name() string { return "smbios_memory" }

func (s *smbiosMemoryCollector) Configure(decode func(v any) error) error {
	if err := decode(&s.cfg); err != nil {
		return err
	}
	if s.cfg.Command == "" {
		s.cfg.Command = "dmidecode"
	}
	if s.cfg.Timeout <= 0 {
		s.cfg.Timeout = 3 * time.Second
	}
	return nil
}

func (s *smbiosMemoryCollector) Init(reg *registry.Registry) error {
	if s.cfg.Command == "" {
		if err := s.Configure(func(any) error { return nil }); err != nil {
			return err
		}
	}
	if s.run == nil {
		s.run = execRun(s.cfg.Timeout)
	}
	dimms, err := s.dimms(context.Background())
	if err != nil {
		return err
	}
	if len(dimms) == 0 {
		return fmt.Errorf("smbios_memory: no modules")
	}
	return nil
}

func (s *smbiosMemoryCollector) Collect(ctx context.Context, reg *registry.Registry, now time.Time) error {
	if !sampleDue(&s.last, now, smbiosEvery) {
		return nil
	}
	dimms, err := s.dimms(ctx)
	if err != nil {
		return err
	}
	for _, d := range dimms {
		id := sanitizeID(d.locator)
		s.recordDIMM(reg, now, id, "size", "Memory module size", "bytes", d.size)
		s.recordDIMM(reg, now, id, "speed", "Memory module speed", "MT/s", d.speed)
		s.recordDIMM(reg, now, id, "configured_speed", "Configured memory speed", "MT/s", d.configured)
		s.recordDIMM(reg, now, id, "reported_clock", "Reported memory clock", "MHz", d.reportedMHz)
	}
	return nil
}

// Do not publish a zero for "Unknown" or re-label a firmware clock in MHz as MT/s.
func (s *smbiosMemoryCollector) recordDIMM(reg *registry.Registry, now time.Time, id, field, title, unit string, value float64) {
	if !(value > 0) || field != "size" && value > 1000000 {
		return
	}
	ctx := "smbios.memory." + field
	key := ctx + "." + id
	if _, ok := reg.Chart(key); !ok {
		priority := 61910
		if field == "size" {
			priority = 61900
		}
		reg.AddChart(&registry.Chart{ID: key, Context: ctx, Title: title, Units: unit, Priority: priority,
			Family: s.Name(), Plugin: s.Name(), Module: s.Name(), UpdateEvery: int(smbiosEvery / time.Second),
			Dimensions: []*registry.Dimension{{ID: field}}})
	}
	_ = reg.Collect(key, now, map[string]float64{field: value})
}

func (s *smbiosMemoryCollector) dimms(ctx context.Context) ([]smbiosDIMM, error) {
	b, err := s.run(ctx, s.cfg.Command, "-t", "memory")
	if err != nil {
		return nil, fmt.Errorf("smbios_memory: %w", err)
	}
	dimms := parseSMBIOSMemory(string(b))
	if len(dimms) == 0 {
		return nil, fmt.Errorf("smbios_memory: no modules")
	}
	return dimms, nil
}

func parseSMBIOSMemory(s string) []smbiosDIMM {
	var out []smbiosDIMM
	var cur smbiosDIMM
	in := false
	flush := func() {
		if in && cur.size > 0 {
			if cur.locator == "" {
				cur.locator = fmt.Sprintf("dimm%d", len(out))
			}
			out = append(out, cur)
		}
		cur = smbiosDIMM{}
		in = false
	}
	for _, line := range strings.Split(s, "\n") {
		t := strings.TrimSpace(line)
		if t == "Memory Device" {
			flush()
			in = true
			continue
		}
		if !in {
			continue
		}
		switch {
		case strings.HasPrefix(t, "Locator:"):
			loc := strings.TrimSpace(strings.TrimPrefix(t, "Locator:"))
			if loc != "" && !strings.EqualFold(loc, "None") && !strings.EqualFold(loc, "Not Specified") {
				cur.locator = loc
			}
		case strings.HasPrefix(t, "Size:"):
			v := strings.TrimSpace(strings.TrimPrefix(t, "Size:"))
			if strings.EqualFold(v, "No Module Installed") || strings.EqualFold(v, "Not Installed") {
				cur.size = 0
				continue
			}
			n := firstFloat(v)
			switch {
			case strings.Contains(strings.ToUpper(v), "GB"):
				cur.size = n * 1073741824
			case strings.Contains(strings.ToUpper(v), "MB"):
				cur.size = n * 1048576
			case strings.Contains(strings.ToUpper(v), "KB"):
				cur.size = n * 1024
			default:
				cur.size = n
			}
		case strings.HasPrefix(t, "Speed:"), strings.HasPrefix(t, "Configured Memory Speed:"), strings.HasPrefix(t, "Configured Clock Speed:"):
			name, raw, _ := strings.Cut(t, ":")
			switch {
			case strings.HasSuffix(raw, " MHz"):
				if name != "Speed" || cur.reportedMHz == 0 {
					cur.reportedMHz = firstFloat(raw)
				}
			case strings.HasSuffix(raw, " MT/s"):
				if name == "Speed" {
					cur.speed = firstFloat(raw)
				} else {
					cur.configured = firstFloat(raw)
				}
			}
		}
	}
	flush()
	return out
}
