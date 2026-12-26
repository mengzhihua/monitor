package mariadbinv

import (
	"bufio"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

func unixListening(path string) bool {
	conn, err := net.DialTimeout("unix", path, 200*time.Millisecond)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

func tcpListening(port int) bool {
	if _, err := os.Stat("/proc/net/tcp"); err == nil {
		return procTCPListening(port)
	}
	return dialLocal(port)
}

func procTCPListening(port int) bool {
	for _, path := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		scanner := bufio.NewScanner(strings.NewReader(string(raw)))
		if scanner.Scan() {
		}
		for scanner.Scan() {
			fields := strings.Fields(scanner.Text())
			if len(fields) < 4 || fields[3] != "0A" {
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
	}
	return false
}

func dialLocal(port int) bool {
	for _, host := range localListenHosts() {
		conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(port)), 200*time.Millisecond)
		if err != nil {
			continue
		}
		_ = conn.Close()
		return true
	}
	return false
}

func localListenHosts() []string {
	hosts := []string{"127.0.0.1", "::1"}
	seen := map[string]bool{"127.0.0.1": true, "::1": true}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return hosts
	}
	for _, addr := range addrs {
		var ip net.IP
		switch value := addr.(type) {
		case *net.IPNet:
			ip = value.IP
		case *net.IPAddr:
			ip = value.IP
		}
		if ip == nil || ip.IsUnspecified() {
			continue
		}
		host := ip.String()
		if seen[host] {
			continue
		}
		seen[host] = true
		hosts = append(hosts, host)
	}
	return hosts
}
