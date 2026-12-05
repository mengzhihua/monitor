package collect

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mengzhihua/monitor/core/internal/registry"
)

const defaultSocketOwnerEvery = 30 * time.Second

// socketInodeCache remembers which process holds a socket inode.
// /proc/net is reread on every sample, so states and counts stay live.
// The fd walk runs when a new inode appears or the ownership refresh elapses,
// and is skipped entirely by the chart path.
type socketInodeCache struct {
	mu          sync.Mutex
	at          time.Time
	ownerEvery  time.Duration
	m           map[uint64]int32
	seenByProto map[string]map[uint64]struct{}
	scans       int
}

func (c *socketInodeCache) refreshEvery() time.Duration {
	if c.ownerEvery > 0 {
		return c.ownerEvery
	}
	return defaultSocketOwnerEvery
}

// apply fills PID from the cache. Rows are the live /proc/net snapshot for
// the protocols in protos. Inodes already covered keep their pid. A new inode,
// or an expired owner refresh, walks process fds once. Coverage is replaced
// only for protos in this snapshot, so a tcp request does not forget udp.
// TIME_WAIT and CLOSE have no owner and do not force a walk.
func (c *socketInodeCache) apply(ctx context.Context, root string, rows []ConnRow, protos []string, now time.Time, walk func(context.Context, string) (map[uint64]int32, error)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if now.IsZero() {
		now = time.Now()
	}
	needs := false
	missing := false
	for i := range rows {
		ino := inodeNeedingPID(rows[i])
		if ino == 0 {
			continue
		}
		needs = true
		if !c.inodeSeen(ino) {
			missing = true
			break
		}
	}
	// Unreadable owners stay covered with no pid, so they do not schedule
	// another walk. A socket that appeared since the last walk does.
	due := needs && (c.at.IsZero() || missing || now.Sub(c.at) >= c.refreshEvery())
	if due && walk != nil {
		fresh, err := walk(ctx, root)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
		} else {
			c.m = fresh
			c.at = now
			c.scans++
			c.noteCoverage(protos, rows)
		}
	}
	for i := range rows {
		if !inodeStateNeedsPID(rows[i].State) {
			rows[i].PID = 0
			continue
		}
		if pid, ok := c.m[parseInode(rows[i].Inode)]; ok {
			rows[i].PID = pid
		}
	}
	return nil
}

func (c *socketInodeCache) inodeSeen(ino uint64) bool {
	for _, set := range c.seenByProto {
		if _, ok := set[ino]; ok {
			return true
		}
	}
	return false
}

// noteCoverage replaces the inode set for protocols included in this snapshot.
// Protocols that were not read keep their previous coverage.
func (c *socketInodeCache) noteCoverage(protos []string, rows []ConnRow) {
	if c.seenByProto == nil {
		c.seenByProto = make(map[string]map[uint64]struct{}, len(protos))
	}
	grouped := make(map[string]map[uint64]struct{}, len(protos))
	for _, proto := range protos {
		grouped[proto] = map[uint64]struct{}{}
	}
	for i := range rows {
		set, ok := grouped[rows[i].Protocol]
		if !ok {
			continue
		}
		if ino := parseInode(rows[i].Inode); ino != 0 {
			set[ino] = struct{}{}
		}
	}
	for proto, set := range grouped {
		c.seenByProto[proto] = set
	}
}

func inodeStateNeedsPID(state string) bool {
	switch state {
	case "TIME_WAIT", "CLOSE":
		return false
	default:
		return true
	}
}

func inodeNeedingPID(row ConnRow) uint64 {
	if !inodeStateNeedsPID(row.State) {
		return 0
	}
	return parseInode(row.Inode)
}

func parseInode(s string) uint64 {
	if s == "" || s == "0" {
		return 0
	}
	n, err := strconv.ParseUint(s, 10, 64)
	if err != nil {
		return 0
	}
	return n
}

func (n *netstatCollector) clock() time.Time {
	if n.now != nil {
		return n.now()
	}
	return time.Now()
}

