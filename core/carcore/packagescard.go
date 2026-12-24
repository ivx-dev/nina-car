package carcore

import (
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"

	"github.com/nina-ai-dev/nina-car/core/carcore/director"
)

// Her own packages as the car has them, for Nina Live's Plugins card on the car's settings page (the owner, 24
// December 2026: "Nina's own packages in the car, with install and uninstall off. But her default plugin like
// personality is updatable."). Live's card reads her settings' market part (nina-live app/market.go: view), so the
// car gives her core a market view of its own, in that form: no marketplace, nothing installed from one, and of
// what is available the package her rules run on: one she ships (the image carries it: on with her, never
// uninstalled), at the version the image has.
//
// What is not here: install, uninstall, on and off, a marketplace added, and the update the owner names. Live's road
// for an update is her registry and the marketplace a package came from (nina-live app/market.go, app/plugins.go),
// which are not in the common part yet; the page shows no row for an action she does not name in "does".

// carPackage: what the card shows of a package's plugin.yaml.
type carPackage struct {
	Kind        string `yaml:"kind"`
	Category    string `yaml:"category"`
	Line        string `yaml:"line"`
	Description string `yaml:"description"`
}

// packagesOfACar: her settings' market part in a car: the package her rules run on, as one she ships.
func packagesOfACar(f director.Found) map[string]any {
	var m carPackage
	if b, err := os.ReadFile(filepath.Join(f.Root, "plugin.yaml")); err == nil {
		_ = yaml.Unmarshal(b, &m) // judged already when it was accepted (director.Select); what cannot be read is left out
	}
	said := m.Description
	if said == "" {
		said = m.Line
	}
	one := map[string]any{"id": f.Name, "name": f.Name, "kind": m.Kind, "category": m.Category, "description": said,
		"builtin": true, "installed": false, "shipped": true, "shipped_version": f.Version}
	return map[string]any{"marketplaces": []any{}, "installed": []any{}, "available": []any{one}}
}
