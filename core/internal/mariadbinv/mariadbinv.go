// Package mariadbinv inventories the local MariaDB or MySQL service without credentials.
package mariadbinv

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type Snapshot struct {
	Listening       bool   `json:"listening"`
	SocketListening bool   `json:"socket_listening"`
	Port            int    `json:"port"`
	BindAddress     string `json:"bind_address,omitempty"`
	Socket          string `json:"socket,omitempty"`
	DataDir         string `json:"datadir,omitempty"`
	Engine          string `json:"engine,omitempty"`
	Reason          string `json:"reason,omitempty"`
}

func Inspect() Snapshot {
	out := Snapshot{Port: 3306}
	for _, path := range configPaths() {
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		parseMyCnf(string(raw), &out)
		if out.Engine == "" {
			if strings.Contains(path, "mariadb") {
				out.Engine = "mariadb"
			} else {
				out.Engine = "mysql"
			}
		}
	}
	applyListen(&out)
	if !out.Listening && !out.SocketListening && out.DataDir == "" && out.Socket == "" && out.Engine == "" {
		out.Reason = "未检测到本机 MariaDB 服务"
	}
	return out
}

func applyListen(out *Snapshot) {
	out.Listening = tcpListening(out.Port)
	out.SocketListening = out.Socket != "" && unixListening(out.Socket)
}

func parseMyCnf(raw string, out *Snapshot) {
	section := ""
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.ToLower(strings.TrimSpace(line[1 : len(line)-1]))
			continue
		}
		if section != "" && section != "mysqld" && section != "mariadb" && section != "server" {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.ToLower(strings.TrimSpace(key))
		value = strings.Trim(strings.TrimSpace(value), `"'`)
		if secretKey(key) {
			continue
		}
		switch key {
		case "port":
			if port, err := strconv.Atoi(value); err == nil && port > 0 {
				out.Port = port
			}
		case "bind-address", "bind_address":
			out.BindAddress = value
		case "socket":
			out.Socket = value
		case "datadir":
			out.DataDir = value
		}
	}
}

func secretKey(key string) bool {
	return strings.Contains(key, "password") || strings.Contains(key, "passwd") || strings.Contains(key, "secret") || strings.Contains(key, "ssl-key") || strings.Contains(key, "ssl_key")
}

func configPaths() []string {
	paths := []string{"/etc/mysql/my.cnf", "/etc/my.cnf", "/etc/mysql/mariadb.cnf"}
	for _, dir := range []string{"/etc/mysql/mariadb.conf.d", "/etc/mysql/mysql.conf.d", "/etc/mysql/conf.d"} {
		matches, _ := filepath.Glob(filepath.Join(dir, "*.cnf"))
		paths = append(paths, matches...)
	}
	return paths
}
