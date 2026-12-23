package collect

import (
	"bytes"
	"encoding/binary"

	"github.com/mengzhihua/monitor/core/internal/registry"
)

// SMBIOS type 17. Skip unpopulated slots, do not infer configured speed from
// Speed, and do not retain serial numbers, asset tags or full DMI records.
func memoryDevices(table []byte) []registry.MemoryModule {
	var devices []registry.MemoryModule
	for len(table) >= 4 && len(devices) < 256 {
		n := int(table[1])
		if n < 4 || n > len(table) || table[0] == 127 {
			break
		}
		end := bytes.Index(table[n:], []byte{0, 0})
		if end < 0 {
			break
		}
		if table[0] == 17 && n >= 19 {
			d := table[:n]
			size := binary.LittleEndian.Uint16(d[12:])
			var capacity uint64
			switch {
			case size == 0 || size == 0xffff:
			case size == 0x7fff:
				if n >= 32 {
					capacity = uint64(binary.LittleEndian.Uint32(d[28:])&0x7fffffff) << 20
				}
			case size&0x8000 != 0:
				capacity = uint64(size&0x7fff) << 10
			default:
				capacity = uint64(size) << 20
			}
			if capacity > 0 {
				var slot string
				names := bytes.SplitN(table[n:n+end], []byte{0}, 257)
				if idx := int(d[16]); idx > 0 && idx <= len(names) {
					slot = hardwareText(string(names[idx-1]))
				}
				devices = append(devices, registry.MemoryModule{Slot: slot, Type: memoryTypes[d[18]], Bytes: capacity, RatedMT: memorySpeed(d, 21, 84), ConfiguredMT: memorySpeed(d, 32, 88)})
			}
		}
		table = table[n+end+2:]
	}
	return devices
}

func memorySpeed(record []byte, offset, extended int) int {
	if len(record) < offset+2 {
		return 0
	}
	speed := int(binary.LittleEndian.Uint16(record[offset:]))
	if speed == 0xffff {
		if len(record) < extended+4 {
			return 0
		}
		speed = int(binary.LittleEndian.Uint32(record[extended:]) & 0x7fffffff)
	}
	if speed > 1000000 {
		return 0
	}
	return speed
}

var memoryTypes = map[byte]string{0x0f: "SDRAM", 0x12: "DDR", 0x13: "DDR2", 0x14: "DDR2 FB-DIMM", 0x18: "DDR3", 0x19: "FBD2", 0x1a: "DDR4", 0x1b: "LPDDR", 0x1c: "LPDDR2", 0x1d: "LPDDR3", 0x1e: "LPDDR4", 0x20: "HBM", 0x21: "HBM2", 0x22: "DDR5", 0x23: "LPDDR5", 0x24: "HBM3"}
