package main

import (
	"fmt"
	"io"
	"log/slog"
)

const bufSize = 1 << 20

// Device is a block device (or, in tests, a regular file) that can be wiped.
type Device interface {
	io.WriterAt
	io.Closer
	Sync() error
	// Discard issues BLKDISCARD on the whole device. ErrDiscardUnsupported means it is not supported.
	Discard() error
	// Rescan asks the kernel to re-read the partition table (BLKRRPART).
	Rescan() error
}

// ZeroRegions writes zeros over each region.
func ZeroRegions(w io.WriterAt, regions []Region) error {
	zeros := make([]byte, bufSize)
	for _, r := range regions {
		for done := int64(0); done < r.Length; {
			n := min(r.Length-done, bufSize)
			if _, err := w.WriteAt(zeros[:n], r.Offset+done); err != nil {
				return fmt.Errorf("zeroing %d bytes at offset %d: %w", n, r.Offset+done, err)
			}
			done += n
		}
	}
	return nil
}

// wipeDisk wipes one disk; name is used for logging only.
func wipeDisk(logger *slog.Logger, dev Device, name string, size int64, parts []Partition, cfg Config) error {
	logger = logger.With("device", name)
	regions := Plan(size, parts, cfg.ZeroMiB<<20)

	if cfg.Discard {
		logger.Info("discard whole device", "offset", 0, "bytes", size, "dryRun", cfg.DryRun)
		if !cfg.DryRun {
			if err := dev.Discard(); err != nil {
				if !isDiscardUnsupported(err) {
					return fmt.Errorf("discarding %s: %w", name, err)
				}
				logger.Warn("discard not supported, continuing", "error", err.Error())
			}
		}
	}
	for _, r := range regions {
		logger.Info("zero region", "offset", r.Offset, "bytes", r.Length, "dryRun", cfg.DryRun)
	}
	if cfg.DryRun {
		logger.Info("dry run: nothing changed", "sync", true, "rescan", true)
		return nil
	}
	if err := ZeroRegions(dev, regions); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	logger.Info("fsync")
	if err := dev.Sync(); err != nil {
		return fmt.Errorf("syncing %s: %w", name, err)
	}
	logger.Info("re-read partition table")
	if err := dev.Rescan(); err != nil {
		if !isRescanIgnorable(err) {
			return fmt.Errorf("re-reading partition table of %s: %w", name, err)
		}
		logger.Warn("partition table re-read failed, ignoring", "error", err.Error())
	}
	return nil
}
