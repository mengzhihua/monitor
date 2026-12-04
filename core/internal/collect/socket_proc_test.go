package collect

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mengzhihua/monitor/core/internal/registry"
)

const procTCPHeader = "  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode\n"

func writeProcFile(t *testing.T, root, name, body string) {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func linkSocket(t *testing.T, root, pid, fd, inode string) {
	t.Helper()
	dir := filepath.Join(root, pid, "fd")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("socket:["+inode+"]", filepath.Join(dir, fd)); err != nil {
		t.Fatal(err)
	}
}

func TestProcSocketChartsStayLiveWithoutWalkingFds(t *testing.T) {
	root := t.TempDir()
	writeProcFile(t, root, "net/tcp", procTCPHeader+
		"   0: 0100007F:1F90 00000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 12345 1 0000000000000000 100 0 0 10 0\n"+
		"   1: 0100007F:0050 0100007F:C000 01 00000000:00000000 00:00000000 00000000     0        0 12346 1 0000000000000000 20 4 30 10 -1\n"+
		"   2: 0100007F:0051 00000000:0000 FF 00000000:00000000 00:00000000 00000000     0        0 12347 1 0000000000000000 100 0 0 10 0\n"+
		"   3: short\n")
	writeProcFile(t, root, "net/tcp6", procTCPHeader+
		"   0: local remote 0A\n")
	writeProcFile(t, root, "net/udp", procTCPHeader+
		"   0: 00000000:0035 00000000:0000 07 0 0 0 0 555 extra\n")
	writeProcFile(t, root, "net/unix", "Num RefCount Protocol Flags Type St Inode Path\n"+
		"1 2 0 0 1 1 99999 /tmp/mon.sock\n"+
		"2 2 0 0 2 1 88888\n")
	linkSocket(t, root, "42", "3", "12346")
	linkSocket(t, root, "42", "4", "12346")
	if err := os.Symlink("anon_inode:[eventfd]", filepath.Join(root, "42", "fd", "5")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "self"), 0o755); err != nil {
		t.Fatal(err)
	}

	walks := 0
	n := &netstatCollector{
		procFS: root,
		top:    20,
		walkSocket: func(context.Context, string) (map[uint64]int32, error) {
			walks++
			return map[uint64]int32{}, nil
		},
	}
	reg := registry.New(&registry.Host{UpdateEvery: 1}, nil)
	if err := n.Init(reg); err != nil {
		t.Fatal(err)
	}
	if err := n.Collect(context.Background(), reg, time.Unix(100, 0)); err != nil {
		t.Fatal(err)
	}
	sockCh, _ := reg.Chart("ip.sockstat")
	_, counts := sockCh.LastValues()
	if counts["tcp"] != 4 || counts["udp"] != 1 || counts["unix"] != 2 {
		t.Fatalf("counts=%v", counts)
	}
	tcpCh, _ := reg.Chart("ip.tcpsock")
	_, states := tcpCh.LastValues()
	if states["listen"] != 2 || states["established"] != 1 || states["close"] != 1 || states["time_wait"] != 0 {
		t.Fatalf("states=%v", states)
	}

	writeProcFile(t, root, "net/tcp", procTCPHeader+
		"   0: 0100007F:1F90 00000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 12345 1 0000000000000000 100 0 0 10 0\n"+
		"   1: 0100007F:1F91 00000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 12348 1 0000000000000000 100 0 0 10 0\n")
	if err := n.Collect(context.Background(), reg, time.Unix(101, 0)); err != nil {
		t.Fatal(err)
	}
	_, states = tcpCh.LastValues()
	_, counts = sockCh.LastValues()
	if states["listen"] != 3 || states["established"] != 0 || states["close"] != 0 || counts["tcp"] != 3 {
		t.Fatalf("live update states=%v counts=%v", states, counts)
	}
	if walks != 0 || n.inodes.scans != 0 {
		t.Fatalf("chart walk=%d scans=%d", walks, n.inodes.scans)
	}

	bare := t.TempDir()
	writeProcFile(t, bare, "net/tcp", procTCPHeader+
		"   0: 0100007F:1F90 00000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 1 1 0000000000000000 100 0 0 10 0\n")
	onlyTCP := &netstatCollector{procFS: bare, top: 5}
	reg = registry.New(&registry.Host{UpdateEvery: 1}, nil)
	if err := onlyTCP.Init(reg); err != nil {
		t.Fatal(err)
	}
	if err := onlyTCP.Collect(context.Background(), reg, time.Unix(50, 0)); err != nil {
		t.Fatal(err)
	}
	sockCh, _ = reg.Chart("ip.sockstat")
	_, counts = sockCh.LastValues()
	if _, ok := counts["udp"]; ok || counts["tcp"] != 1 {
		t.Fatalf("missing udp became a value: %v", counts)
	}
	if _, ok := counts["unix"]; ok {
		t.Fatalf("missing unix became a value: %v", counts)
	}
}

