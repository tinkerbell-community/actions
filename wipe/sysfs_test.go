package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const mountinfoFixture = `22 28 0:21 / /sys rw,nosuid,nodev,noexec,relatime shared:7 - sysfs sysfs rw
28 1 259:2 / / rw,relatime shared:1 - ext4 /dev/nvme0n1p2 rw
35 28 8:17 / /data rw,relatime shared:20 - xfs /dev/sdb1 rw
40 28 0:50 /sub dir /mnt/with\040space rw - btrfs /dev/sdc rw,subvolid=5
`

func TestParseMountinfo(t *testing.T) {
	got, err := ParseMountinfo(strings.NewReader(mountinfoFixture))
	if err != nil {
		t.Fatal(err)
	}
	for _, dev := range []string{"0:21", "259:2", "8:17", "0:50"} {
		if !got[dev] {
			t.Errorf("missing %s in %v", dev, got)
		}
	}
	if got["8:16"] {
		t.Error("unexpected 8:16")
	}
}

func TestParseMountinfoMalformed(t *testing.T) {
	if _, err := ParseMountinfo(strings.NewReader("garbage\n")); err == nil {
		t.Fatal("want error for a malformed line")
	}
}

const swapsFixture = `Filename				Type		Size		Used		Priority
/dev/sda2                               partition	8388604		0		-2
/swapfile                               file		1024		0		-3
`

func TestParseSwaps(t *testing.T) {
	got, err := ParseSwaps(strings.NewReader(swapsFixture))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"/dev/sda2", "/swapfile"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// fakeSys builds a sysfs tree with disk sda (8:0) holding sda1 (8:1) and sda2 (8:2).
func fakeSys(t *testing.T) Roots {
	t.Helper()
	root := t.TempDir()
	sys := filepath.Join(root, "sys")
	b := filepath.Join(sys, "class/block")
	write(t, filepath.Join(b, "sda/dev"), "8:0\n")
	write(t, filepath.Join(b, "sda/ro"), "0\n")
	write(t, filepath.Join(b, "sda/size"), "20480\n")
	write(t, filepath.Join(b, "sda/sda1/dev"), "8:1\n")
	write(t, filepath.Join(b, "sda/sda1/partition"), "1\n")
	write(t, filepath.Join(b, "sda/sda1/start"), "2048\n")
	write(t, filepath.Join(b, "sda/sda1/size"), "4096\n")
	write(t, filepath.Join(b, "sda/sda2/dev"), "8:2\n")
	write(t, filepath.Join(b, "sda/sda2/partition"), "2\n")
	write(t, filepath.Join(b, "sda/sda2/start"), "6144\n")
	write(t, filepath.Join(b, "sda/sda2/size"), "14336\n")
	// /sys/class/block/<name> entries are symlinks in real sysfs; a plain dir is enough here,
	// but add the partition path as a symlink to mirror it.
	if err := os.Symlink(filepath.Join(b, "sda/sda1"), filepath.Join(b, "sda1")); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(b, "sdb/dev"), "8:16\n")
	write(t, filepath.Join(b, "sdb/ro"), "1\n")
	write(t, filepath.Join(b, "sdb/size"), "100\n")

	proc := filepath.Join(root, "proc")
	write(t, filepath.Join(proc, "self/mountinfo"), "28 1 259:2 / / rw - ext4 /dev/nvme0n1p2 rw\n")
	write(t, filepath.Join(proc, "swaps"), "Filename Type Size Used Priority\n")
	return Roots{Sys: sys, Proc: proc}
}

func TestDiskGeometry(t *testing.T) {
	r := fakeSys(t)
	size, parts, err := r.Geometry("sda")
	if err != nil {
		t.Fatal(err)
	}
	if size != 20480*512 {
		t.Errorf("size = %d", size)
	}
	want := []Partition{{Start: 2048 * 512, Size: 4096 * 512}, {Start: 6144 * 512, Size: 14336 * 512}}
	if !reflect.DeepEqual(parts, want) {
		t.Errorf("parts = %v, want %v", parts, want)
	}
}

func TestCheckDiskOK(t *testing.T) {
	r := fakeSys(t)
	if err := r.CheckDisk("sda"); err != nil {
		t.Fatal(err)
	}
}

func TestCheckDiskRefusals(t *testing.T) {
	tests := []struct {
		name    string
		disk    string
		mutate  func(t *testing.T, r Roots)
		wantErr string
	}{
		{name: "partition", disk: "sda1", wantErr: "partition"},
		{name: "read-only", disk: "sdb", wantErr: "read-only"},
		{name: "unknown", disk: "nope", wantErr: "nope"},
		{
			name: "disk mounted", disk: "sda", wantErr: "mounted",
			mutate: func(t *testing.T, r Roots) {
				t.Helper()
				write(t, filepath.Join(r.Proc, "self/mountinfo"), "28 1 8:0 / /x rw - ext4 /dev/sda rw\n")
			},
		},
		{
			name: "partition mounted", disk: "sda", wantErr: "mounted",
			mutate: func(t *testing.T, r Roots) {
				t.Helper()
				write(t, filepath.Join(r.Proc, "self/mountinfo"), "28 1 8:2 / / rw - ext4 /dev/sda2 rw\n")
			},
		},
		{
			name: "disk has a holder", disk: "sda", wantErr: "dm-0",
			mutate: func(t *testing.T, r Roots) {
				t.Helper()
				write(t, filepath.Join(r.blockDir("sda"), "holders/dm-0/uevent"), "")
			},
		},
		{
			name: "partition has a holder", disk: "sda", wantErr: "md127",
			mutate: func(t *testing.T, r Roots) {
				t.Helper()
				write(t, filepath.Join(r.blockDir("sda"), "sda2/holders/md127/uevent"), "")
			},
		},
		{
			name: "swap on partition", disk: "sda", wantErr: "swap",
			mutate: func(t *testing.T, r Roots) {
				t.Helper()
				write(t, filepath.Join(r.Proc, "swaps"), "Filename Type Size Used Priority\n/dev/sda2 partition 1 0 -2\n")
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := fakeSys(t)
			if tt.mutate != nil {
				tt.mutate(t, r)
			}
			err := r.CheckDisk(tt.disk)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("err = %v, want containing %q", err, tt.wantErr)
			}
		})
	}
}

func TestResolveDeviceRejectsNonBlock(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "file")
	write(t, f, "x")
	if _, err := ResolveDevice(f); err == nil || !strings.Contains(err.Error(), "block device") {
		t.Fatalf("err = %v", err)
	}
	if _, err := ResolveDevice(filepath.Join(dir, "missing")); err == nil {
		t.Fatal("want error for missing path")
	}
}
