package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// MaxZeroMiB caps ZERO_MIB, which keeps the MiB to bytes conversion far from overflowing.
const MaxZeroMiB = 1024

// Config holds the Action's inputs.
type Config struct {
	// Disks are the block devices to wipe, as given (symlinks not yet resolved).
	Disks []string
	// ZeroMiB is the number of MiB zeroed at the start and at the end of each target.
	ZeroMiB int64
	// Discard issues BLKDISCARD on the whole device first.
	Discard bool
	// DryRun logs the plan and changes nothing.
	DryRun bool
}

// ParseConfig reads the Action's inputs through getenv.
func ParseConfig(getenv func(string) string) (Config, error) {
	cfg := Config{ZeroMiB: 1, Discard: true}

	for _, d := range strings.Split(getenv("DEST_DISKS"), ",") {
		if d = strings.TrimSpace(d); d != "" {
			cfg.Disks = append(cfg.Disks, d)
		}
	}
	if len(cfg.Disks) == 0 {
		return Config{}, errors.New("DEST_DISKS is required: set it to a comma-separated list of block devices, e.g. /dev/sda,/dev/nvme0n1")
	}

	if v := strings.TrimSpace(getenv("ZERO_MIB")); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 0 {
			return Config{}, fmt.Errorf("ZERO_MIB must be a non-negative integer, got %q", v)
		}
		if n > MaxZeroMiB {
			return Config{}, fmt.Errorf("ZERO_MIB must be at most %d, got %d", MaxZeroMiB, n)
		}
		cfg.ZeroMiB = n
	}
	var err error
	if cfg.Discard, err = parseBool(getenv, "DISCARD", true); err != nil {
		return Config{}, err
	}
	if cfg.DryRun, err = parseBool(getenv, "DRY_RUN", false); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func parseBool(getenv func(string) string, key string, def bool) (bool, error) {
	v := strings.TrimSpace(getenv(key))
	if v == "" {
		return def, nil
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return false, fmt.Errorf("%s must be a boolean, got %q", key, v)
	}
	return b, nil
}
