package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// the array's USB ids (Seeed ReSpeaker 4-mic array, XVF-3000)
const vendor, product = "2886", "0018"

// param: one of the XVF-3000's parameters: its id (the request's index), its offset in it, and whether it is an int
type param struct {
	name   string
	id     uint16
	offset int32
	isInt  bool
}

// params: the XVF-3000's parameters by name (Seeed's tuning.py, as fsttm-live scripts/calib/xvf.py lists them)
var params = map[string]param{}

func init() {
	for _, p := range []param{
		{"AECFREEZEONOFF", 18, 7, true}, {"AECNORM", 18, 19, false}, {"AECPATHCHANGE", 18, 25, true}, {"RT60", 18, 26, false},
		{"HPFONOFF", 18, 27, true}, {"RT60ONOFF", 18, 28, true}, {"AECSILENCELEVEL", 18, 30, false}, {"AECSILENCEMODE", 18, 31, true},
		{"AGCONOFF", 19, 0, true}, {"AGCMAXGAIN", 19, 1, false}, {"AGCDESIREDLEVEL", 19, 2, false}, {"AGCGAIN", 19, 3, false},
		{"AGCTIME", 19, 4, false}, {"CNIONOFF", 19, 5, true}, {"FREEZEONOFF", 19, 6, true}, {"STATNOISEONOFF", 19, 8, true},
		{"GAMMA_NS", 19, 9, false}, {"MIN_NS", 19, 10, false}, {"NONSTATNOISEONOFF", 19, 11, true}, {"GAMMA_NN", 19, 12, false},
		{"MIN_NN", 19, 13, false}, {"ECHOONOFF", 19, 14, true}, {"GAMMA_E", 19, 15, false}, {"GAMMA_ETAIL", 19, 16, false},
		{"GAMMA_ENL", 19, 17, false}, {"NLATTENONOFF", 19, 18, true}, {"NLAEC_MODE", 19, 20, true}, {"SPEECHDETECTED", 19, 22, true},
		{"FSBUPDATED", 19, 23, true}, {"FSBPATHCHANGE", 19, 24, true}, {"TRANSIENTONOFF", 19, 29, true}, {"VOICEACTIVITY", 19, 32, true},
		{"STATNOISEONOFF_SR", 19, 33, true}, {"NONSTATNOISEONOFF_SR", 19, 34, true}, {"GAMMA_NS_SR", 19, 35, false},
		{"GAMMA_NN_SR", 19, 36, false}, {"MIN_NS_SR", 19, 37, false}, {"MIN_NN_SR", 19, 38, false}, {"GAMMAVAD_SR", 19, 39, false},
		{"DOAANGLE", 21, 0, true},
	} {
		params[p.name] = p
	}
}

// setting: a parameter and the value it is set to (unused when only reading)
type setting struct {
	p param
	v float64
}

// parseArgs: NAME VALUE pairs; with readOnly, names alone. Every name must be known, every value a number.
func parseArgs(args []string, readOnly bool) ([]setting, error) {
	if len(args) == 0 {
		return nil, fmt.Errorf("no parameter named (for her canceller: AGCONOFF 0 AGCGAIN 1)")
	}
	step := 2
	if readOnly {
		step = 1
	} else if len(args)%2 != 0 {
		return nil, fmt.Errorf("NAME VALUE pairs: %q has no value", args[len(args)-1])
	}
	var out []setting
	for i := 0; i < len(args); i += step {
		p, ok := params[args[i]]
		if !ok {
			return nil, fmt.Errorf("no parameter %q", args[i])
		}
		s := setting{p: p}
		if !readOnly {
			v, err := strconv.ParseFloat(args[i+1], 64)
			if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
				return nil, fmt.Errorf("%s: %q is not a number", p.name, args[i+1])
			}
			if p.isInt && v != math.Trunc(v) {
				return nil, fmt.Errorf("%s takes a whole number, not %s", p.name, args[i+1])
			}
			s.v = v
		}
		out = append(out, s)
	}
	return out, nil
}

