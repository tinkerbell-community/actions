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

// systemDeps are the real, Linux implementations.
var systemDeps = deps{
	resolve: ResolveDevice,
	open: func(name string) (Device, error) {
		d, err := openDevice(name)
		if err != nil {
			return nil, err
		}
		return d, nil
	},
}

// openDevice opens /dev/<name> with O_EXCL, which on a block device means exclusive access (EBUSY
// when in use) rather than file creation.
func openDevice(name string) (*blockDevice, error) {
	f, err := os.OpenFile("/dev/"+name, os.O_RDWR|os.O_EXCL, 0)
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
