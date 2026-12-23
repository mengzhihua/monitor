package collect

import (
	"context"
	"encoding/binary"
	"strconv"
	"time"
	"unsafe"

	"github.com/mengzhihua/monitor/core/internal/registry"
	"golang.org/x/sys/windows"
	winreg "golang.org/x/sys/windows/registry"
)

var windowsPower = windows.NewLazySystemDLL("powrprof.dll").NewProc("CallNtPowerInformation")

func detectPlatformHardware(_ context.Context, h *registry.Hardware) {
	if k, err := winreg.OpenKey(winreg.LOCAL_MACHINE, `HARDWARE\DESCRIPTION\System\CentralProcessor\0`, winreg.QUERY_VALUE); err == nil {
		name, _, _ := k.GetStringValue("ProcessorNameString")
		h.CPUModel = hardwareText(name)
		k.Close()
	}
	if k, err := winreg.OpenKey(winreg.LOCAL_MACHINE, `HARDWARE\DESCRIPTION\System\BIOS`, winreg.QUERY_VALUE); err == nil {
		name, _, _ := k.GetStringValue("SystemProductName")
		h.Machine = hardwareText(name)
		k.Close()
	}
	firmware := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetSystemFirmwareTable")
	if firmware.Find() != nil {
		return
	}
	const rsmb = 0x52534d42
	size, _, _ := firmware.Call(rsmb, 0, 0, 0)
	if size < 8 || size > 4<<20 {
		return
	}
	data := make([]byte, size)
	n, _, _ := firmware.Call(rsmb, 0, uintptr(unsafe.Pointer(&data[0])), size)
	if n < 8 || n > size {
		return
	}
	length := uintptr(binary.LittleEndian.Uint32(data[4:8]))
	if length <= n-8 {
		h.Modules = memoryDevices(data[8 : 8+length])
		if len(h.Modules) > 0 {
			h.MemorySource = "SMBIOS"
		}
	}
}

type processorPowerInfo struct{ Number, MaxMHz, CurrentMHz, Limit, MaxIdle, Idle uint32 }
type batteryPowerInfo struct {
	AC, Present, Charging, Discharging byte
	Spare                              [4]byte
	MaxCapacity, Remaining             uint32
	Rate                               int32
	Estimated, Alert1, Alert2          uint32
}

func newHardwareSensor(h *registry.Hardware) *hardwareSensor {
	if windowsPower.Find() != nil {
		return nil
	}
	processors := make([]processorPowerInfo, min(max(1, h.LogicalCPUs), 256))
	return &hardwareSensor{read: func(ctx context.Context, now time.Time) hardwareSample {
		s := hardwareSample{source: "Windows ProcessorInformation", powerSource: "Windows SystemBatteryState"}
		const processorInformation = 11
		const systemBatteryState = 5
		res, _, _ := windowsPower.Call(processorInformation, 0, 0, uintptr(unsafe.Pointer(&processors[0])), uintptr(len(processors))*unsafe.Sizeof(processors[0]))
		if res == 0 {
			for i, p := range processors {
				s.clock("cpu"+strconv.Itoa(i), float64(p.CurrentMHz))
			}
		}
		var b batteryPowerInfo
		res, _, _ = windowsPower.Call(systemBatteryState, 0, 0, uintptr(unsafe.Pointer(&b)), unsafe.Sizeof(b))
		if res == 0 && b.Present != 0 {
			if b.Discharging != 0 && b.Rate < 0 && b.Rate != -1 {
				s.watts("battery_discharge", -float64(b.Rate)/1000)
			}
			if b.Charging != 0 && b.Rate > 0 {
				s.watts("battery_charge", float64(b.Rate)/1000)
			}
		}
		return s
	}}
}
