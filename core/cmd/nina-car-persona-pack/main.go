// nina-car-persona-pack: a persona package for the car from a persona plugin's folder (personapack, PACKAGE.md).
//
//	nina-car-persona-pack SRC DST    SRC: nina-plugins personas/persona-NAME; DST: the package's folder (not existing)
package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/nina-ai-dev/nina-car/core/carcore/personapack"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: nina-car-persona-pack SRC DST")
		os.Exit(2)
	}
	m, err := personapack.Make(os.Args[1], os.Args[2])
	if err != nil {
		fmt.Fprintln(os.Stderr, "nina-car-persona-pack:", err)
		os.Exit(1)
	}
	fmt.Printf("%s %s: %d bytes, faces %s; left out: %s\n", m.Name, m.Version, m.Bytes, strings.Join(m.Faces, " "),
		strings.Join(m.Left, " "))
}