func TestProcSocketCountAllocsDoNotScaleWithFds(t *testing.T) {
	root := t.TempDir()
	writeProcFile(t, root, "net/tcp", procTCPHeader+
		"   0: 0100007F:1F90 00000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 12345 1 0000000000000000 100 0 0 10 0\n")
	writeProcFile(t, root, "net/udp", procTCPHeader+
		"   0: 00000000:0035 00000000:0000 07 0 0 0 0 555 extra\n")
	writeProcFile(t, root, "net/unix", "Num RefCount Protocol Flags Type St Inode Path\n1 2 0 0 1 1 9 /tmp/x\n")
	var buf []byte
	states := map[string]float64{}
	for _, st := range tcpStates {
		states[strings.ToLower(st)] = 0
	}
	if _, err := fillProcSocketCounts(root, &buf, states); err != nil {
		t.Fatal(err)
	}
	few := testing.AllocsPerRun(40, func() {
		if _, err := fillProcSocketCounts(root, &buf, states); err != nil {
			t.Fatal(err)
		}
	})
	for pid := 1; pid <= 60; pid++ {
		dir := filepath.Join(root, strconv.Itoa(pid), "fd")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		for fd := 0; fd < 8; fd++ {
			if err := os.Symlink("socket:[12345]", filepath.Join(dir, strconv.Itoa(fd))); err != nil {
				t.Fatal(err)
			}
		}
	}
	many := testing.AllocsPerRun(40, func() {
		if _, err := fillProcSocketCounts(root, &buf, states); err != nil {
			t.Fatal(err)
		}
	})
	if few > 80 || many > few+8 {
		t.Fatalf("count allocs grew with process fds: few=%v many=%v", few, many)
	}
}

