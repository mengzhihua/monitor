package wsdinv

import (
	"bufio"
	"context"
	"os"
	"strconv"
	"strings"
	"time"

	psnet "github.com/shirou/gopsutil/v4/net"
)

func udpListenState(port int) (listening bool, available bool) {
	sawProc := false
	for _, path := range []string{"/proc/net/udp", "/proc/net/udp6"} {
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		sawProc = true
		if procUDPHasPort(raw, port) {
			return true, true
		}
	}
	if sawProc {
		return false, true
	}
	return gopsutilUDPListening(port)
}

func procUDPHasPort(raw []byte, port int) bool {
	scanner := bufio.NewScanner(strings.NewReader(string(raw)))
	if scanner.Scan() {
	}
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 2 {
			continue
		}
		_, portHex, ok := strings.Cut(fields[1], ":")
		if !ok {
			continue
		}
		got, err := strconv.ParseInt(portHex, 16, 32)
		if err == nil && int(got) == port {
			return true
		}
	}
	return false
}

func gopsutilUDPListening(port int) (bool, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	rows, err := psnet.ConnectionsWithContext(ctx, "udp")
	if err != nil {
		return false, false
	}
	for _, row := range rows {
		if int(row.Laddr.Port) == port {
			return true, true
		}
	}
	return false, true
}
