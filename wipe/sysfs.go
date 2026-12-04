package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const sectorSize = 512

// Roots are the locations of sysfs and procfs, injectable for tests.
type Roots struct {
	Sys  string
	Proc string
}

// DefaultRoots are the real /sys and /proc.
var DefaultRoots = Roots{Sys: "/sys", Proc: "/proc"}

func (r Roots) blockDir(name string) string { return filepath.Join(r.Sys, "class/block", name) }

func (r Roots) readString(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(b)), nil
}

func (r Roots) readInt(path string) (int64, error) {
	s, err := r.readString(path)
	if err != nil {
		return 0, err
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", path, err)
	}
	return n, nil
}

type partInfo struct {
	name string
	devn string
	Partition
}

func (r Roots) partitions(disk string) ([]partInfo, error) {
	dir := r.blockDir(disk)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var parts []partInfo
	for _, e := range entries {
		pdir := filepath.Join(dir, e.Name())
		if _, err := os.Stat(filepath.Join(pdir, "partition")); err != nil {
			continue
		}
		start, err := r.readInt(filepath.Join(pdir, "start"))
		if err != nil {
			return nil, err
		}
		size, err := r.readInt(filepath.Join(pdir, "size"))
		if err != nil {
			return nil, err
		}
		devn, err := r.readString(filepath.Join(pdir, "dev"))
		if err != nil {
			return nil, err
		}
		parts = append(parts, partInfo{
			name:      e.Name(),
			devn:      devn,
			Partition: Partition{Start: start * sectorSize, Size: size * sectorSize},
		})
	}
	sort.Slice(parts, func(i, j int) bool { return parts[i].Start < parts[j].Start })
	return parts, nil
}

// PartitionNames returns the kernel names of the partitions of disk.
func (r Roots) PartitionNames(disk string) ([]string, error) {
	parts, err := r.partitions(disk)
	if err != nil {
		return nil, err
	}
	return partNames(parts), nil
}

// Geometry returns the size in bytes of disk and its partitions, from sysfs.
func (r Roots) Geometry(disk string) (int64, []Partition, error) {
	sectors, err := r.readInt(filepath.Join(r.blockDir(disk), "size"))
	if err != nil {
		return 0, nil, err
	}
	infos, err := r.partitions(disk)
	if err != nil {
		return 0, nil, err
	}
	parts := make([]Partition, 0, len(infos))
	for _, p := range infos {
		parts = append(parts, p.Partition)
	}
	return sectors * sectorSize, parts, nil
}

// CheckDisk refuses anything but a writable, whole, unmounted disk with no active swap.
func (r Roots) CheckDisk(name string) error {
	dir := r.blockDir(name)
	if _, err := os.Stat(dir); err != nil {
		return fmt.Errorf("%s: not found in sysfs: %w", name, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "partition")); err == nil {
		return fmt.Errorf("%s is a partition, not a whole disk", name)
	}
	if ro, err := r.readString(filepath.Join(dir, "ro")); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	} else if ro == "1" {
		return fmt.Errorf("%s is read-only", name)
	}

	devn, err := r.readString(filepath.Join(dir, "dev"))
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	parts, err := r.partitions(name)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	devByNum := map[string]string{devn: name}
	names := map[string]bool{name: true}
	for _, p := range parts {
		devByNum[p.devn] = p.name
		names[p.name] = true
	}

	for _, n := range append([]string{name}, partNames(parts)...) {
		holders, err := os.ReadDir(filepath.Join(r.blockDir(name), holderPath(name, n)))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("%s: %w", n, err)
		}
		if len(holders) > 0 {
			return fmt.Errorf("%s is in use by %s (a device-mapper, LVM, md or crypt device is active on it)", n, holders[0].Name())
		}
	}

	f, err := os.Open(filepath.Join(r.Proc, "self/mountinfo"))
	if err != nil {
		return fmt.Errorf("reading mountinfo: %w", err)
	}
	defer f.Close()
	mounted, err := ParseMountinfo(f)
	if err != nil {
		return err
	}
	for num, n := range devByNum {
		if mounted[num] {
			return fmt.Errorf("%s is mounted (%s, %s)", name, n, num)
		}
	}

	sf, err := os.Open(filepath.Join(r.Proc, "swaps"))
	if err != nil {
		return fmt.Errorf("reading swaps: %w", err)
	}
	defer sf.Close()
	swaps, err := ParseSwaps(sf)
	if err != nil {
		return err
	}
	for _, s := range swaps {
		resolved := s
		if rp, err := filepath.EvalSymlinks(s); err == nil {
			resolved = rp
		}
		if n := filepath.Base(resolved); names[n] {
			return fmt.Errorf("%s has active swap (%s)", name, s)
		}
	}
	return nil
}

// ParseMountinfo returns the set of major:minor numbers of mounted devices.
func ParseMountinfo(rd io.Reader) (map[string]bool, error) {
	out := map[string]bool{}
	sc := bufio.NewScanner(rd)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	for sc.Scan() {
		line := sc.Text()
		if strings.TrimSpace(line) == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 5 || !strings.Contains(fields[2], ":") {
			return nil, fmt.Errorf("malformed mountinfo line: %q", line)
		}
		out[fields[2]] = true
	}
	return out, sc.Err()
}

// ParseSwaps returns the swap paths listed in /proc/swaps.
func ParseSwaps(rd io.Reader) ([]string, error) {
	var out []string
	sc := bufio.NewScanner(rd)
	first := true
	for sc.Scan() {
		if first { // header
			first = false
			continue
		}
		if f := strings.Fields(sc.Text()); len(f) > 0 {
			out = append(out, f[0])
		}
	}
	return out, sc.Err()
}

// ResolveDevice resolves symlinks and returns the kernel name of the block device at path.
func ResolveDevice(path string) (string, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", fmt.Errorf("%s: %w", path, err)
	}
	st, err := os.Stat(resolved)
	if err != nil {
		return "", fmt.Errorf("%s: %w", path, err)
	}
	if st.Mode()&os.ModeDevice == 0 || st.Mode()&os.ModeCharDevice != 0 {
		return "", fmt.Errorf("%s (%s) is not a block device", path, resolved)
	}
	return filepath.Base(resolved), nil
}

func partNames(parts []partInfo) []string {
	names := make([]string, 0, len(parts))
	for _, p := range parts {
		names = append(names, p.name)
	}
	return names
}

// holderPath is the holders directory of n relative to the disk's sysfs directory.
func holderPath(disk, n string) string {
	if n == disk {
		return "holders"
	}
	return filepath.Join(n, "holders")
}
