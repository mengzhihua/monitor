package collect

import (
	"context"
	"os"
	"os/exec"
	"sync"
	"time"

	"github.com/mengzhihua/monitor/core/internal/registry"
)

// Intel Power Gadget is optional. Load only Intel's signed framework, from
// the system location. Never install a driver or enable exclusive PMU access.
const pgLibrary = "/Library/Frameworks/IntelPowerGadget.framework/Versions/A/IntelPowerGadget"

var pg intelPowerGadget
var pgAvailable = sync.OnceValue(func() bool {
	info, err := os.Lstat(pgLibrary)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0022 != 0 {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if exec.CommandContext(ctx, "/usr/bin/codesign", "--verify", "--strict", `-R=anchor apple generic and identifier "com.intel.framework.PowerGadget" and certificate leaf[subject.OU] = "Z3L495V9L4"`, pgLibrary).Run() != nil {
		return false
	}
	return bindHardwareLibrary(pgLibrary, map[string]any{
		"PG_Initialize": &pg.init, "PG_Shutdown": &pg.shutdown, "PG_GetNumPackages": &pg.packages, "PG_GetNumCores": &pg.cores,
		"PG_ReadSample": &pg.sample, "PGSample_Release": &pg.release, "PGSample_GetIAFrequency": &pg.freq,
		"PGSample_GetIACoreFrequency": &pg.coreFreq, "PGSample_GetPackagePower": &pg.watt,
		"PGSample_GetDRAMPower": &pg.dram, "PGSample_GetPackageTemperature": &pg.temp,
		"PG_GetIAMaxFrequency": &pg.maxFrequency,
	}, "PG_GetIAMaxFrequency")
})

func macProcessorInfo(h *registry.Hardware) {
	if pgAvailable() {
		h.MaxMHz = pg.maxMHz(h.BaseMHz)
	}
}

func macProcessorSensor(_ *registry.Hardware) *hardwareSensor {
	if !pgAvailable() {
		return nil
	}
	return pg.sensor()
}