func (n *netstatCollector) socketRoot() string {
	if n == nil || n.readConnections != nil {
		return ""
	}
	if n.procFS != "" {
		return n.procFS
	}
	if runtime.GOOS != "linux" {
		return ""
	}
	if v := os.Getenv("HOST_PROC"); v != "" {
		return v
	}
	return "/proc"
}

func (n *netstatCollector) probeSockets(ctx context.Context) error {
	if root := n.socketRoot(); root != "" {
		_, err := readInto(filepath.Join(root, "net", "tcp"), &n.scratch)
		return err
	}
	_, err := n.read(ctx, "tcp")
	return err
}

func (n *netstatCollector) stateScratch() map[string]float64 {
	if n.tcpStates == nil {
		n.tcpStates = make(map[string]float64, len(tcpStates))
		for _, st := range tcpStates {
			n.tcpStates[strings.ToLower(st)] = 0
		}
		return n.tcpStates
	}
	for id := range n.tcpStates {
		n.tcpStates[id] = 0
	}
	return n.tcpStates
}

type procSocketCounts struct {
	tcp    int
	udp    int
	unix   int
	udpOK  bool
	unixOK bool
}

func (n *netstatCollector) collectProcSockets(ctx context.Context, reg *registry.Registry, now time.Time) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	counts, err := fillProcSocketCounts(n.socketRoot(), &n.scratch, n.stateScratch())
	if err != nil {
		return err
	}
	_ = reg.Collect("ip.tcpsock", now, n.tcpStates)
	if n.sockCounts == nil {
		n.sockCounts = make(map[string]float64, 3)
	} else {
		clear(n.sockCounts)
	}
	n.sockCounts["tcp"] = float64(counts.tcp)
	if counts.udpOK {
		n.sockCounts["udp"] = float64(counts.udp)
	}
	if counts.unixOK {
		n.sockCounts["unix"] = float64(counts.unix)
	}
	_ = reg.Collect("ip.sockstat", now, n.sockCounts)
	return nil
}

func fillProcSocketCounts(root string, buf *[]byte, states map[string]float64) (procSocketCounts, error) {
	var counts procSocketCounts
	b, err := readInto(filepath.Join(root, "net", "tcp"), buf)
	if err != nil {
		return counts, err
	}
	counts.tcp = countTCPStates(b, states)
	b6, err := readInto(filepath.Join(root, "net", "tcp6"), buf)
	if err == nil {
		counts.tcp += countTCPStates(b6, states)
	} else if !os.IsNotExist(err) {
		return counts, err
	}
	if n, ok := readProcCount(filepath.Join(root, "net", "udp"), buf, 10); ok {
		counts.udp += n
		counts.udpOK = true
	}
	if n, ok := readProcCount(filepath.Join(root, "net", "udp6"), buf, 10); ok {
		counts.udp += n
		counts.udpOK = true
	}
	if n, ok := readProcCount(filepath.Join(root, "net", "unix"), buf, 7); ok {
		counts.unix = n
		counts.unixOK = true
	}
	return counts, nil
}

func readProcCount(path string, buf *[]byte, minFields int) (int, bool) {
	b, err := readInto(path, buf)
	if err != nil {
		return 0, false
	}
	return countProcRows(b, minFields), true
}

func countTCPStates(b []byte, states map[string]float64) int {
	n := 0
	eachProcLine(b, func(line []byte, header bool) {
		if header {
			return
		}
		st := nthField(line, 3)
		if st == nil {
			return
		}
		states[tcpStateID(st)]++
		n++
	})
	return n
}

func countProcRows(b []byte, minFields int) int {
	n := 0
	eachProcLine(b, func(line []byte, header bool) {
		if header || nthField(line, minFields-1) == nil {
			return
		}
		n++
	})
	return n
}

func eachProcLine(b []byte, fn func(line []byte, header bool)) {
	header := true
	start := 0
	for i := 0; i <= len(b); i++ {
		if i != len(b) && b[i] != '\n' {
			continue
		}
		line := b[start:i]
		start = i + 1
		if len(line) > 0 && line[len(line)-1] == '\r' {
			line = line[:len(line)-1]
		}
		if len(line) == 0 {
			continue
		}
		fn(line, header)
		header = false
	}
}

