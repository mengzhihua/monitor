package collect

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mengzhihua/monitor/core/internal/registry"
)

func TestIntelSampleRetryTransientAndPersistent(t *testing.T) {
	start := time.Unix(1700000000, 0)
	var retry intelSampleRetry
	now := start
	for i, seconds := range []int{1, 2, 3, 4, 5, 5, 5, 5, 10, 20, 40, 60, 60} {
		retry.failed(now)
		wait := retry.next.Sub(now)
		if wait != time.Duration(seconds)*time.Second || retry.since != start {
			t.Fatalf("failure %d at %v: got %+v, want %ds wait", i+1, now, retry, seconds)
		}
		now = retry.next
	}
	// A slow collector or a sleeping laptop can skip over the short retry
	// window even if there were only a few actual calls to the driver.
	retry = intelSampleRetry{}
	retry.failed(start)
	retry.failed(start.Add(2 * time.Second))
	retry.failed(start.Add(time.Minute))
	if retry.delay != 4*time.Second {
		t.Fatalf("delayed tick did not back off: %+v", retry)
	}
}

func dimmRecord(size, rated, configured uint16) []byte {
	d := make([]byte, 92)
	d[0], d[1], d[16], d[18], d[24] = 17, byte(len(d)), 1, 0x1a, 2
	binary.LittleEndian.PutUint16(d[12:], size)
	binary.LittleEndian.PutUint16(d[21:], rated)
	binary.LittleEndian.PutUint16(d[32:], configured)
	return append(d, []byte("DIMM A1\x00PRIVATE-SERIAL\x00\x00")...)
}

func TestHardwareMemoryDeviceSpeeds(t *testing.T) {
	extended := dimmRecord(0x7fff, 0xffff, 0xffff)
	extended[18] = 0x22
	binary.LittleEndian.PutUint32(extended[28:], 65536)
	binary.LittleEndian.PutUint32(extended[84:], 7200)
	binary.LittleEndian.PutUint32(extended[88:], 6400)
	data := append([]byte{1, 4, 1, 0, 0, 0}, dimmRecord(8192, 3200, 2667)...)
	data = append(data, dimmRecord(0, 3200, 0)...)
	data = append(data, dimmRecord(0xffff, 3200, 0)...)
	data = append(data, dimmRecord(4096, 2400, 0)...)
	data = append(data, extended...)
	data = append(data, 127, 4, 0, 0, 0, 0)
	data = append(data, dimmRecord(1024, 0, 0)...)
	modules := memoryDevices(data)
	if len(modules) != 3 || modules[0] != (registry.MemoryModule{Slot: "DIMM A1", Type: "DDR4", Bytes: 8 << 30, RatedMT: 3200, ConfiguredMT: 2667}) ||
		modules[1].ConfiguredMT != 0 || modules[2].Type != "DDR5" || modules[2].Bytes != 64<<30 || modules[2].RatedMT != 7200 || modules[2].ConfiguredMT != 6400 {
		t.Fatalf("incorrect memory metadata: %+v", modules)
	}
	encoded, _ := json.Marshal(modules)
	if strings.Contains(string(encoded), "PRIVATE") {
		t.Fatal("unexpected serial")
	}
	for i := 0; i < len(extended); i++ {
		if result := memoryDevices(extended[:i]); len(result) != 0 {
			t.Fatalf("accepted truncated record at %d", i)
		}
	}
	if memorySpeed(extended[:34], 32, 88) != 0 || memorySpeed(extended[:18], 21, 84) != 0 {
		t.Fatal("truncated speed")
	}
}