func TestSocketInodeCacheTracksNewSocketsWithoutRepeatScans(t *testing.T) {
	root := t.TempDir()
	tcp := procTCPHeader +
		"   0: 0100007F:1F90 00000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 12345 1 0000000000000000 100 0 0 10 0\n" +
		"   1: 0100007F:0050 0100007F:C000 01 00000000:00000000 00:00000000 00000000     0        0 12346 1 0000000000000000 20 4 30 10 -1\n" +
		"   2: 0100007F:0051 00000000:0000 FF 00000000:00000000 00:00000000 00000000     0        0 12347 1 0000000000000000 100 0 0 10 0\n"
	writeProcFile(t, root, "net/tcp", tcp)
	writeProcFile(t, root, "net/udp", procTCPHeader+
		"   0: 00000000:0035 00000000:0000 07 00000000:00000000 00:00000000 00000000     0        0 555 2 0000000000000000\n")
	writeProcFile(t, root, "net/unix", "Num RefCount Protocol Flags Type St Inode Path\n"+
		"1 2 0 0 1 1 99999 /tmp/mon.sock\n"+
		"2 2 0 0 2 1 88888\n")
	linkSocket(t, root, "42", "3", "12346")
	if err := os.Symlink("anon_inode:[eventfd]", filepath.Join(root, "42", "fd", "8")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "self"), 0o755); err != nil {
		t.Fatal(err)
	}

	at := time.Unix(1_700_000_000, 0)
	n := &netstatCollector{
		procFS: root,
		top:    20,
		now:    func() time.Time { return at },
		readProcess: func(context.Context, int32) (string, string) {
			return "nginx", "nginx: worker"
		},
	}
	n.inodes.ownerEvery = 30 * time.Second

	table, err := n.connections(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if n.inodes.scans != 1 {
		t.Fatalf("scans=%d", n.inodes.scans)
	}
	established := connByInode(t, table, "12346")
	if established.PID != 42 || established.Name != "nginx" || established.State != "ESTABLISHED" || established.Local != "127.0.0.1:80" {
		t.Fatalf("established=%+v", established)
	}
	listen := connByInode(t, table, "12345")
	if listen.PID != 0 || listen.State != "LISTEN" || listen.Local != "127.0.0.1:8080" {
		t.Fatalf("listen=%+v", listen)
	}
	closed := connByInode(t, table, "12347")
	if closed.State != "CLOSE" || closed.PID != 0 {
		t.Fatalf("close=%+v", closed)
	}
	unixRow := connByInode(t, table, "99999")
	if unixRow.Protocol != "unix" || unixRow.Local != "/tmp/mon.sock" || unixRow.PID != 0 {
		t.Fatalf("unix=%+v", unixRow)
	}
	udp := connByInode(t, table, "555")
	if udp.Protocol != "udp" || udp.State != "NONE" {
		t.Fatalf("udp=%+v", udp)
	}

	if _, err := n.connections(context.Background(), map[string]string{"state": "ESTABLISHED"}); err != nil {
		t.Fatal(err)
	}
	if n.inodes.scans != 1 {
		t.Fatalf("stable sockets walked again: %d", n.inodes.scans)
	}

	writeProcFile(t, root, "net/tcp", tcp+
		"   4: 0100007F:0053 0100007F:C002 01 00000000:00000000 00:00000000 00000000     0        0 222 1 0000000000000000 100 0 0 10 0\n")
	linkSocket(t, root, "7", "1", "222")
	at = at.Add(time.Second)
	table, err = n.connections(context.Background(), map[string]string{"protocol": "tcp"})
	if err != nil {
		t.Fatal(err)
	}
	fresh := connByInode(t, table, "222")
	if fresh.PID != 7 || fresh.State != "ESTABLISHED" || n.inodes.scans != 2 {
		t.Fatalf("new socket=%+v scans=%d", fresh, n.inodes.scans)
	}

	writeProcFile(t, root, "net/tcp", tcp+
		"   4: 0100007F:0053 0100007F:C002 01 00000000:00000000 00:00000000 00000000     0        0 222 1 0000000000000000 100 0 0 10 0\n"+
		"   5: 0100007F:0054 0100007F:C003 06 00000000:00000000 00:00000000 00000000     0        0 333 1 0000000000000000 100 0 0 10 0\n")
	at = at.Add(time.Second)
	table, err = n.connections(context.Background(), map[string]string{"protocol": "tcp"})
	if err != nil {
		t.Fatal(err)
	}
	tw := connByInode(t, table, "333")
	if tw.State != "TIME_WAIT" || tw.PID != 0 || n.inodes.scans != 2 {
		t.Fatalf("time_wait=%+v scans=%d", tw, n.inodes.scans)
	}

	if err := os.Remove(filepath.Join(root, "42", "fd", "3")); err != nil {
		t.Fatal(err)
	}
	at = at.Add(time.Second)
	table, err = n.connections(context.Background(), map[string]string{"protocol": "tcp"})
	if err != nil {
		t.Fatal(err)
	}
	if row := connByInode(t, table, "12346"); row.PID != 42 || n.inodes.scans != 2 {
		t.Fatalf("cached owner changed early: %+v scans=%d", row, n.inodes.scans)
	}
	at = at.Add(30 * time.Second)
	table, err = n.connections(context.Background(), map[string]string{"protocol": "tcp"})
	if err != nil {
		t.Fatal(err)
	}
	if row := connByInode(t, table, "12346"); row.PID != 0 || n.inodes.scans != 3 {
		t.Fatalf("owner refresh=%+v scans=%d", row, n.inodes.scans)
	}
}

