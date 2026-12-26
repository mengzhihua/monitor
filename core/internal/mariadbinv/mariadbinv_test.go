package mariadbinv

import "testing"

func TestParseMyCnfReadsListenSettingsWithoutSecrets(t *testing.T) {
	snap := Snapshot{Port: 3306}
	parseMyCnf("[client]\npassword = secret\n\n[mysqld]\nport = 3307\nbind-address = 127.0.0.1\nsocket = /run/mysqld/mysqld.sock\ndatadir = /var/lib/mysql\nssl-key = /etc/mysql/server.key\n", &snap)
	if snap.Port != 3307 || snap.BindAddress != "127.0.0.1" || snap.Socket != "/run/mysqld/mysqld.sock" || snap.DataDir != "/var/lib/mysql" {
		t.Fatalf("cnf: %+v", snap)
	}
}

func TestInspectDoesNotPanic(t *testing.T) {
	_ = Inspect()
}
