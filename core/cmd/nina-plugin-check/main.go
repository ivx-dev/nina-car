// nina-plugin-check DIR: whether Nina would take the plugin in DIR (plugin.yaml, nina/), as she reads it when it is
// installed: its tools and readings against its messages, and its rules against their digest. -write writes the digest,
// after the rules were built. A plugin whose tools all only read has no nina/rules and no digest. Every tool and verb begins with the plugin's prefix and an underscore: -prefix names it
// (the ledger's column, as IVX's gate passes it); without it they must all have the first tool's. For a plugin's
// build and its CI: exit 1 says what is wrong.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/metis-lang-dev/metis-runtime/pkg/ontolink"

	"github.com/nina-ai-dev/nina-car/core/carcore/port"
)

func main() {
	write := flag.Bool("write", false, "write nina/rules/build/sha256")
	prefix := flag.String("prefix", "", "the plugin's prefix in the ledger (web-radio: radio); none: its first tool's")
	flag.Parse()
	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "nina-plugin-check [-write] [-prefix P] DIR")
		os.Exit(2)
	}
	if err := check(flag.Arg(0), *write, *prefix); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func check(dir string, write bool, prefix string) error {
	p, err := port.ReadPlugin(dir)
	if err != nil {
		return err
	}
	pack, err := port.ReadPack(filepath.Join(dir, "nina"))
	if err != nil {
		return err
	}
	prefix, err = pack.Prefix(prefix)
	if err != nil {
		return err
	}
	if !pack.Rules { // every tool of it only reads: no rules, no digest
		fmt.Printf("%s, id %d: %d tools, prefix %s, model %s, no rules (it only reads)\n", p.Name, p.ID, len(pack.Tools), prefix, pack.Model)
		return nil
	}
	build := filepath.Join(dir, "nina/rules/build")
	sum, err := ontolink.Digest(ontolink.Package{Name: p.Rules(), Dir: build, Image: filepath.Join(build, "image")})
	if err != nil {
		return err
	}
	at := filepath.Join(build, "sha256")
	if write {
		if err := os.WriteFile(at, []byte(sum+"\n"), 0o644); err != nil {
			return err
		}
	}
	if b, _ := os.ReadFile(at); strings.TrimSpace(string(b)) != sum {
		return fmt.Errorf("%s does not have the digest of these rules, %s (-write writes it)", at, sum)
	}
	fmt.Printf("%s, id %d: %d tools, prefix %s, model %s, rules %.12s\n", p.Name, p.ID, len(pack.Tools), prefix, pack.Model, sum)
	return nil
}
