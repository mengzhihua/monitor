package collect

import (
	"context"
	"os/exec"
	"slices"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/mengzhihua/monitor/core/internal/registry"
	"golang.org/x/sys/unix"
)

// Resolve every required symbol before using an optional native interface.
// No shell, sudo, writable registry keys, or process per sample.
func bindHardwareLibrary(path string, symbols map[string]any, optional ...string) bool {
	handle, err := purego.Dlopen(path, purego.RTLD_LOCAL|purego.RTLD_LAZY)
	if err != nil {
		return false
	}
	for name, fn := range symbols {
		addr, e := purego.Dlsym(handle, name)
		if e != nil || addr == 0 {
			if slices.Contains(optional, name) {
				continue
			}
			_ = purego.Dlclose(handle)
			return false
		}
		purego.RegisterFunc(fn, addr)
	}
	return true
}

var macIO struct {
	matching                 func(string) uintptr
	service                  func(uint32, uintptr) uint32
	property                 func(uint32, uintptr, uintptr, uint32) uintptr
	releaseObject            func(uint32) int32
	key                      func(uintptr, string, uint32) uintptr
	release                  func(uintptr)
	typeID                   func(uintptr) uintptr
	dictID, numberID, dataID func() uintptr
	get                      func(uintptr, uintptr) uintptr
	number                   func(uintptr, int, *int64) bool
	length                   func(uintptr) int
	bytes                    func(uintptr) *byte
}

var macIOAvailable = sync.OnceValue(func() bool {
	return bindHardwareLibrary("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", map[string]any{
		"CFStringCreateWithCString": &macIO.key, "CFRelease": &macIO.release, "CFGetTypeID": &macIO.typeID,
		"CFDictionaryGetTypeID": &macIO.dictID, "CFNumberGetTypeID": &macIO.numberID, "CFDataGetTypeID": &macIO.dataID,
		"CFDictionaryGetValue": &macIO.get, "CFNumberGetValue": &macIO.number,
		"CFDataGetLength": &macIO.length, "CFDataGetBytePtr": &macIO.bytes,
	}) && bindHardwareLibrary("/System/Library/Frameworks/IOKit.framework/IOKit", map[string]any{
		"IOServiceMatching": &macIO.matching, "IOServiceGetMatchingService": &macIO.service,
		"IORegistryEntryCreateCFProperty": &macIO.property, "IOObjectRelease": &macIO.releaseObject,
	})
})

const macUTF8 = 0x08000100

func macProperty(class, name string, use func(uintptr)) {
	if !macIOAvailable() {
		return
	}
	query := macIO.matching(class)
	if query == 0 {
		return
	}
	entry := macIO.service(0, query) // consumes the matching dictionary
	if entry == 0 {
		return
	}
	defer macIO.releaseObject(entry)
	key := macIO.key(0, name, macUTF8)
	if key == 0 {
		return
	}
	defer macIO.release(key)
	prop := macIO.property(entry, key, 0, 0)
	if prop != 0 {
		defer macIO.release(prop)
		use(prop)
	}
}

func detectPlatformHardware(ctx context.Context, h *registry.Hardware) {
	h.CPUModel, _ = unix.Sysctl("machdep.cpu.brand_string")
	h.Machine, _ = unix.Sysctl("hw.model")
	hz, _ := unix.SysctlUint64("hw.cpufrequency")
	h.BaseMHz = int(hz / 1000000)
	macProperty("AppleSMBIOS", "SMBIOS", func(data uintptr) {
		if macIO.typeID(data) != macIO.dataID() {
			return
		}
		size := macIO.length(data)
		if size <= 0 || size > 4<<20 {
			return
		}
		if p := macIO.bytes(data); p != nil {
			h.Modules = memoryDevices(unsafe.Slice(p, size))
		}
	})
	if len(h.Modules) > 0 {
		h.MemorySource = "SMBIOS"
	} else if data, err := exec.CommandContext(ctx, "/usr/sbin/system_profiler", "-json", "SPMemoryDataType").Output(); err == nil {
		appleMemory(data, h)
	}
	macProcessorInfo(h)
}

func macSystemLoad(s *hardwareSample) {
	macProperty("AppleSmartBattery", "PowerTelemetryData", func(data uintptr) {
		if macIO.typeID(data) != macIO.dictID() {
			return
		}
		key := macIO.key(0, "SystemLoad", macUTF8)
		if key == 0 {
			return
		}
		defer macIO.release(key)
		value := macIO.get(data, key)
		var mw int64
		if value != 0 && macIO.typeID(value) == macIO.numberID() && macIO.number(value, 4, &mw) && mw > 0 { // kCFNumberSInt64Type
			s.watts("system", float64(mw)/1000)
			if s.powerSource != "" {
				s.powerSource += " + "
			}
			s.powerSource += "AppleSmartBattery"
		}
	})
}

func newHardwareSensor(h *registry.Hardware) *hardwareSensor {
	cpu := macProcessorSensor(h)
	var interval time.Duration
	if cpu != nil {
		interval = cpu.interval
	}
	return &hardwareSensor{background: true, interval: interval, read: func(ctx context.Context, now time.Time) hardwareSample {
		var s hardwareSample
		if cpu != nil {
			s = cpu.read(ctx, now)
		}
		if ctx.Err() == nil {
			macSystemLoad(&s)
		}
		return s
	}, close: func() {
		if cpu != nil && cpu.close != nil {
			cpu.close()
		}
	}}
}
