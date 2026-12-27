package diskhealth

import (
	"bytes"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
)

// StandbyMode tells smartctl to skip checks on a sleeping or standby drive
// when supported. A distinct exit code separates it from open errors (2).
const StandbyMode = "standby,3"

// SMARTReading is the common, non-identifying subset used by the inventory
// and the collector. An absent reading is not evidence of a fault or a pass.
type SMARTReading struct {
	Smart       string  `json:"smart,omitempty"`
	Temperature *int    `json:"temperature,omitempty"`
	Hours       *uint64 `json:"power_on_hours,omitempty"`
	Cycles      *uint64 `json:"power_cycles,omitempty"`
	Wear        *uint64 `json:"percentage_used,omitempty"`
}

func ParseSMART(raw []byte, runErr error) SMARTReading {
	var data struct {
		Status      struct{ Passed *bool } `json:"smart_status"`
		Temperature struct{ Current *int }
		Power       struct{ Hours *uint64 } `json:"power_on_time"`
		Cycles      *uint64                 `json:"power_cycle_count"`
		NVMe        struct {
			Wear *uint64 `json:"percentage_used"`
		} `json:"nvme_smart_health_information_log"`
	}
	r := SMARTReading{Smart: "unknown"}
	if bytes.HasPrefix(bytes.TrimSpace(raw), []byte("{")) {
		if json.Unmarshal(raw, &data) == nil {
			if passed := data.Status.Passed; passed != nil {
				if *passed {
					r.Smart = "passed"
				} else {
					r.Smart = "failed"
				}
			}
			r.Temperature, r.Hours, r.Cycles, r.Wear = data.Temperature.Current, data.Power.Hours, data.Cycles, data.NVMe.Wear
		}
	} else {
		r.parseText(string(raw))
	}
	// smartctl exit statuses are bit masks. Bit 3 is a failing disk;
	// other nonzero statuses alone do not imply a failed health check.
	var exit interface{ ExitCode() int }
	code := -1
	if errors.As(runErr, &exit) {
		code = exit.ExitCode()
	}
	if code == 3 && r.Smart == "unknown" {
		return SMARTReading{Smart: "standby"}
	}
	if code >= 0 && code&8 != 0 {
		r.Smart = "failed"
	} else if runErr != nil && r.Smart == "unknown" {
		r.Smart = "unavailable"
	}
	return r
}

func (r *SMARTReading) parseText(text string) {
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSpace(line)
		if key, val, ok := strings.Cut(line, ":"); ok {
			fields := strings.Fields(val)
			if len(fields) == 0 {
				continue
			}
			switch strings.ToLower(strings.TrimSpace(key)) {
			case "smart overall-health self-assessment test result", "smart health status":
				switch strings.TrimRight(strings.ToUpper(fields[0]), "!.") {
				case "FAILED", "FAILING", "BAD":
					r.Smart = "failed"
				case "PASSED", "OK":
					if r.Smart != "failed" {
						r.Smart = "passed"
					}
				}
			case "temperature", "current drive temperature":
				r.Temperature = currentTemp(fields[0])
			case "power on hours", "power-on hours":
				r.Hours = counter(fields[0])
			case "power cycles", "power cycle count":
				r.Cycles = counter(fields[0])
			case "percentage used":
				r.Wear = counter(strings.TrimSuffix(fields[0], "%"))
			}
			continue
		}
		// ATA attribute rows contain normalized values before RAW_VALUE.
		f := strings.Fields(line)
		if len(f) < 10 {
			continue
		}
		switch f[1] {
		case "Temperature_Celsius", "Temperature_Internal":
			r.Temperature = currentTemp(f[9])
		case "Airflow_Temperature_Cel":
			if r.Temperature == nil {
				r.Temperature = currentTemp(f[9])
			}
		case "Power_On_Hours":
			r.Hours = counter(f[9])
		case "Power_Cycle_Count":
			r.Cycles = counter(f[9])
		}
	}
}

func currentTemp(v string) *int {
	if n, err := strconv.Atoi(v); err == nil && n > -100 && n < 150 {
		return &n
	}
	return nil
}

func counter(v string) *uint64 {
	if n, err := strconv.ParseUint(strings.ReplaceAll(v, ",", ""), 10, 64); err == nil {
		return &n
	}
	return nil
}
