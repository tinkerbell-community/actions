package main

import (
	"errors"
	"fmt"
	"os"
	"unsafe"

	"golang.org/x/sys/unix"
)

// blockDevice is a Device backed by an opened block device node.
type blockDevice struct {
	*os.File
}

func openDevice(name string) (*blockDevice, error) {
	f, err := os.OpenFile("/dev/"+name, os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	return &blockDevice{f}, nil
}

func (d *blockDevice) Discard() error {
	size, err := d.Seek(0, 2)
	if err != nil {
		return err
	}
	rng := [2]uint64{0, uint64(size)}
	_, _, errno := unix.Syscall(unix.SYS_IOCTL, d.Fd(), unix.BLKDISCARD, uintptr(unsafe.Pointer(&rng)))
	if errno != 0 {
		return errno
	}
	return nil
}

func (d *blockDevice) Rescan() error {
	if err := unix.IoctlSetInt(int(d.Fd()), unix.BLKRRPART, 0); err != nil {
		return fmt.Errorf("BLKRRPART: %w", err)
	}
	return nil
}

func isDiscardUnsupported(err error) bool {
	return errors.Is(err, unix.EOPNOTSUPP) || errors.Is(err, unix.ENOTTY) || errors.Is(err, unix.ENOSYS)
}

func isRescanIgnorable(err error) bool {
	return errors.Is(err, unix.EBUSY) || errors.Is(err, unix.EINVAL)
}
