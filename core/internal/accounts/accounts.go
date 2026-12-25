// Package accounts lists local users and groups.
package accounts

import (
	"bufio"
	"os"
	"strings"
)

type User struct {
	Name  string `json:"name"`
	UID   string `json:"uid"`
	GID   string `json:"gid"`
	Home  string `json:"home,omitempty"`
	Shell string `json:"shell,omitempty"`
}

type Group struct {
	Name    string   `json:"name"`
	GID     string   `json:"gid"`
	Members []string `json:"members"`
}

type Snapshot struct {
	Users  []User  `json:"users"`
	Groups []Group `json:"groups"`
	Reason string  `json:"reason,omitempty"`
}

func Inspect() Snapshot {
	users, userErr := parsePasswd(readFile("/etc/passwd"))
	groups, groupErr := parseGroup(readFile("/etc/group"))
	out := Snapshot{Users: users, Groups: groups}
	if userErr != nil && groupErr != nil {
		out.Reason = "无法读取本机账号文件"
	}
	return out
}

func parsePasswd(raw string) ([]User, error) {
	if raw == "" {
		return []User{}, os.ErrNotExist
	}
	out := make([]User, 0)
	scanner := bufio.NewScanner(strings.NewReader(raw))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.Split(line, ":")
		if len(parts) < 7 {
			continue
		}
		out = append(out, User{Name: parts[0], UID: parts[2], GID: parts[3], Home: parts[5], Shell: parts[6]})
	}
	return out, scanner.Err()
}

func parseGroup(raw string) ([]Group, error) {
	if raw == "" {
		return []Group{}, os.ErrNotExist
	}
	out := make([]Group, 0)
	scanner := bufio.NewScanner(strings.NewReader(raw))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.Split(line, ":")
		if len(parts) < 3 {
			continue
		}
		members := []string{}
		if len(parts) > 3 && parts[3] != "" {
			members = strings.Split(parts[3], ",")
		}
		out = append(out, Group{Name: parts[0], GID: parts[2], Members: members})
	}
	return out, scanner.Err()
}

func readFile(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(raw)
}