func nthField(line []byte, n int) []byte {
	i := 0
	field := 0
	for i < len(line) {
		for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
			i++
		}
		if i >= len(line) {
			break
		}
		start := i
		for i < len(line) && line[i] != ' ' && line[i] != '\t' {
			i++
		}
		if field == n {
			return line[start:i]
		}
		field++
	}
	return nil
}

func tcpStateID(b []byte) string {
	if len(b) == 2 && b[0] == '0' {
		switch b[1] {
		case '1':
			return "established"
		case '2':
			return "syn_sent"
		case '3':
			return "syn_recv"
		case '4':
			return "fin_wait1"
		case '5':
			return "fin_wait2"
		case '6':
			return "time_wait"
		case '7':
			return "close"
		case '8':
			return "close_wait"
		case '9':
			return "last_ack"
		case 'A', 'a':
			return "listen"
		case 'B', 'b':
			return "closing"
		}
	}
	return "close"
}

func tcpStateLabel(st []byte) string {
	switch tcpStateID(st) {
	case "established":
		return "ESTABLISHED"
	case "syn_sent":
		return "SYN_SENT"
	case "syn_recv":
		return "SYN_RECV"
	case "fin_wait1":
		return "FIN_WAIT1"
	case "fin_wait2":
		return "FIN_WAIT2"
	case "time_wait":
		return "TIME_WAIT"
	case "close_wait":
		return "CLOSE_WAIT"
	case "last_ack":
		return "LAST_ACK"
	case "listen":
		return "LISTEN"
	case "closing":
		return "CLOSING"
	default:
		return "CLOSE"
	}
}

type procNetFile struct {
	name     string
	proto    string
	optional bool
}

func procNetFiles(kind string) ([]procNetFile, error) {
	tcp := procNetFile{name: "tcp", proto: "tcp"}
	tcp6 := procNetFile{name: "tcp6", proto: "tcp", optional: true}
	udp := procNetFile{name: "udp", proto: "udp"}
	udp6 := procNetFile{name: "udp6", proto: "udp", optional: true}
	unix := procNetFile{name: "unix", proto: "unix"}
	switch strings.ToLower(kind) {
	case "", "all":
		return []procNetFile{tcp, tcp6, udp, udp6, unix}, nil
	case "tcp":
		return []procNetFile{tcp, tcp6}, nil
	case "tcp4":
		return []procNetFile{tcp}, nil
	case "tcp6":
		return []procNetFile{tcp6}, nil
	case "udp":
		return []procNetFile{udp, udp6}, nil
	case "udp4":
		return []procNetFile{udp}, nil
	case "udp6":
		return []procNetFile{udp6}, nil
	case "unix":
		return []procNetFile{unix}, nil
	case "inet":
		return []procNetFile{tcp, tcp6, udp, udp6}, nil
	case "inet4":
		return []procNetFile{tcp, udp}, nil
	case "inet6":
		return []procNetFile{tcp6, udp6}, nil
	default:
		return nil, fmt.Errorf("invalid kind, %s", kind)
	}
}

func (n *netstatCollector) loadProcConnRows(ctx context.Context, root string, args map[string]string) ([]ConnRow, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var buf []byte
	rows, protos, err := readProcConnRows(root, connectionKind(args), &buf)
	if err != nil {
		return nil, err
	}
	if err := n.inodes.apply(ctx, root, rows, protos, n.clock(), n.resolveWalk); err != nil {
		return nil, err
	}
	return filterConnRows(rows, args), nil
}

func (n *netstatCollector) resolveWalk(ctx context.Context, root string) (map[uint64]int32, error) {
	if n.walkSocket != nil {
		return n.walkSocket(ctx, root)
	}
	return walkSocketInodes(ctx, root)
}