func hardwareFixture(t *testing.T, root, name, value string) string {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(value), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestHardwareLinuxSensors(t *testing.T) {
	root := t.TempDir()
	const cpu0 = "sys/devices/system/cpu/cpu0/cpufreq/"
	const cpu1 = "sys/devices/system/cpu/cpu1/cpufreq/"
	const hw = "sys/class/hwmon/hwmon1/"
	const bat = "sys/class/power_supply/BAT0/"
	const edac = "sys/devices/system/edac/mc/mc0/dimm1/"
	for path, value := range map[string]string{
		"sys/class/dmi/id/product_name": "System Product Name\n", "proc/device-tree/model": "Device\x00",
		cpu0 + "cpuinfo_max_freq": "4500000", cpu0 + "base_frequency": "2600000", cpu0 + "scaling_cur_freq": "3600000", cpu1 + "scaling_cur_freq": "1800000",
		edac + "size": "8192", edac + "dimm_mem_type": "DDR4", hw + "temp1_label": "Package id 0", hw + "temp1_input": "64250",
		hw + "temp2_label": "GPU", hw + "temp2_input": "99000", hw + "power1_input": "41000000", hw + "power1_label": "System Power",
		hw + "power2_input": "5000000", hw + "power2_label": "GPU", bat + "type": "Battery", bat + "status": "Discharging", bat + "power_now": "8000000",
	} {
		hardwareFixture(t, root, path, value)
	}
	var h registry.Hardware
	linuxInventory(root, &h)
	if h.Machine != "Device" || h.MaxMHz != 4500 || h.BaseMHz != 2600 || h.MemorySource != "EDAC" || len(h.Modules) != 1 || h.Modules[0].ConfiguredMT != 0 || h.Modules[0].Bytes != 8<<30 {
		t.Fatal(h)
	}
	hardwareFixture(t, root, "sys/firmware/dmi/tables/DMI", string(dimmRecord(16384, 3600, 3200)))
	linuxInventory(root, &h)
	if h.MemorySource != "SMBIOS" || len(h.Modules) != 1 || h.Modules[0].ConfiguredMT != 3200 {
		t.Fatal(h)
	}
	p := sysfsProbe{root: root}
	now := time.Unix(1500, 0)
	s := p.sample(context.Background(), now)
	f := s.frequencies()
	if s.source != "scaling_cur_freq" || f["min"] != 1800 || f["max"] != 3600 || f["average"] != 2700 || s.temp != 64.25 ||
		len(s.power) != 2 || s.power["system"] != 41 || s.power["battery_discharge"] != 8 {
		t.Fatalf("sample: %+v", s)
	}
	hardwareFixture(t, root, cpu0+"cpuinfo_cur_freq", "3100000")
	hardwareFixture(t, root, cpu1+"cpuinfo_cur_freq", "3400000")
	hardwareFixture(t, root, bat+"status", "Charging")
	s = p.sample(context.Background(), now.Add(6*time.Minute))
	if s.source != "cpuinfo_cur_freq" || s.frequencies()["average"] != 3250 || len(s.power) != 2 || s.power["battery_charge"] != 8 {
		t.Fatal(s)
	}
	if err := os.Remove(filepath.Join(root, bat, "power_now")); err != nil {
		t.Fatal(err)
	}
	hardwareFixture(t, root, bat+"current_now", "-2500000")
	hardwareFixture(t, root, bat+"voltage_now", "12000000")
	hardwareFixture(t, root, bat+"status", "Discharging")
	s = p.sample(context.Background(), now.Add(6*time.Minute+time.Second))
	if s.power["battery_discharge"] != 30 || !strings.Contains(s.powerSource, "V × I") {
		t.Fatal(s)
	}
	var proc hardwareSample
	procClocks([]byte("processor : 0\ncpu MHz : 2200.5\n\ncpu MHz : 6000\nprocessor : 1\ncpu MHz : NaN\nprocessor : 2\ncpu MHz : -1"), &proc)
	if len(proc.cores) != 1 || proc.frequencies()["average"] != 2200.5 {
		t.Fatal(proc)
	}
}

func TestHardwareEnergyWrapAndSocketGaps(t *testing.T) {
	root := t.TempDir()
	now := time.Unix(10000, 0)
	counter := energyCounter{path: hardwareFixture(t, root, "counter", "99000000"), maxEnergy: 100000000}
	if _, ok := counter.sample(now); ok {
		t.Fatal("invented baseline")
	}
	hardwareFixture(t, root, "counter", "1000000")
	if v, ok := counter.sample(now.Add(2 * time.Second)); !ok || v != 1 {
		t.Fatalf("incorrect wrap: %v %v", v, ok)
	}
	hardwareFixture(t, root, "counter", "10")
	if _, ok := counter.sample(now.Add(3 * time.Second)); ok {
		t.Fatal("reset treated as wrap")
	}
	if _, ok := counter.sample(now.Add(2 * time.Minute)); ok {
		t.Fatal("stale counter")
	}
	// Colons in sysfs filenames are not valid on Windows.
	if filepath.Separator != '/' {
		return
	}
	const a = "sys/class/powercap/intel-rapl:0/"
	const b = "sys/class/powercap/intel-rapl:1/"
	const dram = "sys/class/powercap/intel-rapl:0:0/"
	for dir, name := range map[string]string{a: "package-0", b: "package-1", dram: "dram"} {
		hardwareFixture(t, root, dir+"name", name)
		hardwareFixture(t, root, dir+"energy_uj", "1000000")
	}
	const mirror = "sys/class/powercap/intel-rapl-mmio:0/"
	hardwareFixture(t, root, mirror+"name", "package-0")
	hardwareFixture(t, root, mirror+"energy_uj", "1000000")
	p := sysfsProbe{root: root}
	if v := p.sample(context.Background(), now); len(v.power) != 0 {
		t.Fatal(v)
	}
	hardwareFixture(t, root, a+"energy_uj", "21000000")
	path := hardwareFixture(t, root, b+"energy_uj", "31000000")
	hardwareFixture(t, root, dram+"energy_uj", "6000000")
	hardwareFixture(t, root, mirror+"energy_uj", "21000000")
	p.discover(now.Add(time.Second))
	v := p.sample(context.Background(), now.Add(time.Second))
	if v.power["package"] != 50 || v.power["dram"] != 5 || len(v.power) != 2 || v.powerSource != "powercap" {
		t.Fatal(v)
	}
	hardwareFixture(t, root, mirror+"energy_uj", "41000000")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	v = p.sample(context.Background(), now.Add(2*time.Second))
	if _, ok := v.power["package"]; ok {
		t.Fatal("incomplete socket power total")
	}
}

func TestHardwareAppleSources(t *testing.T) {
	var h registry.Hardware
	appleMemory([]byte(`{"SPMemoryDataType":[{"dimm_type":"LPDDR5","_items":[{"_name":"BANK 1","dimm_type":"DDR4","dimm_speed":"2667 MHz","dimm_size":"8 GB"}]}]}`), &h)
	if h.MemoryType != "LPDDR5" || len(h.Modules) != 1 || h.Modules[0].ReportedMHz != 2667 || h.Modules[0].ConfiguredMT != 0 || h.Modules[0].Bytes != 8<<30 {
		t.Fatal(h)
	}
	s := applePower("E-Cluster HW active frequency: 1500 MHz\nP-Cluster HW active frequency: 3200 MHz\nCPU Power: 2700 mW\nGPU Power: 800 mW\nCPU HW active frequency: 2290 MHz")
	if s.power["cpu"] != 2.7 || len(s.power) != 1 || s.frequencies()["average"] != 2290 || len(s.cores) != 2 {
		t.Fatal(s)
	}
}

func TestHardwareCurrentSampleAndExpiry(t *testing.T) {
	r := testReg(t)
	closed, calls := 0, 0
	c := cpuCollector{sensor: &hardwareSensor{interval: 5 * time.Second, close: func() { closed++ }, read: func(ctx context.Context, at time.Time) hardwareSample {
		calls++
		v := hardwareSample{source: "driver", powerSource: "source"}
		v.clock("cpu0", 2000)
		v.clock("cpu1", math.NaN())
		v.watts("package", 21.5)
		v.watts("system", math.Inf(1))
		if calls == 1 {
			v.watts("dram", 3)
		} else {
			v.powerSource = "updated"
		}
		return v
	}}}
	for _, sec := range []int64{90, 91, 95} {
		c.sampleHardware(context.Background(), r, time.Unix(sec, 0))
	}
	current := r.HardwareReadings(96, true)
	if calls != 2 || len(current) != 2 || current[registry.FrequencyChart].Values["average"] != 2000 ||
		current[registry.PowerChart].Values["package"] != 21.5 || current[registry.PowerChart].Source != "updated" || len(current[registry.PowerChart].Values) != 1 {
		t.Fatalf("unexpected samples: %+v", current)
	}
	for _, sample := range []registry.Readings{r.HardwareReadings(96, false), r.HardwareReadings(111, true), r.HardwareReadings(89, true)} {
		if !sample[registry.PowerChart].Stale || sample[registry.PowerChart].Values != nil {
			t.Fatal(sample)
		}
	}
	c.Stop()
	c.Stop()
	if closed != 1 {
		t.Fatal("sensor not closed once")
	}
}

func TestHardwareOptionalDMICollector(t *testing.T) {
	r := testReg(t)
	c := &smbiosMemoryCollector{run: func(context.Context, string, ...string) ([]byte, error) {
		return []byte(`Memory Device
    Locator: SLOT_A
    Size: 16 GB
    Speed: 3200 MT/s
    Configured Memory Speed: 2667 MT/s
Memory Device
    Locator: SLOT_B
    Size: 8192 MB
    Speed: 1600 MHz
    Configured Clock Speed: 1333 MHz
Memory Device
    Locator: SLOT_C
    Size: 4 GB
    Speed: Unknown
    Configured Memory Speed: Unknown`), nil
	}}
	if err := c.Init(r); err != nil {
		t.Fatal(err)
	}
	if err := c.Collect(context.Background(), r, time.Unix(1000, 0)); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]float64{"size.SLOT_A": 16 << 30, "speed.SLOT_A": 3200, "configured_speed.SLOT_A": 2667, "reported_clock.SLOT_B": 1333} {
		ch, ok := r.Chart("smbios.memory." + key)
		if !ok {
			t.Fatal("missing chart", key)
		}
		at, values := ch.LatestValues()
		if at != 1000 || values[strings.Split(key, ".")[0]] != want {
			t.Fatal(key, values)
		}
	}
	for _, key := range []string{"speed.SLOT_B", "configured_speed.SLOT_B", "speed.SLOT_C", "configured_speed.SLOT_C"} {
		if _, ok := r.Chart("smbios.memory." + key); ok {
			t.Fatal("mislabelled speed", key)
		}
	}
}

