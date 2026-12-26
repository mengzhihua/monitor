package resmon

import (
	"context"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// macOS may deny per-task counters for processes owned by other users.
// Read one system snapshot instead. The -c flag keeps arguments out of comm.
func (s *Snapshot) inspectProcesses(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/bin/ps", "-axco", "pid=,rss=,time=,etime=,comm=")
	cmd.Env = []string{"LC_ALL=C"}
	data, err := cmd.Output()
	if err != nil {
		return
	}
	rows := parseProcessTable(string(data), int32(cmd.Process.Pid))
	s.rankProcesses(ctx, rows, 20, nil)
}

func parseProcessTable(data string, sampler int32) []candidate {
	var rows []candidate
	for line := range strings.SplitSeq(data, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}
		pid, err := strconv.ParseInt(fields[0], 10, 32)
		if err != nil || pid <= 0 || int32(pid) == sampler {
			continue
		}
		row := candidate{pid: int32(pid)}
		if kib, err := strconv.ParseUint(fields[1], 10, 54); err == nil {
			row.memory, row.memoryOK = kib<<10, true
		}
		used, ok := psSeconds(fields[2])
		elapsed, _ := psSeconds(fields[3])
		if ok && elapsed > 0 {
			row.cpu, row.cpuOK = 100*used/elapsed, true
		}
		if row.cpuOK || row.memoryOK {
			row.name = strings.Join(fields[4:], " ")
			rows = append(rows, row)
		}
	}
	return rows
}

// Darwin reports CPU time as minutes:seconds.hundredths and elapsed time
// as [[days-]hours:]minutes:seconds. Minutes of CPU can exceed 59.
func psSeconds(value string) (float64, bool) {
	var days uint64
	if d, rest, ok := strings.Cut(value, "-"); ok {
		n, err := strconv.ParseUint(d, 10, 32)
		if err != nil {
			return 0, false
		}
		days, value = n, rest
	}
	parts := strings.Split(value, ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0, false
	}
	var seconds uint64
	for _, field := range parts[:len(parts)-1] {
		n, err := strconv.ParseUint(field, 10, 32)
		if err != nil {
			return 0, false
		}
		seconds = 60 * (seconds + n)
	}
	last, fraction, decimal := strings.Cut(parts[len(parts)-1], ".")
	sec, err := strconv.ParseUint(last, 10, 8)
	if err != nil || sec >= 60 {
		return 0, false
	}
	total := float64(days*86400 + seconds + sec)
	if decimal {
		n, err := strconv.ParseUint(fraction, 10, 8)
		if err != nil || len(fraction) != 2 {
			return 0, false
		}
		total += float64(n) / 100
	}
	return total, true
}
