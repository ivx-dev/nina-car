// nina-car-persona-pack: a person's package for the car (carcore/personapack/PACKAGE.md), made of a persona plugin's folder, or
// checked as her core in the car checks it.
//
//	nina-car-persona-pack [-about TEXT] ID SRC DST    ID: its number in IVX's ledger (manifests/addresses.yaml); SRC: nina-plugins
//	                                                  personas/persona-NAME; DST: the package's folder, persona-NAME, not existing;
//	                                                  TEXT: its description, where SRC has none
//	nina-car-persona-pack -check DIR...               each a person's package: 0 when all are
package main

import (
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/nina-ai-dev/nina-car/core/carcore/personapack"
)

func main() {
	about := flag.String("about", "", "its description on the marketplace's page: who it is, the credit, the terms")
	check := flag.Bool("check", false, "check the packages' folders, and make nothing")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: nina-car-persona-pack [-about TEXT] ID SRC DST\n       nina-car-persona-pack -check DIR...")
	}
	flag.Parse()
	args := flag.Args()
	if *check && len(args) > 0 {
		failed := false
		for _, dir := range args {
			b, err := personapack.Check(dir)
			if err != nil {
				failed = true
				fmt.Fprintln(os.Stderr, "nina-car-persona-pack:", err)
				continue
			}
			fmt.Printf("%s %s: a person's package%s\n", b.Plugin, b.Version, wakes(b.WakeWord != nil))
		}
		if failed {
			os.Exit(1)
		}
		return
	}
	if len(args) != 3 {
		flag.Usage()
		os.Exit(2)
	}
	id, err := strconv.ParseUint(args[0], 10, 32)
	if err != nil {
		flag.Usage()
		os.Exit(2)
	}
	m, err := personapack.Make(args[1], args[2], uint32(id), *about)
	if err != nil {
		fmt.Fprintln(os.Stderr, "nina-car-persona-pack:", err)
		os.Exit(1)
	}
	fmt.Printf("%s %s, id %d: %d bytes, faces %s%s\n", m.Name, m.Version, id, m.Bytes, strings.Join(m.Faces, " "), wakes(m.Wakes))
}

func wakes(has bool) string {
	if has {
		return ""
	}
	return "; NO WAKE WORD: only a hand wakes this one, its name does not"
}
