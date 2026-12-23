// nina-car-persona-pack: a persona package for the car from a persona plugin's folder (personapack, PACKAGE.md).
//
//	nina-car-persona-pack ID SRC DST    ID: its number in IVX's ledger (manifests/addresses.yaml);
//	                                    SRC: nina-plugins personas/persona-NAME; DST: the package's folder (not existing)
package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/nina-ai-dev/nina-car/core/carcore/personapack"
)

func main() {
	id, err := strconv.ParseUint(os.Args[min(1, len(os.Args)-1)], 10, 32)
	if len(os.Args) != 4 || err != nil {
		fmt.Fprintln(os.Stderr, "usage: nina-car-persona-pack ID SRC DST")
		os.Exit(2)
	}
	m, err := personapack.Make(os.Args[2], os.Args[3], uint32(id))
	if err != nil {
		fmt.Fprintln(os.Stderr, "nina-car-persona-pack:", err)
		os.Exit(1)
	}
	fmt.Printf("%s %s, id %d: %d bytes, faces %s; left out: %s\n", m.Name, m.Version, id, m.Bytes, strings.Join(m.Faces, " "),
		strings.Join(m.Left, " "))
}
