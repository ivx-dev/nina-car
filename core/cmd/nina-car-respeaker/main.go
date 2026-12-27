// nina-car-respeaker: parameters of the ReSpeaker 4-mic array's XVF-3000 set over USB control, as Seeed's tuning
// protocol has them (fsttm-live scripts/calib/xvf.py speaks the same). Her echo canceller wants the firmware's AGC off
// and its gain at 1: with the AGC on its gain follows the residual echo and the noise as much as a voice, and the
// canceller removes about 8 dB of her voice instead of 25 (fsttm-live scripts/calib/README.md).
//
//	nina-car-respeaker AGCONOFF 0 AGCGAIN 1   set each, then read each back and print "NAME VALUE"
//	nina-car-respeaker -read AGCONOFF AGCGAIN read only
//
// Exit 0: every value read back is the one set. 1: one is another. 2: a bad argument or a USB error. 3: no array (said
// on nothing). No loop and no waiting: what starts it (udev, a unit) decides when.
//
// Only the parameter request is sent (vendor request 0, as tuning.py sends it); nothing goes to the array's flash, which
// only the firmware's DFU writes, and this never speaks it. Whether a parameter outlives a power cut neither Seeed's
// wiki nor its usb_4_mic_array README says (read 27 December 2026): run it whenever the array appears, and check with
// -read after a power cut.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
)

const (
	exitOff     = 1
	exitError   = 2
	exitNoArray = 3
)

func main() {
	os.Exit(cli(os.Args[1:], "/sys/bus/usb/devices", func(path string) (controlCloser, error) { return openDevice(path) },
		os.Stdout, os.Stderr))
}

type controlCloser interface {
	control
	io.Closer
}

func cli(args []string, sysfs string, open func(string) (controlCloser, error), out, errw io.Writer) int {
	fs := flag.NewFlagSet("nina-car-respeaker", flag.ContinueOnError)
	fs.SetOutput(errw)
	readOnly := fs.Bool("read", false, "read the named parameters, change nothing")
	if err := fs.Parse(args); err != nil {
		return exitError
	}
	sets, err := parseArgs(fs.Args(), *readOnly)
	if err != nil {
		fmt.Fprintln(errw, "nina-car-respeaker:", err)
		return exitError
	}
	path, err := findArray(sysfs)
	if err != nil {
		return exitNoArray
	}
	d, err := open(path)
	if err != nil {
		fmt.Fprintln(errw, "nina-car-respeaker:", err)
		return exitError
	}
	defer d.Close()
	if err := run(d, sets, *readOnly, out); err != nil {
		fmt.Fprintln(errw, "nina-car-respeaker:", err)
		var off errOff
		if errors.As(err, &off) {
			return exitOff
		}
		return exitError
	}
	return 0
}