func TestSocketInodeCachePreservesOtherProtocols(t *testing.T) {
	root := t.TempDir()
	writeProcFile(t, root, "net/tcp", procTCPHeader+
		"   1: 0100007F:0050 0100007F:C000 01 00000000:00000000 00:00000000 00000000     0        0 12346 1 0000000000000000 20 4 30 10 -1\n")
	writeProcFile(t, root, "net/udp", procTCPHeader+
		"   0: 00000000:0035 00000000:0000 07 00000000:00000000 00:00000000 00000000     0        0 555 2 0000000000000000\n")
	writeProcFile(t, root, "net/unix", "Num RefCount Protocol Flags Type St Inode Path\n"+
		"1 2 0 0 1 1 99999 /tmp/mon.sock\n")
	linkSocket(t, root, "42", "3", "12346")
	linkSocket(t, root, "9", "4", "555")
	linkSocket(t, root, "3", "1", "99999")

	at := time.Unix(1_700_000_000, 0)
	n := &netstatCollector{
		procFS: root,
		top:    10,
		now:    func() time.Time { return at },
		readProcess: func(context.Context, int32) (string, string) {
			return "proc", "proc"
		},
	}
	n.inodes.ownerEvery = time.Hour

	tcpTable, err := n.connections(context.Background(), map[string]string{"protocol": "tcp"})
	if err != nil {
		t.Fatal(err)
	}
	if row := connByInode(t, tcpTable, "12346"); row.PID != 42 || n.inodes.scans != 1 {
		t.Fatalf("tcp=%+v scans=%d", row, n.inodes.scans)
	}
	udpTable, err := n.connections(context.Background(), map[string]string{"protocol": "udp"})
	if err != nil {
		t.Fatal(err)
	}
	if row := connByInode(t, udpTable, "555"); row.PID != 9 || n.inodes.scans != 2 {
		t.Fatalf("udp=%+v scans=%d", row, n.inodes.scans)
	}
	unixTable, err := n.connections(context.Background(), map[string]string{"protocol": "unix"})
	if err != nil {
		t.Fatal(err)
	}
	if row := connByInode(t, unixTable, "99999"); row.PID != 3 || n.inodes.scans != 3 {
		t.Fatalf("unix=%+v scans=%d", row, n.inodes.scans)
	}
	at = at.Add(time.Second)
	if _, err := n.connections(context.Background(), map[string]string{"protocol": "tcp"}); err != nil {
		t.Fatal(err)
	}
	if _, err := n.connections(context.Background(), map[string]string{"protocol": "udp"}); err != nil {
		t.Fatal(err)
	}
	if _, err := n.connections(context.Background(), map[string]string{"protocol": "unix"}); err != nil {
		t.Fatal(err)
	}
	if n.inodes.scans != 3 {
		t.Fatalf("protocol switch walked again: %d", n.inodes.scans)
	}
}

func TestProcSocketInitAndKindErrors(t *testing.T) {
	n := &netstatCollector{procFS: t.TempDir(), top: 5}
	reg := registry.New(&registry.Host{UpdateEvery: 1}, nil)
	if err := n.Init(reg); err == nil {
		t.Fatal("missing tcp accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := n.connections(ctx, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled=%v", err)
	}
	n = &netstatCollector{procFS: t.TempDir(), top: 5}
	if _, err := n.connections(context.Background(), map[string]string{"protocol": "sctp"}); err == nil || !strings.Contains(err.Error(), "invalid kind") {
		t.Fatalf("kind=%v", err)
	}
}

func TestLinuxProcSocketCollectDoesNotWalk(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("proc net")
	}
	n := &netstatCollector{}
	reg := registry.New(&registry.Host{UpdateEvery: 1}, nil)
	if err := n.Init(reg); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := n.Collect(context.Background(), reg, now); err != nil {
		t.Fatal(err)
	}
	if err := n.Collect(context.Background(), reg, now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if n.inodes.scans != 0 {
		t.Fatalf("steady collect walked fds %d times", n.inodes.scans)
	}
	sock, _ := reg.Chart("ip.sockstat")
	_, counts := sock.LastValues()
	tcp, _ := reg.Chart("ip.tcpsock")
	_, states := tcp.LastValues()
	var sum float64
	for _, v := range states {
		sum += v
	}
	if sum != counts["tcp"] || counts["tcp"] < 0 {
		t.Fatalf("states=%v counts=%v", states, counts)
	}
}

func connByInode(t *testing.T, table Table, inode string) ConnRow {
	t.Helper()
	for _, raw := range table.Rows {
		row := raw.(ConnRow)
		if row.Inode == inode {
			return row
		}
	}
	t.Fatalf("inode %s missing from %+v", inode, table.Rows)
	return ConnRow{}
}