// A native read may ignore its context until the driver returns. This reproduces
// an 8.3 second stall without depending on an installed driver or wall time.
func TestHardwareWorkerBoundsSlowReadAndRecovers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		reg := registry.New(&registry.Host{UpdateEvery: 1}, nil)
		var calls, closed int
		s := &hardwareSensor{background: true, close: func() { closed++ }, read: func(ctx context.Context, at time.Time) hardwareSample {
			calls++
			if calls == 1 {
				time.Sleep(8309 * time.Millisecond)
				if ctx.Err() != context.DeadlineExceeded {
					t.Error("missing deadline")
				}
				return hardwareSample{mean: 4000, temp: 90}
			}
			return hardwareSample{mean: 2200}
		}}
		c := &cpuCollector{sensor: s}
		defer c.Stop()
		start := time.Now()
		for i := 0; i < 10; i++ {
			time.Sleep(time.Until(start.Add(time.Duration(i) * time.Second)))
			tick := time.Now()
			c.sampleHardware(context.Background(), reg, tick)
			if elapsed := time.Since(tick); elapsed > sensorWait {
				t.Fatalf("tick %d waited %v", i, elapsed)
			}
			synctest.Wait()
			if i < 9 && (calls != 1 || len(reg.HardwareReadings(tick.Unix(), true)) != 0) {
				t.Fatalf("overlap or stale reading at tick %d", i)
			}
		}
		at := start.Unix() + 9
		current := reg.HardwareReadings(at, true)
		// Even the temperature chart must not be created from the late result.
		if calls != 2 || len(current) != 1 || current[registry.FrequencyChart].At != at || current[registry.FrequencyChart].Values["average"] != 2200 {
			t.Fatalf("failed recovery: %d calls, readings %+v", calls, current)
		}
		c.Stop()
		c.Stop()
		if closed != 1 {
			t.Fatalf("driver closed %d times", closed)
		}
	})
}

