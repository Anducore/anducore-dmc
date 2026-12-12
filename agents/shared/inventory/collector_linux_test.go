//go:build linux

package inventory

import (
	"testing"
	"time"
)

func TestParseLinuxMemInfo(t *testing.T) {
	total, available, err := parseLinuxMemInfo("MemTotal:       16384 kB\nMemFree: 1024 kB\nMemAvailable:    8192 kB\n")
	if err != nil {
		t.Fatal(err)
	}
	if total != 16384*1024 || available != 8192*1024 {
		t.Fatalf("memória incorreta: total=%d available=%d", total, available)
	}
}

func TestParseLinuxCPUTimes(t *testing.T) {
	sample, err := parseLinuxCPUTimes("cpu  100 0 200 700 50 0 10 0 0 0\ncpu0 1 0 2 90 5 0 1 0 0 0\n")
	if err != nil {
		t.Fatal(err)
	}
	if sample.total != 1060 || sample.idle != 750 {
		t.Fatalf("amostra incorreta: %#v", sample)
	}
	usage := linuxCPUUsage(sample, linuxCPUTimes{idle: sample.idle + 25, total: sample.total + 100})
	if usage != 75 {
		t.Fatalf("uso de CPU incorreto: %v", usage)
	}
}

func TestParseLinuxNetworkCounters(t *testing.T) {
	at := time.Unix(100, 0)
	sample := parseLinuxNetworkCounters("Inter-|   Receive                                                |  Transmit\n face |bytes    packets errs drop fifo frame compressed multicast|bytes    packets errs drop fifo colls carrier compressed\n    lo: 10 1 0 0 0 0 0 0 10 1 0 0 0 0 0 0\n  eth0: 1000 10 0 0 0 0 0 0 2000 20 0 0 0 0 0 0\n", at)
	if sample.rx != 1000 || sample.tx != 2000 {
		t.Fatalf("contadores incorretos: %#v", sample)
	}
	previous := sample
	current := linuxNetworkCounters{at: at.Add(2 * time.Second), rx: 3000, tx: 5000}
	rx, tx := linuxNetworkRates(previous, current)
	if rx != 1000 || tx != 1500 {
		t.Fatalf("taxas incorretas: rx=%d tx=%d", rx, tx)
	}
}

func TestParseLinuxMounts(t *testing.T) {
	mounts := parseLinuxMounts(`proc /proc proc rw,nosuid,nodev,noexec,relatime 0 0
/dev/sda1 / ext4 rw,relatime 0 0
/dev/sda2 /boot vfat rw,relatime 0 0
/dev/loop0 /snap/core/1 squashfs ro 0 0
server:/share /mnt/nfs nfs4 rw 0 0
tank/data /var/lib/data zfs rw 0 0
`)
	if len(mounts) != 3 {
		t.Fatalf("montagens filtradas incorretamente: %#v", mounts)
	}
	if mounts[0][1] != "/" || mounts[1][1] != "/boot" || mounts[2][2] != "zfs" {
		t.Fatalf("montagens incorretas: %#v", mounts)
	}
}

func TestParseLinuxMemInfoPreservesZeroAvailable(t *testing.T) {
	total, available, err := parseLinuxMemInfo("MemTotal: 1 kB\nMemAvailable: 0 kB\n")
	if err != nil || total != 1024 || available != 0 {
		t.Fatalf("memória incorreta: total=%d available=%d err=%v", total, available, err)
	}
}
