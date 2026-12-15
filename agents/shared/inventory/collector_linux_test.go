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

func TestParseLinuxUserSessions(t *testing.T) {
	ids := parseLinuxLoginDSessionIDs("   1596 1001 ubuntu -    -   active no   -\n     20 1000 alice seat0 tty2 online no   -\n", 0)
	if len(ids) != 2 || ids[0] != "1596" || ids[1] != "20" {
		t.Fatalf("ids de sessões logind incorretos: %#v", ids)
	}
	logind := parseLinuxLoginDSessionProperties("1596", "Name=ubuntu\nTimestamp=Tue 2026-12-15 08:17:08 -03\nSeat=\nTTY=pts/1\nRemote=no\nType=tty\nClass=user\nState=active\n")
	if logind.sessionID != "1596" || logind.username != "ubuntu" || logind.state != "active" || logind.typeName != "tty" || logind.logonMs == 0 {
		t.Fatalf("sessão logind incorreta: %#v", logind)
	}
	wayland := parseLinuxLoginDSessionProperties("20", "Name=alice\nSeat=seat0\nTTY=tty2\nType=wayland\nClass=user\nState=online\n")
	if wayland.state != "active" || wayland.typeName != "wayland" {
		t.Fatalf("sessão wayland incorreta: %#v", wayland)
	}
	grouped := parseLinuxLoginDSessionsProperties([]string{"1", "2"}, "Name=andre\nType=tty\nClass=user\nState=active\n\nName=maria\nType=wayland\nClass=user\nState=active\n")
	if len(grouped) != 2 || grouped[0].username != "andre" || grouped[1].sessionID != "2" || grouped[1].typeName != "wayland" {
		t.Fatalf("grupos de sessões logind incorretos: %#v", grouped)
	}

	who := parseLinuxWhoSessions("andre    pts/0        2026-12-15 10:03 (192.0.2.10)\nmaria     tty1         2026-12-15 09:30\n", time.Date(2026, 12, 15, 12, 0, 0, 0, time.Local))
	if len(who) != 2 || who[0].username != "andre" || who[0].logonMs == 0 || who[1].typeName != "console" {
		t.Fatalf("sessões who incorretas: %#v", who)
	}

	last := parseLinuxLastLoggedInUser("reboot   system boot  6.8.0-85-generic Sat Dec 12 00:03   still running\nubuntu   pts/0        198.51.100.10    Sat Dec 12 20:32 - 07:26  (10:53)\n")
	if last != "ubuntu" {
		t.Fatalf("último usuário=%q, esperado ubuntu", last)
	}
}

func TestLinuxBlockParent(t *testing.T) {
	cases := map[string]string{
		"/dev/sda1":      "sda",
		"/dev/sda":       "sda",
		"/dev/nvme0n1p2": "nvme0n1",
		"/dev/nvme0n1":   "nvme0n1",
		"/dev/mmcblk0p1": "mmcblk0",
		"/dev/mmcblk0":   "mmcblk0",
		"/dev/vda1":      "vda",
	}
	for source, expected := range cases {
		if got := linuxBlockParent(source); got != expected {
			t.Errorf("linuxBlockParent(%q) = %q, esperado %q", source, got, expected)
		}
	}
}

func TestLinuxStorageMediaType(t *testing.T) {
	if got := linuxStorageMediaType("nvme0n1", "0", "nvme"); got != "nvme" {
		t.Errorf("nvme esperado, obtido %q", got)
	}
	if got := linuxStorageMediaType("mmcblk0", "0", "mmc"); got != "emmc" {
		t.Errorf("emmc esperado, obtido %q", got)
	}
	if got := linuxStorageMediaType("sda", "0", "sata"); got != "ssd" {
		t.Errorf("ssd esperado para rotational=0, obtido %q", got)
	}
	if got := linuxStorageMediaType("sda", "1", "sata"); got != "hdd" {
		t.Errorf("hdd esperado para rotational=1, obtido %q", got)
	}
	if got := linuxStorageMediaType("sda", "", "unknown"); got != "unknown" {
		t.Errorf("unknown esperado sem rotational, obtido %q", got)
	}
	if got := linuxStorageMediaType("sdb", "0", "usb"); got != "other" {
		t.Errorf("other esperado para usb, obtido %q", got)
	}
}

func TestParseNvidiaSmiCSVLinux(t *testing.T) {
	samples := parseNvidiaSmiCSV("NVIDIA GeForce RTX 3060, 12, 12288, 1024\n")
	if len(samples) != 1 {
		t.Fatalf("amostras incorretas: %#v", samples)
	}
	sample := samples[0]
	if sample.name != "NVIDIA GeForce RTX 3060" || !sample.hasUtilization || sample.utilization != 12 {
		t.Fatalf("amostra incorreta: %#v", sample)
	}
	if sample.memoryTotalBytes != 12288*1024*1024 || sample.memoryUsedBytes != 1024*1024*1024 {
		t.Fatalf("memória incorreta: %#v", sample)
	}
	if len(parseNvidiaSmiCSV("")) != 0 {
		t.Fatal("saída vazia deveria produzir zero amostras")
	}
}