// control: a USB control transfer on the array's endpoint 0
type control interface {
	Control(requestType, request uint8, value, index uint16, data []byte) (int, error)
}

// writePayload: what a write carries: the offset, the value (int32, or float32), and 1 for an int, 0 for a float
func writePayload(p param, v float64) []byte {
	var b bytes.Buffer
	binary.Write(&b, binary.LittleEndian, p.offset)
	if p.isInt {
		binary.Write(&b, binary.LittleEndian, int32(v))
		binary.Write(&b, binary.LittleEndian, int32(1))
	} else {
		binary.Write(&b, binary.LittleEndian, float32(v))
		binary.Write(&b, binary.LittleEndian, int32(0))
	}
	return b.Bytes()
}

// readValue: a read's 8 bytes: an int is the first; a float is the first times 2 to the second
func readValue(p param, b []byte) (float64, error) {
	if len(b) < 8 {
		return 0, fmt.Errorf("%s: %d bytes read, want 8", p.name, len(b))
	}
	a := int32(binary.LittleEndian.Uint32(b[0:4]))
	e := int32(binary.LittleEndian.Uint32(b[4:8]))
	if p.isInt {
		return float64(a), nil
	}
	return float64(a) * math.Pow(2, float64(e)), nil
}

func write(d control, p param, v float64) error {
	_, err := d.Control(0x40, 0, 0, p.id, writePayload(p, v))
	if err != nil {
		return fmt.Errorf("%s: write: %w", p.name, err)
	}
	return nil
}

func read(d control, p param) (float64, error) {
	cmd := uint16(0x80) | uint16(p.offset)
	if p.isInt {
		cmd |= 0x40
	}
	b := make([]byte, 8)
	n, err := d.Control(0xC0, 0, cmd, p.id, b)
	if err != nil {
		return 0, fmt.Errorf("%s: read: %w", p.name, err)
	}
	return readValue(p, b[:n])
}

// errOff: a value read back is not the one set
type errOff struct{ msg string }

func (e errOff) Error() string { return e.msg }

// run sets each (unless only reading), then reads each back, one "NAME VALUE" line each.
func run(d control, sets []setting, readOnly bool, out io.Writer) error {
	if !readOnly {
		for _, w := range sets {
			if err := write(d, w.p, w.v); err != nil {
				return err
			}
		}
	}
	var off []string
	for _, w := range sets {
		got, err := read(d, w.p)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "%s %g\n", w.p.name, got)
		if !readOnly && math.Abs(got-w.v) > 1e-3*math.Max(1, math.Abs(w.v)) {
			off = append(off, fmt.Sprintf("%s is %g, set %g", w.p.name, got, w.v))
		}
	}
	if len(off) > 0 {
		return errOff{strings.Join(off, "; ")}
	}
	return nil
}

// findArray: the array's device node under /dev/bus/usb, from the USB devices in sysfs (root: /sys/bus/usb/devices).
func findArray(root string) (string, error) {
	dirs, _ := filepath.Glob(filepath.Join(root, "*", "idVendor"))
	for _, v := range dirs {
		dir := filepath.Dir(v)
		if attr(dir, "idVendor") != vendor || attr(dir, "idProduct") != product {
			continue
		}
		bus, err1 := strconv.Atoi(attr(dir, "busnum"))
		dev, err2 := strconv.Atoi(attr(dir, "devnum"))
		if err1 != nil || err2 != nil {
			continue
		}
		return fmt.Sprintf("/dev/bus/usb/%03d/%03d", bus, dev), nil
	}
	return "", fmt.Errorf("no ReSpeaker array (%s:%s) under %s", vendor, product, root)
}

func attr(dir, name string) string {
	b, _ := os.ReadFile(filepath.Join(dir, name))
	return strings.TrimSpace(string(b))
}
