//go:build bench

package main

import (
	"flag"
	"path/filepath"
	"strings"
)

// -judge: only a test build has it (the build tag bench). A product's judge is the image's own; a flag that names a
// folder is a test build's, as a fixture is.
var judgeDirs = flag.String("judge", "", "TEST BUILD ONLY: built folders of judging packages (host.yaml with judges:, image/), colon separated, each taken at its own checksum")

func benchJudges() []string {
	return filepath.SplitList(*judgeDirs)
}

// -hold: only a test build has it. Every request for a plugin's deed of one of these classes of hers is put to her
// director as one that came with no words of the person's own: held for their yes, so that her question and the
// answering turns are her real model's (it always quotes the person, and nothing is held otherwise).
var holdClasses = flag.String("hold", "", "TEST BUILD ONLY: her classes (comma separated) a plugin's deed of which is asked first, as a call with no words of the person's own")

func benchHold() []string {
	var out []string
	for _, c := range strings.Split(*holdClasses, ",") {
		if c = strings.TrimSpace(c); c != "" {
			out = append(out, c)
		}
	}
	return out
}
