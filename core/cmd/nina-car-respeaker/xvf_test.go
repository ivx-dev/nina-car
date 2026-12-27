package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unsafe"
)

// array plays the XVF-3000's side of the protocol: values by (id, offset); a float is answered as a mantissa and an
// exponent, as the firmware does. deaf: writes are taken and change nothing.
type array struct {
	vals  map[[2]int32]float64
	deaf  bool
	calls []string
}

func newArray() *array {
	return &array{vals: map[[2]int32]float64{{19, 0}: 1, {19, 3}: 4.5}} // the firmware's default: AGC on
}

func (a *array) Close() error { return nil }

func (a *array) Control(rt, req uint8, value, index uint16, data []byte) (int, error) {
	a.calls = append(a.calls, fmt.Sprintf("%#x/%d/%#x/%d/%d", rt, req, value, index, len(data)))
	switch rt {
	case 0x40:
		off := int32(binary.LittleEndian.Uint32(data[0:4]))
		var v float64
		if binary.LittleEndian.Uint32(data[8:12]) == 1 {
			v = float64(int32(binary.LittleEndian.Uint32(data[4:8])))
		} else {
			v = float64(math.Float32frombits(binary.LittleEndian.Uint32(data[4:8])))
		}
		if !a.deaf {
			a.vals[[2]int32{int32(index), off}] = v
		}
		return len(data), nil
	case 0xC0:
		off := int32(value & 0x3f)
		v := a.vals[[2]int32{int32(index), off}]
		var m, e int32
		if value&0x40 != 0 {
			m = int32(v)
		} else {
			m, e = int32(math.Round(v*(1<<20))), -20
		}
		binary.LittleEndian.PutUint32(data[0:4], uint32(m))
		binary.LittleEndian.PutUint32(data[4:8], uint32(e))
		return 8, nil
	}
	return 0, fmt.Errorf("request type %#x", rt)
}

// sysfs: a USB devices folder with a hub, another device and (unless absent) the array on bus 1 as device 7
func sysfs(t *testing.T, withArray bool) string {
	root := t.TempDir()
	dev := func(name, vendor, product, bus, num string) {
		d := filepath.Join(root, name)
		os.MkdirAll(d, 0o755)
		for k, v := range map[string]string{"idVendor": vendor, "idProduct": product, "busnum": bus, "devnum": num} {
			os.WriteFile(filepath.Join(d, k), []byte(v+"\n"), 0o644)
		}
	}
	dev("usb1", "1d6b", "0002", "1", "1")
	dev("1-1.3", "046d", "0825", "1", "4")
	if withArray {
		dev("1-1.2", "2886", "0018", "1", "7")
	}
	os.MkdirAll(filepath.Join(root, "1-1.2:1.0"), 0o755) // an interface: no idVendor
	return root
}

// The bytes Seeed's protocol carries, as xvf.py packs them: struct.pack("iii", 0, 0, 1) for AGCONOFF 0 and
// struct.pack("ifi", 3, 1.0, 0) for AGCGAIN 1.
func TestItsWritesAreSeeedsBytes(t *testing.T) {
	if got := writePayload(params["AGCONOFF"], 0); !bytes.Equal(got, []byte{0, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0}) {
		t.Errorf("AGCONOFF 0: % x", got)
	}
	if got := writePayload(params["AGCGAIN"], 1); !bytes.Equal(got, []byte{3, 0, 0, 0, 0, 0, 0x80, 0x3f, 0, 0, 0, 0}) {
		t.Errorf("AGCGAIN 1: % x", got)
	}
	if v, _ := readValue(params["AGCGAIN"], []byte{0, 0, 0, 0x40, 0xe2, 0xff, 0xff, 0xff}); v != 1 { // 2^30 · 2^-30
		t.Errorf("a float read: %g", v)
	}
}

