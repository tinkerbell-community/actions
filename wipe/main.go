// Command wipe clears the metadata of explicitly named disks so that a machine can be reused.
package main

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"syscall"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	logger.Info("Wipe - clear disk metadata")

	if err := run(logger, DefaultRoots, os.Getenv, systemDeps); err != nil {
		logger.Error(err.Error())
		os.Exit(1)
	}
}

type target struct {
	name  string
	size  int64
	parts []Partition
	// dev is the whole-disk handle, opened exclusively during the checks and used for writing.
	dev Device
}

// deps are the parts of run that touch real devices, injectable for tests.
type deps struct {
	// resolve returns the kernel name of the block device at a path.
	resolve func(path string) (string, error)
	// open opens the named block device for writing.
	open func(name string) (Device, error)
}

func run(logger *slog.Logger, roots Roots, getenv func(string) string, d deps) error {
	cfg, err := ParseConfig(getenv)
	if err != nil {
		return err
	}
	logger.Info("configuration", "disks", cfg.Disks, "zeroMiB", cfg.ZeroMiB, "discard", cfg.Discard, "dryRun", cfg.DryRun)

	// Check every device, and open each exclusively, before touching any of them.
	var targets []*target
	defer func() {
		for _, t := range targets {
			t.dev.Close()
		}
	}()
	var errs []error
	seen := map[string]bool{}
	for _, path := range cfg.Disks {
		name, err := d.resolve(path)
		if err == nil {
			err = roots.CheckDisk(name)
		}
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if seen[name] {
			logger.Warn("device listed more than once, wiping it once", "device", name, "path", path)
			continue
		}
		seen[name] = true
		size, parts, err := roots.Geometry(name)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", name, err))
			continue
		}
		dev, err := openExclusive(d, roots, name)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		logger.Info("target", "path", path, "device", name, "bytes", size, "partitions", len(parts))
		targets = append(targets, &target{name, size, parts, dev})
	}
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("refusing to wipe, nothing was written: %w", err)
	}

	for _, t := range targets {
		if err := wipeDisk(logger, t.dev, t.name, t.size, t.parts, cfg); err != nil {
			return err
		}
	}
	logger.Info("done")
	return nil
}

// openExclusive opens the whole disk and each of its partitions exclusively. On Linux that fails
// with EBUSY when any of them is mounted (in any mount namespace, for any filesystem), used as
// swap or held by device-mapper or md, which /proc/self/mountinfo inside the Action cannot show.
// The partition handles are closed again, since the writes to partitions go through the disk
// handle; the disk handle is returned open.
func openExclusive(d deps, roots Roots, disk string) (Device, error) {
	partNames, err := roots.PartitionNames(disk)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", disk, err)
	}
	var opened []Device
	closeAll := func() {
		for _, o := range opened {
			o.Close()
		}
	}
	for _, n := range append([]string{disk}, partNames...) {
		dev, err := d.open(n)
		if err != nil {
			closeAll()
			if errors.Is(err, syscall.EBUSY) {
				return nil, fmt.Errorf("/dev/%s is in use (mounted, swap or held by another device, possibly on the host): %w", n, err)
			}
			return nil, fmt.Errorf("cannot open /dev/%s exclusively: %w", n, err)
		}
		opened = append(opened, dev)
	}
	for _, o := range opened[1:] {
		o.Close()
	}
	return opened[0], nil
}
