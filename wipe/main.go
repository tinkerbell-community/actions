// Command wipe clears the metadata of explicitly named disks so that a machine can be reused.
package main

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	logger.Info("Wipe - clear disk metadata")

	if err := run(logger, DefaultRoots, os.Getenv); err != nil {
		logger.Error(err.Error())
		os.Exit(1)
	}
}

type target struct {
	name  string
	size  int64
	parts []Partition
}

func run(logger *slog.Logger, roots Roots, getenv func(string) string) error {
	cfg, err := ParseConfig(getenv)
	if err != nil {
		return err
	}
	logger.Info("configuration", "disks", cfg.Disks, "zeroMiB", cfg.ZeroMiB, "discard", cfg.Discard, "dryRun", cfg.DryRun)

	// Check every device before touching any of them.
	var targets []target
	var errs []error
	seen := map[string]bool{}
	for _, path := range cfg.Disks {
		name, err := ResolveDevice(path)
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
		logger.Info("target", "path", path, "device", name, "bytes", size, "partitions", len(parts))
		targets = append(targets, target{name, size, parts})
	}
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("refusing to wipe, nothing was written: %w", err)
	}

	for _, t := range targets {
		if err := wipeTarget(logger, t, cfg); err != nil {
			return err
		}
	}
	logger.Info("done")
	return nil
}

func wipeTarget(logger *slog.Logger, t target, cfg Config) error {
	if cfg.DryRun {
		return wipeDisk(logger, nil, t.name, t.size, t.parts, cfg)
	}
	dev, err := openDevice(t.name)
	if err != nil {
		return err
	}
	defer dev.Close()
	return wipeDisk(logger, dev, t.name, t.size, t.parts, cfg)
}
