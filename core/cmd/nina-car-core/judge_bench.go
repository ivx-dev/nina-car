//go:build bench

package main

import (
	"flag"
	"path/filepath"
)

// -judge: only a test build has it (the build tag bench). A product's judge is the image's own; a flag that names a
// folder is a test build's, as a fixture is.
var judgeDirs = flag.String("judge", "", "TEST BUILD ONLY: built folders of judging packages (host.yaml with judges:, image/), colon separated, each taken at its own checksum")

func benchJudges() []string {
	return filepath.SplitList(*judgeDirs)
}
