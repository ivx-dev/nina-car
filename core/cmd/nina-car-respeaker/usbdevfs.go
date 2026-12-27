package main

import (
	"fmt"
	"os"
	"runtime"
	"unsafe"

	"golang.org/x/sys/unix"
)

// usbdevfs_ctrltransfer (linux/usbdevice_fs.h), the same layout on amd64 and arm64
type ctrlTransfer struct {
	requestType uint8
	request     uint8
	value       uint16
	index       uint16
	length      uint16
	timeout     uint32 // ms
	data        unsafe.Pointer
}

// USBDEVFS_CONTROL: _IOWR('U', 0, struct usbdevfs_ctrltransfer)
const usbdevfsControl = 3<<30 | uintptr(unsafe.Sizeof(ctrlTransfer{}))<<16 | 'U'<<8 | 0

// device: the array's node, opened for control transfers on endpoint 0 (no interface is claimed: the sound driver
// keeps its own)
type device struct{ f *os.File }

func openDevice(path string) (*device, error) {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	return &device{f}, nil
}

func (d *device) Close() error { return d.f.Close() }

func (d *device) Control(requestType, request uint8, value, index uint16, data []byte) (int, error) {
	if len(data) == 0 {
		return 0, fmt.Errorf("a control transfer without data")
	}
	var pin runtime.Pinner
	pin.Pin(&data[0])
	defer pin.Unpin()
	t := ctrlTransfer{requestType: requestType, request: request, value: value, index: index, length: uint16(len(data)),
		timeout: 1000, data: unsafe.Pointer(&data[0])}
	n, _, errno := unix.Syscall(unix.SYS_IOCTL, d.f.Fd(), usbdevfsControl, uintptr(unsafe.Pointer(&t)))
	if errno != 0 {
		return 0, errno
	}
	return int(n), nil
}
