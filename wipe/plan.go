package main

// Region is a byte range of a device.
type Region struct {
	Offset int64
	Length int64
}

// Partition is a partition of a disk, in bytes.
type Partition struct {
	Start int64
	Size  int64
}

// Plan returns the byte ranges to zero for a disk of diskSize bytes holding parts: the first and
// last zeroBytes of every partition, then the first and last zeroBytes of the whole disk. A target
// of at most 2*zeroBytes is covered by a single region. Partitions are clamped to the disk, and
// those that are empty or start past its end are skipped.
func Plan(diskSize int64, parts []Partition, zeroBytes int64) []Region {
	if zeroBytes <= 0 || diskSize <= 0 {
		return nil
	}
	var regions []Region
	for _, p := range parts {
		if p.Start < 0 || p.Start >= diskSize || p.Size <= 0 {
			continue
		}
		size := min(p.Size, diskSize-p.Start)
		regions = append(regions, edges(p.Start, size, zeroBytes)...)
	}
	return append(regions, edges(0, diskSize, zeroBytes)...)
}

func edges(base, size, zeroBytes int64) []Region {
	if size <= 2*zeroBytes {
		return []Region{{base, size}}
	}
	return []Region{{base, zeroBytes}, {base + size - zeroBytes, zeroBytes}}
}
