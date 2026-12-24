// nina-plugin-check DIR: whether Nina would take the plugin in DIR (plugin.yaml, nina/), as she reads it when it is
// installed: its tools and readings against its messages, and its rules against their digest. -write writes the digest,
// after the rules were built. A plugin whose tools all only read has no nina/rules and no digest. Every tool and verb begins with the plugin's prefix and an underscore: -prefix names it
// (the ledger's column, as IVX's gate passes it); without it they must all have the first tool's. -car DIR (the car's
// personality, built: nina-car-personality-plugin) also loads its rules into her director as she does when the plugin
// attaches: what her link refuses there (a verb with no command its rules run, a slot of another type) is said here,
// and not only by a plugin that is not taken. For a plugin's build and its CI: exit 1 says what is wrong.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/metis-lang-dev/metis-runtime/pkg/ontolink"
	"github.com/nina-ai-dev/nina-core/core"
	nlog "github.com/nina-ai-dev/nina-core/log"

	"github.com/nina-ai-dev/nina-car/core/carcore/port"
)

func main() {
	write := flag.Bool("write", false, "write nina/rules/build/sha256")
	prefix := flag.String("prefix", "", "the plugin's prefix in the ledger (web-radio: radio); none: its first tool's")
	car := flag.String("car", "", "the car's personality, built: its rules are loaded into her director as at attach")
	flag.Parse()
	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "nina-plugin-check [-write] [-prefix P] [-car PERSONALITY] DIR")
		os.Exit(2)
	}
	if err := check(flag.Arg(0), *write, *prefix, *car); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func check(dir string, write bool, prefix, car string) error {
	p, err := port.ReadPlugin(dir)
	if err != nil {
		return err
	}
	pack, err := port.ReadPack(filepath.Join(dir, "nina"))
	if err != nil {
		return err
	}
	if len(pack.Late) > 0 {
		fmt.Fprintf(os.Stderr, "warning: nina/tools.yaml says no form and uses what is of form 2 (%s): write `form: 2` at its top; without the line such a pack will be refused\n", strings.Join(pack.Late, ", "))
	}
	prefix, err = pack.Prefix(prefix)
	if err != nil {
		return err
	}
	if !pack.Rules { // every tool of it only reads: no rules, no digest
		about := "about " + strings.Join(pack.About, ", ")
		if len(pack.About) == 0 {
			about = "about no class"
			fmt.Fprintln(os.Stderr, "warning: nina/tools.yaml has no about: (the class of hers its tools read, e.g. about: weather): her rules have no word for its card")
		}
		if car != "" && len(pack.About) > 0 { // each is a class of hers, by her director's own table, as she checks at attach
			k, done, err := director(car)
			if err != nil {
				return err
			}
			defer done()
			for _, class := range pack.About {
				if known, _ := k.KnownClass(class); !known {
					return fmt.Errorf("nina/tools.yaml: about: %s is no class of hers", class)
				}
			}
			about += " (her classes)"
		}
		fmt.Printf("%s, id %d: %d tools, prefix %s, model %s (with its sizes %s), no rules (it only reads), %s\n", p.Name, p.ID, len(pack.Tools), prefix, pack.Model, pack.Bound, about)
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
	loaded := ""
	if car != "" {
		kind := ""
		if pack.Things != nil {
			kind = pack.Things.Kind
		}
		if err := loads(car, pack.Keeps(), kind, core.PluginPackage{Plugin: p.Name,
			Pkg: ontolink.Package{Name: p.Rules(), Dir: build, Image: filepath.Join(build, "image"), SHA256: sum}}); err != nil {
			return fmt.Errorf("her director does not take its rules: %w", err)
		}
		loaded = ", loaded into her director"
	}
	fmt.Printf("%s, id %d: %d tools, prefix %s, model %s (with its sizes %s), rules %.12s%s\n", p.Name, p.ID, len(pack.Tools), prefix, pack.Model, pack.Bound, sum, loaded)
	return nil
}

// loads has the plugin's rules loaded into a core of hers with the car's director, as her port does when the plugin
// attaches (port.Agent.load): with a delegate for its deeds and a reader of its state, neither of which is called.
// director: her core with the car's director open, as at her start. done closes it.
func director(car string) (*core.Core, func(), error) {
	images, _ := filepath.Glob(filepath.Join(car, "domains/build/car.image.v-*"))
	if len(images) != 1 {
		return nil, nil, fmt.Errorf("-car %s: %d images in domains/build, not one", car, len(images))
	}
	tmp, err := os.MkdirTemp("", "nina-plugin-check")
	if err != nil {
		return nil, nil, err
	}
	L, err := nlog.Open(filepath.Join(tmp, "log.db"))
	if err != nil {
		os.RemoveAll(tmp)
		return nil, nil, err
	}
	done := func() { L.Close(); os.RemoveAll(tmp) }
	k, err := core.Open(context.Background(), core.Config{Log: L, NoHome: true, Root: tmp, Temperament: "-"})
	if err == nil {
		if err = k.OpenDirector(core.DirectorConfig{Image: images[0], Ontology: filepath.Join(car, "domains/ontology")}); err != nil {
			err = fmt.Errorf("-car %s: %w", car, err)
		}
	}
	if err != nil {
		done()
		return nil, nil, err
	}
	return k, done, nil
}

func loads(car string, keeps []string, kind string, pp core.PluginPackage) error {
	k, done, err := director(car)
	if err != nil {
		return err
	}
	defer done()
	pp.Carry = func(context.Context, string, ontolink.Frame) (core.Carried, error) {
		return core.Carried{}, errors.New("a check does nothing")
	}
	pp.Read = func(context.Context, string, map[string]any) (string, error) {
		return "", errors.New("a check reads nothing")
	}
	if err := k.LoadPackage(pp); err != nil {
		return err
	}
	if kind != "" { // tools.yaml's things: kind: a type its port has, as she checks at the load
		if err := k.PackageThing(pp.Plugin, "", kind); err != nil {
			return fmt.Errorf("nina/tools.yaml: things: kind: %w", err)
		}
	}
	for _, class := range keeps { // readings.yaml's going: a class its rules begin or end, as she checks at the load
		if err := k.PackageGoing(pp.Plugin, class, false); err != nil {
			return fmt.Errorf("nina/readings.yaml: going: %w", err)
		}
	}
	return nil
}
