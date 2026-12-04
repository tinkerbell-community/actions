package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestZeroRegions(t *testing.T) {
	const size = 8 * mib
	f, err := os.Create(filepath.Join(t.TempDir(), "disk.img"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	ones := bytes.Repeat([]byte{0xff}, size)
	if _, err := f.WriteAt(ones, 0); err != nil {
		t.Fatal(err)
	}

	regions := []Region{{0, 4096}, {mib + 7, 3 * mib / 2}, {size - 4096, 4096}}
	if err := ZeroRegions(f, regions); err != nil {
		t.Fatal(err)
	}

	want := bytes.Repeat([]byte{0xff}, size)
	for _, r := range regions {
		clear(want[r.Offset : r.Offset+r.Length])
	}
	got := make([]byte, size)
	if _, err := f.ReadAt(got, 0); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		for i := range got {
			if got[i] != want[i] {
				t.Fatalf("first mismatch at offset %d: got %#x want %#x", i, got[i], want[i])
			}
		}
	}
	st, _ := f.Stat()
	if st.Size() != size {
		t.Fatalf("file size changed to %d", st.Size())
	}
}

func TestZeroRegionsPlanned(t *testing.T) {
	const size = 16 * mib
	f, err := os.Create(filepath.Join(t.TempDir(), "disk.img"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteAt(bytes.Repeat([]byte{0xaa}, size), 0); err != nil {
		t.Fatal(err)
	}
	parts := []Partition{{Start: 2 * mib, Size: 6 * mib}, {Start: 8 * mib, Size: 8 * mib}}
	plan := Plan(size, parts, mib)
	if err := ZeroRegions(f, plan); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, size)
	if _, err := f.ReadAt(got, 0); err != nil {
		t.Fatal(err)
	}
	zeroed := map[int]bool{0: true, 2: true, 7: true, 8: true, 15: true}
	for m := range 16 {
		chunk := got[m*mib : (m+1)*mib]
		allZero := bytes.Equal(chunk, make([]byte, mib))
		if zeroed[m] != allZero {
			t.Errorf("MiB %d: zeroed=%v, want %v", m, allZero, zeroed[m])
		}
	}
}

type fakeDevice struct {
	calls []string
}

func (d *fakeDevice) WriteAt(p []byte, _ int64) (int, error) {
	d.calls = append(d.calls, "write")
	return len(p), nil
}
func (d *fakeDevice) Close() error   { return nil }
func (d *fakeDevice) Sync() error    { d.calls = append(d.calls, "sync"); return nil }
func (d *fakeDevice) Discard() error { d.calls = append(d.calls, "discard"); return nil }
func (d *fakeDevice) Rescan() error  { d.calls = append(d.calls, "rescan"); return nil }

func TestWipeDiskOrder(t *testing.T) {
	d := &fakeDevice{}
	cfg := Config{ZeroMiB: 1, Discard: true}
	if err := wipeDisk(discardLogger(), d, "sda", 10*mib, nil, cfg); err != nil {
		t.Fatal(err)
	}
	if d.calls[0] != "discard" || d.calls[len(d.calls)-2] != "sync" || d.calls[len(d.calls)-1] != "rescan" {
		t.Fatalf("unexpected call order %v", d.calls)
	}
}

func TestWipeDiskDryRunChangesNothing(t *testing.T) {
	d := &fakeDevice{}
	cfg := Config{ZeroMiB: 1, Discard: true, DryRun: true}
	if err := wipeDisk(discardLogger(), d, "sda", 10*mib, nil, cfg); err != nil {
		t.Fatal(err)
	}
	if len(d.calls) != 0 {
		t.Fatalf("dry run touched the device: %v", d.calls)
	}
}

func TestWipeDiskNoDiscard(t *testing.T) {
	d := &fakeDevice{}
	cfg := Config{ZeroMiB: 1}
	if err := wipeDisk(discardLogger(), d, "sda", 10*mib, nil, cfg); err != nil {
		t.Fatal(err)
	}
	for _, c := range d.calls {
		if c == "discard" {
			t.Fatal("discard issued although disabled")
		}
	}
}
