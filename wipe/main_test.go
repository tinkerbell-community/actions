package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
)

// openLog records exclusive opens and what is written to the devices they return.
type openLog struct {
	mu       sync.Mutex
	opened   []string // successful opens
	closed   map[string]int
	calls    []string
	attempts []string
	busy     map[string]bool
	openErr  map[string]error
}

func newOpenLog() *openLog {
	return &openLog{closed: map[string]int{}, busy: map[string]bool{}, openErr: map[string]error{}}
}

type loggedDevice struct {
	fakeDevice
	name string
	log  *openLog
}

func (d *loggedDevice) WriteAt(p []byte, off int64) (int, error) {
	d.log.mu.Lock()
	d.log.calls = append(d.log.calls, d.name+":write")
	d.log.mu.Unlock()
	return d.fakeDevice.WriteAt(p, off)
}

func (d *loggedDevice) Discard() error {
	d.log.mu.Lock()
	d.log.calls = append(d.log.calls, d.name+":discard")
	d.log.mu.Unlock()
	return nil
}

func (d *loggedDevice) Close() error {
	d.log.mu.Lock()
	d.log.closed[d.name]++
	d.log.mu.Unlock()
	return nil
}

func (l *openLog) open(name string) (Device, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.attempts = append(l.attempts, name)
	if err := l.openErr[name]; err != nil {
		return nil, err
	}
	if l.busy[name] {
		return nil, fmt.Errorf("open /dev/%s: %w", name, syscall.EBUSY)
	}
	l.opened = append(l.opened, name)
	return &loggedDevice{name: name, log: l}, nil
}

func (l *openLog) deps() deps {
	return deps{resolve: func(p string) (string, error) { return filepath.Base(p), nil }, open: l.open}
}

// twoDisks adds an idle disk sdc to the fake sysfs next to sda (sda1, sda2).
func twoDisks(t *testing.T) Roots {
	t.Helper()
	r := fakeSys(t)
	b := filepath.Join(r.Sys, "class/block")
	write(t, filepath.Join(b, "sdc/dev"), "8:32\n")
	write(t, filepath.Join(b, "sdc/ro"), "0\n")
	write(t, filepath.Join(b, "sdc/size"), "20480\n")
	return r
}

func runWipe(t *testing.T, r Roots, l *openLog, extra map[string]string) error {
	t.Helper()
	m := map[string]string{"DEST_DISKS": "/dev/sdc,/dev/sda"}
	for k, v := range extra {
		m[k] = v
	}
	return run(discardLogger(), r, env(m), l.deps())
}

func TestBusyPartitionRefusesEveryDiskBeforeWriting(t *testing.T) {
	for _, dry := range []string{"false", "true"} {
		t.Run("dryRun="+dry, func(t *testing.T) {
			l := newOpenLog()
			l.busy["sda2"] = true // mounted on the host: invisible to our mountinfo
			err := runWipe(t, twoDisks(t), l, map[string]string{"DRY_RUN": dry})
			if err == nil {
				t.Fatal("expected a refusal")
			}
			if !strings.Contains(err.Error(), "sda2") || !strings.Contains(err.Error(), "in use") {
				t.Errorf("error does not name the busy device: %v", err)
			}
			if len(l.calls) != 0 {
				t.Errorf("wrote despite the refusal: %v", l.calls)
			}
			for _, n := range l.opened {
				if l.closed[n] == 0 {
					t.Errorf("handle for %s leaked", n)
				}
			}
		})
	}
}

func TestBusyWholeDiskIsRefused(t *testing.T) {
	l := newOpenLog()
	l.busy["sda"] = true
	err := runWipe(t, twoDisks(t), l, nil)
	if err == nil || !strings.Contains(err.Error(), "sda") || len(l.calls) != 0 {
		t.Fatalf("err = %v, calls = %v", err, l.calls)
	}
}

func TestOpenFailureRefusesBeforeAnyWrite(t *testing.T) {
	l := newOpenLog()
	l.openErr["sda"] = syscall.ENOMEDIUM
	err := runWipe(t, twoDisks(t), l, nil)
	if err == nil || !strings.Contains(err.Error(), "sda") {
		t.Fatalf("err = %v", err)
	}
	if len(l.calls) != 0 {
		t.Errorf("wrote despite the refusal: %v", l.calls)
	}
}

func TestExclusiveOpensCoverDiskAndPartitionsThenWrite(t *testing.T) {
	l := newOpenLog()
	if err := runWipe(t, twoDisks(t), l, nil); err != nil {
		t.Fatal(err)
	}
	opened := map[string]bool{}
	for _, n := range l.opened {
		opened[n] = true
	}
	for _, n := range []string{"sdc", "sda", "sda1", "sda2"} {
		if !opened[n] {
			t.Errorf("%s was not opened exclusively (opened %v)", n, l.opened)
		}
	}
	if len(l.calls) == 0 {
		t.Fatal("nothing written")
	}
	for _, n := range l.opened {
		if l.closed[n] == 0 {
			t.Errorf("handle for %s leaked", n)
		}
	}
	// Whole-disk handles are reused for writing, not reopened.
	count := map[string]int{}
	for _, n := range l.opened {
		count[n]++
	}
	if count["sda"] != 1 || count["sdc"] != 1 {
		t.Errorf("whole disks reopened: %v", count)
	}
}
