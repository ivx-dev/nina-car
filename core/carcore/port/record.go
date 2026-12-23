// Package port is Nina's port to the car's plugins (s-9421bfa0): a plugin is a process of its own with a Theia node,
// and she calls it with its own typed messages, made from the descriptors in its installed package. Nothing of any
// plugin is compiled into her.
//
//	record.go   what is installed: plugin.yaml of each, and its folder nina/
//	pack.go     nina/: messages, bounds, tools, readings; a tool's schema, a typed request, an answer as she reads it
//	agent.go    her node: a plugin attaches, changes, goes; its rules loaded and taken away
//	deed.go     a deed as a call, and what became of one that was only sent
package port

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"

	"gopkg.in/yaml.v3"
)

// Installed is a plugin the platform's record has: a folder with its plugin.yaml.
type Installed struct {
	ID            uint32 // `id` there: the ledger's number, and the instance of its node
	Name, Version string
	Title         string
	Dir           string
}

// Rules is the name of its Metis domain: its own name, as an identifier.
func (i Installed) Rules() string { return ident.ReplaceAllString(i.Name, "_") }

var ident = regexp.MustCompile(`[^A-Za-z0-9_]`)

// ReadRecord reads every plugin of the roots (each a folder of plugins) that brings something for her (nina/). A name
// or an id that is there twice: the earlier root's stays (the image's, before the installed one). What is left out is
// said in why.
func ReadRecord(roots []string) (found []Installed, why []string) {
	names, ids := map[string]bool{}, map[uint32]string{}
	for _, root := range roots {
		dirs, err := filepath.Glob(filepath.Join(root, "*", "plugin.yaml"))
		if err != nil {
			why = append(why, fmt.Sprintf("%s: %v", root, err))
		}
		sort.Strings(dirs)
		for _, f := range dirs {
			dir := filepath.Dir(f)
			if _, err := os.Stat(filepath.Join(dir, "nina", "tools.yaml")); err != nil {
				continue // nothing for her
			}
			i, err := readInstalled(f)
			switch {
			case err != nil:
			case names[i.Name]:
				err = fmt.Errorf("a plugin of the name %s is there already", i.Name)
			case ids[i.ID] != "":
				err = fmt.Errorf("its id %d is %s's", i.ID, ids[i.ID])
			}
			if err != nil {
				why = append(why, fmt.Sprintf("%s: %v", dir, err))
				continue
			}
			names[i.Name], ids[i.ID] = true, i.Name
			found = append(found, i)
		}
	}
	return found, why
}

// ReadPlugin is the plugin of one folder.
func ReadPlugin(dir string) (Installed, error) {
	return readInstalled(filepath.Join(dir, "plugin.yaml"))
}

func readInstalled(file string) (Installed, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return Installed{}, err
	}
	var y struct {
		ID      uint32 `yaml:"id"`
		Name    string `yaml:"name"`
		Version string `yaml:"version"`
		View    struct {
			Title string `yaml:"title"`
		} `yaml:"view"`
	}
	if err := yaml.Unmarshal(b, &y); err != nil {
		return Installed{}, err
	}
	if y.Name == "" || y.ID < 1 || y.ID > 65535 {
		return Installed{}, fmt.Errorf("its plugin.yaml needs a name and an id from 1 to 65535 (name %q, id %d)", y.Name, y.ID)
	}
	if y.View.Title == "" {
		y.View.Title = y.Name
	}
	return Installed{ID: y.ID, Name: y.Name, Version: y.Version, Title: y.View.Title, Dir: filepath.Dir(file)}, nil
}