func filterConnRows(rows []ConnRow, args map[string]string) []ConnRow {
	if args == nil {
		return rows
	}
	wantState := strings.ToUpper(args["state"])
	wantProto := strings.ToLower(args["protocol"])
	if wantState == "" && (wantProto == "" || wantProto == "all" || wantProto == "inet") {
		return rows
	}
	out := rows[:0]
	for _, r := range rows {
		if wantProto != "" && wantProto != "all" && wantProto != "inet" && r.Protocol != wantProto {
			continue
		}
		if wantState != "" && !strings.EqualFold(r.State, wantState) {
			continue
		}
		out = append(out, r)
	}
	return out
}

func readProcConnRows(root, kind string, buf *[]byte) ([]ConnRow, []string, error) {
	files, err := procNetFiles(kind)
	if err != nil {
		return nil, nil, err
	}
	var rows []ConnRow
	var protos []string
	seenProto := map[string]struct{}{}
	for _, f := range files {
		b, err := readInto(filepath.Join(root, "net", f.name), buf)
		if err != nil {
			if os.IsNotExist(err) && f.optional {
				continue
			}
			return nil, nil, err
		}
		if _, ok := seenProto[f.proto]; !ok {
			seenProto[f.proto] = struct{}{}
			protos = append(protos, f.proto)
		}
		if f.proto == "unix" {
			rows = appendUnixRows(rows, b)
		} else {
			rows = appendInetRows(rows, b, f.proto)
		}
	}
	return rows, protos, nil
}

func appendInetRows(rows []ConnRow, b []byte, proto string) []ConnRow {
	eachProcLine(b, func(line []byte, header bool) {
		if header {
			return
		}
		local, remote, inode, ok := parseProcNetLine(string(line))
		if !ok || inode == "" {
			return
		}
		state := "NONE"
		if proto == "tcp" {
			state = tcpStateLabel(nthField(line, 3))
		}
		rows = append(rows, ConnRow{
			Protocol: proto, State: state, Local: local, Remote: remote, Inode: inode,
		})
	})
	return rows
}

func appendUnixRows(rows []ConnRow, b []byte) []ConnRow {
	eachProcLine(b, func(line []byte, header bool) {
		if header {
			return
		}
		inode := nthField(line, 6)
		if inode == nil {
			return
		}
		row := ConnRow{Protocol: "unix", State: "NONE", Inode: string(inode)}
		if path := nthField(line, 7); path != nil && nthField(line, 8) == nil {
			row.Local = string(path)
		}
		rows = append(rows, row)
	})
	return rows
}

// walkSocketInodes maps socket inode numbers to a pid by reading
// <root>/<pid>/fd symlinks. Permission and exit races are skipped.
// The first pid seen for an inode wins.
func walkSocketInodes(ctx context.Context, root string) (map[uint64]int32, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	ents, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	out := make(map[uint64]int32)
	for _, ent := range ents {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		pid, ok := procPID(ent.Name())
		if !ok {
			continue
		}
		fds, err := os.ReadDir(filepath.Join(root, ent.Name(), "fd"))
		if err != nil {
			continue
		}
		for _, fd := range fds {
			target, err := os.Readlink(filepath.Join(root, ent.Name(), "fd", fd.Name()))
			if err != nil {
				continue
			}
			ino, ok := socketInodeTarget(target)
			if !ok {
				continue
			}
			if _, exists := out[ino]; !exists {
				out[ino] = pid
			}
		}
	}
	return out, nil
}

func procPID(name string) (int32, bool) {
	if name == "" || name[0] < '1' || name[0] > '9' {
		return 0, false
	}
	var n int64
	for i := 0; i < len(name); i++ {
		c := name[i]
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int64(c-'0')
		if n > 1<<31-1 {
			return 0, false
		}
	}
	return int32(n), true
}

func socketInodeTarget(target string) (uint64, bool) {
	const prefix = "socket:["
	if !strings.HasPrefix(target, prefix) || !strings.HasSuffix(target, "]") {
		return 0, false
	}
	ino := parseInode(target[len(prefix) : len(target)-1])
	return ino, ino != 0
}