func TestHardwareWorkerPreservesSampleTimeAndDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		reg := registry.New(&registry.Host{UpdateEvery: 1}, nil)
		var calls int
		c := &cpuCollector{sensor: &hardwareSensor{background: true, interval: 5 * time.Second, read: func(ctx context.Context, at time.Time) hardwareSample {
			calls++
			time.Sleep(100 * time.Millisecond)
			return hardwareSample{mean: float64(calls * 1200)}
		}}}
		defer c.Stop()
		start := time.Now()
		poll := func(timeout time.Duration) {
			ctx, cancel := context.WithTimeout(context.Background(), timeout)
			defer cancel()
			c.sampleHardware(ctx, reg, time.Now())
		}
		poll(2 * time.Second)
		for _, i := range []int{1, 5, 6} {
			time.Sleep(time.Until(start.Add(time.Duration(i) * time.Second)))
			synctest.Wait()
			poll(50 * time.Millisecond)
			synctest.Wait()
			current := reg.HardwareReadings(time.Now().Unix(), true)[registry.FrequencyChart]
			if current.At != start.Unix() || current.Values["average"] != 1200 {
				t.Fatalf("lost timestamp or accepted expired result at tick %d: %+v", i, current)
			}
		}
		if calls != 2 || c.sensor.pending != nil {
			t.Fatalf("missed cadence: %d calls", calls)
		}
	})
}

func TestHardwareWorkerStopsWithoutClosingBusyDriver(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		reg := registry.New(&registry.Host{UpdateEvery: 1}, nil)
		unblock := make(chan struct{})
		var closed int
		c := &cpuCollector{sensor: &hardwareSensor{background: true, close: func() { closed++ }, read: func(ctx context.Context, at time.Time) hardwareSample {
			<-unblock
			if ctx.Err() != context.Canceled {
				t.Error("Stop did not cancel the sensor")
			}
			return hardwareSample{mean: 3200}
		}}}
		c.sampleHardware(context.Background(), reg, time.Now())
		c.Stop()
		c.Stop()
		synctest.Wait()
		if closed != 0 {
			t.Fatal("closed the driver during a read")
		}
		close(unblock)
		synctest.Wait()
		if closed != 1 || len(reg.HardwareReadings(time.Now().Unix(), true)) != 0 {
			t.Fatalf("driver closed %d times or late sample published", closed)
		}
	})
}
