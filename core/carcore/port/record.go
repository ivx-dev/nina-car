// Package port is Nina's port to the car's plugins (s-9421bfa0): a plugin is a process of its own with a Theia node,
// and she calls it with its own typed messages, made from the descriptors in its installed package. Nothing of any
// plugin is compiled into her.
//
//	record.go   what is installed: plugin.yaml of each, and its folder nina/
//	platform.go where that is, by the platform's own rule
//	pack.go     nina/: messages, bounds, tools, readings; a tool's schema, a typed request, an answer as she reads it
//	agent.go    her node: a plugin attaches, changes, goes; its rules loaded and taken away
//	deed.go     a deed as a call, and what became of one that was only sent
//	attention.go what the screen shows after a deed
//	served.go   her own cards: plugins to IVI Core whose nodes are in her process
package port

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"

	"gopkg.in/yaml.v3"
)

// Installed is a plugin the platform's record has: a folder with its plugin.yaml.
type Installed struct {
	ID            uint32 // `id` there: the ledger's number, and the instance of its node
	Name, Version string
	Title         string
	Dir           string
	Attention     Attention // what the screen shows of it after a deed of hers
	Intents       *Intents  // what a person can ask of what it shows (intents.go); nil: nothing, or not as it should be
	IntentsFault  string    // then why: a fault of these leaves the plugin hers all the same
}

// Rules is the name of its Metis domain: its own name, as an identifier.
func (i Installed) Rules() string { return ident.ReplaceAllString(i.Name, "_") }

var ident = regexp.MustCompile(`[^A-Za-z0-9_]`)

// ReadRecord reads every plugin of the roots (each a folder of plugins) that brings something for her (nina/). A name
// of an earlier root is that root's, whatever is in it (IVI Core's rule): an installed plugin never stands in for the
// image's, not even for one that is refused or has nothing for her. What is left out is said in why.
func ReadRecord(roots []string) (found []Installed, why []string) {
	taken, ids := map[string]bool{}, map[uint32]string{}
	for _, root := range roots {
		dirs, err := os.ReadDir(root) // sorted by name
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			why = append(why, err.Error())
		}
		var here []string
		for _, e := range dirs {
			name, dir := e.Name(), filepath.Join(root, e.Name())
			if st, err := os.Stat(dir); err != nil || !st.IsDir() || name[0] == '.' { // hidden: the installer's
				continue
			}
			here = append(here, name)
			if _, err := os.Stat(filepath.Join(dir, "nina")); err != nil {
				continue // nothing for her
			}
			i, err := ReadPlugin(dir)
			switch {
			case taken[name]:
				err = fmt.Errorf("a plugin of the name %s is there already", name)
			case err != nil:
			case i.Name != name:
				err = fmt.Errorf("its name is %s, and its folder's is not", i.Name)
			case ids[i.ID] != "":
				err = fmt.Errorf("its id %d is %s's", i.ID, ids[i.ID])
			}
			if err != nil {
				why = append(why, fmt.Sprintf("%s: %v", dir, err))
				continue
			}
			ids[i.ID] = i.Name
			found = append(found, i)
		}
		for _, n := range here {
			taken[n] = true
		}
	}
	return found, why
}

// NothingForHer: the name of the installed plugin of this id that brings nothing for her (no nina/), "" when the
// record has none such: no plugin of the id, or one with a part for her. A name of an earlier root is that root's, as
// in ReadRecord.
func NothingForHer(roots []string, id uint32) string {
	taken := map[string]bool{}
	for _, root := range roots {
		dirs, _ := os.ReadDir(root)
		var here []string
		for _, e := range dirs {
			name, dir := e.Name(), filepath.Join(root, e.Name())
			if st, err := os.Stat(dir); err != nil || !st.IsDir() || name[0] == '.' {
				continue
			}
			here = append(here, name)
			if taken[name] {
				continue
			}
			i, err := ReadPlugin(dir)
			if err != nil || i.ID != id || i.Name != name {
				continue
			}
			if _, err := os.Stat(filepath.Join(dir, "nina")); err == nil {
				return ""
			}
			return name
		}
		for _, n := range here {
			taken[n] = true
		}
	}
	return ""
}

// Serves: one of the roots has a plugin of this name and id that says its node is hers (`served_by: nina` in its
// plugin.yaml: a card of her own, installed as a plugin of IVI Core with no process and nothing for her port). A name
// of an earlier root is that root's, as in ReadRecord. Without it she does not serve the card: nobody would show it.
func Serves(roots []string, name string, id uint32) bool {
	for _, root := range roots {
		dir := filepath.Join(root, name)
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, "plugin.yaml"))
		var y struct {
			ID       uint32 `yaml:"id"`
			Name     string `yaml:"name"`
			ServedBy string `yaml:"served_by"`
		}
		return err == nil && yaml.Unmarshal(b, &y) == nil && y.Name == name && y.ID == id && y.ServedBy == "nina"
	}
	return false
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
		Attention Attention `yaml:"attention"`
		Intents   yaml.Node `yaml:"intents"`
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
	i := Installed{ID: y.ID, Name: y.Name, Version: y.Version, Title: y.View.Title, Dir: filepath.Dir(file), Attention: y.Attention}
	if !y.Intents.IsZero() {
		n := &Intents{}
		if raw, err := yaml.Marshal(&y.Intents); err != nil {
			i.IntentsFault = err.Error()
		} else {
			d := yaml.NewDecoder(bytes.NewReader(raw))
			d.KnownFields(true)
			if err := d.Decode(n); err != nil {
				i.IntentsFault = err.Error()
			} else if i.IntentsFault = n.fault(); i.IntentsFault == "" {
				i.Intents = n
			}
		}
	}
	return i, nil
}