func TestItSetsReadsBackAndSaysSo(t *testing.T) {
	a := newArray()
	var out, errw bytes.Buffer
	open := func(path string) (controlCloser, error) {
		if path != "/dev/bus/usb/001/007" {
			t.Errorf("opened %s", path)
		}
		return a, nil
	}
	if code := cli([]string{"AGCONOFF", "0", "AGCGAIN", "1"}, sysfs(t, true), open, &out, &errw); code != 0 {
		t.Fatalf("exit %d: %s", code, errw.String())
	}
	if out.String() != "AGCONOFF 0\nAGCGAIN 1\n" {
		t.Errorf("said %q", out.String())
	}
	want := "0x40/0/0x0/19/12 0x40/0/0x0/19/12 0xc0/0/0xc0/19/8 0xc0/0/0x83/19/8" // two writes, then two reads
	if got := strings.Join(a.calls, " "); got != want {
		t.Errorf("requests %s, want %s", got, want)
	}
}

// CONTROL: an array that keeps its old values is caught by the read back.
func TestAValueNotTakenIsAFailure(t *testing.T) {
	a := newArray()
	a.deaf = true
	var out, errw bytes.Buffer
	code := cli([]string{"AGCONOFF", "0", "AGCGAIN", "1"}, sysfs(t, true), func(string) (controlCloser, error) { return a, nil }, &out, &errw)
	if code != exitOff || !strings.Contains(errw.String(), "AGCONOFF is 1, set 0") {
		t.Errorf("exit %d, said %q", code, errw.String())
	}
}

func TestReadingChangesNothing(t *testing.T) {
	a := newArray()
	var out, errw bytes.Buffer
	if code := cli([]string{"-read", "AGCONOFF", "AGCGAIN"}, sysfs(t, true), func(string) (controlCloser, error) { return a, nil }, &out, &errw); code != 0 {
		t.Fatalf("exit %d: %s", code, errw.String())
	}
	if out.String() != "AGCONOFF 1\nAGCGAIN 4.5\n" {
		t.Errorf("said %q", out.String())
	}
	for _, c := range a.calls {
		if strings.HasPrefix(c, "0x40") {
			t.Error("a write:", c)
		}
	}
}

func TestWithoutAnArrayItEndsQuietly(t *testing.T) {
	var out, errw bytes.Buffer
	opened := false
	code := cli([]string{"AGCONOFF", "0"}, sysfs(t, false), func(string) (controlCloser, error) { opened = true; return newArray(), nil }, &out, &errw)
	if code != exitNoArray || out.Len()+errw.Len() != 0 || opened {
		t.Errorf("exit %d, out %q, err %q, opened %v", code, out.String(), errw.String(), opened)
	}
}

func TestBadArgumentsTouchNothing(t *testing.T) {
	for _, args := range [][]string{{}, {"AGCONOFF"}, {"AGCONOF", "0"}, {"AGCONOFF", "0.5"}, {"AGCGAIN", "x"}, {"AGCGAIN", "NaN"}} {
		var out, errw bytes.Buffer
		opened := false
		code := cli(args, sysfs(t, true), func(string) (controlCloser, error) { opened = true; return newArray(), nil }, &out, &errw)
		if code != exitError || opened {
			t.Errorf("%q: exit %d, opened %v", args, code, opened)
		}
	}
}

// usbdevfs_ctrltransfer is 24 bytes on a 64-bit kernel, and USBDEVFS_CONTROL is _IOWR('U', 0, it): 0xc0185500.
func TestTheIoctlIsTheKernels(t *testing.T) {
	var c ctrlTransfer
	if s := unsafe.Sizeof(c); s != 24 {
		t.Errorf("the transfer is %d bytes", s)
	}
	// the fields where the kernel reads them: wValue 2, wIndex 4, wLength 6, timeout 8, data 16
	if got := [5]uintptr{unsafe.Offsetof(c.value), unsafe.Offsetof(c.index), unsafe.Offsetof(c.length), unsafe.Offsetof(c.timeout),
		unsafe.Offsetof(c.data)}; got != [5]uintptr{2, 4, 6, 8, 16} {
		t.Errorf("fields at %v", got)
	}
	if usbdevfsControl != 0xc0185500 {
		t.Errorf("USBDEVFS_CONTROL %#x", usbdevfsControl)
	}
}
