package dhcpinv

import "testing"

func TestParseDHCPConfigsAndLeases(t *testing.T) {
	ranges := parseDHCPD("subnet 192.168.1.0 netmask 255.255.255.0 {\n  range 192.168.1.100 192.168.1.200;\n}\n")
	if len(ranges) != 1 || ranges[0].Start != "192.168.1.100" || ranges[0].Subnet != "192.168.1.0" {
		t.Fatalf("dhcpd: %+v", ranges)
	}
	dnsmasq := parseDnsmasq("dnsmasq.conf", "dhcp-range=192.168.1.50,192.168.1.150,12h\n")
	if len(dnsmasq) != 1 || dnsmasq[0].End != "192.168.1.150" {
		t.Fatalf("dnsmasq: %+v", dnsmasq)
	}
	leases := parseDHCPLeases("lease 192.168.1.20 {\n  hardware ethernet aa:bb:cc:dd:ee:ff;\n  client-hostname \"nas\";\n}\n")
	if len(leases) != 1 || leases[0].Hostname != "nas" || leases[0].MAC != "aa:bb:cc:dd:ee:ff" {
		t.Fatalf("leases: %+v", leases)
	}
	misc := parseDnsmasqLeases("1735123456 aa:bb:cc:dd:ee:ff 192.168.1.21 phone *\n")
	if len(misc) != 1 || misc[0].Address != "192.168.1.21" || misc[0].Hostname != "phone" {
		t.Fatalf("dnsmasq leases: %+v", misc)
	}
}

func TestInspectReturnsSlices(t *testing.T) {
	snap := Inspect()
	if snap.Ranges == nil || snap.Leases == nil {
		t.Fatalf("nil slices: %+v", snap)
	}
}
