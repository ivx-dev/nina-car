// nina-car-director-expect: what the car's director is, for nina-car's core (carcore/director/expect.json), from
// nina-narratives at a commit and its own build of workspaces/car:
//
//	cd NARRATIVES/workspaces/car/domains && METIS_HOME=NARRATIVES $METISC build .
//	nina-car-director-expect NARRATIVES NARRATIVES/workspaces/car/domains/build/car.image.v-HASH REV > expect.json
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/nina-ai-dev/nina-car/core/carcore/director"
)

func main() {
	if len(os.Args) != 4 {
		fmt.Fprintln(os.Stderr, "usage: nina-car-director-expect NARRATIVES BUILT_IMAGE REV")
		os.Exit(2)
	}
	e, err := director.Generate(os.Args[1], os.Args[2], os.Args[3])
	if err != nil {
		fmt.Fprintln(os.Stderr, "nina-car-director-expect:", err)
		os.Exit(1)
	}
	b, _ := json.MarshalIndent(e, "", "  ")
	fmt.Println(string(b))
}
