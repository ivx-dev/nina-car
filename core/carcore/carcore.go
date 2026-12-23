// Package carcore composes Nina's core for the car (nina-split step 5): fsttm-live's dialogue (her voice, or a text
// mind), her panel on gRPC alone (fsttm-live's web plugin with no HTTP listener: the car's one transport, the user:
// "nina live and car keep their own transport http and grpc . no need to keep both in each"), and nina-core's core.
//
// 5b: her voice and her tasks, no world yet (nina-core's NoHome). The cabin world (5c) and audio focus (5d) come next.
//
// Everything she keeps is under her home (Options.Home, her process's HOME): her dialogue's config
// (.config/nina-car/dialogue.yaml, written from car.yaml at the first start), her charter beside it, her log
// (.local/share/nina-car/log.db) and her events (.local/state/nina-car/events.jsonl). She opens no audio device and no
// TCP port of her own: her panel's socket is the only door (IVX: unix:/run/nina/core.sock).
package carcore

import (
	"context"
	_ "embed"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/nina-ai-dev/fsttm-live/pkg/dialogue"
	_ "github.com/nina-ai-dev/fsttm-live/pkg/plugins/web" // her panel (gRPC alone); no gpio in the car
	"google.golang.org/genai"
	"gopkg.in/yaml.v3"

	"github.com/nina-ai-dev/nina-core/core"
	nlog "github.com/nina-ai-dev/nina-core/log"

	"github.com/nina-ai-dev/nina-car/core/carcore/director"
)

//go:embed car.yaml
var defaultConfig []byte

//go:embed charter.md
var defaultCharter []byte

// Options: where she lives and where her panel is reached.
type Options struct {
	Home string // her home: everything she keeps is under it
	// Grpc: her panel's address, "unix:/run/nina/core.sock" (a socket; a host:port in a test)
	Grpc string
	// Events: her events also written here (JSONL; nil: only to her events file)
	Events io.Writer
	// Personas: the persona packages installed for the car (each a package's folder, or a folder of them): who may
	// stand in for her, the owner's choice (personas.go). None: Nina alone
	Personas []string
	// Rules: the plugins of her rules installed for the car (each a plugin's folder, or a folder of them; the image's
	// read-only plugin directory; a root in the installed plugins' directory is refused whole, rules.go). Given, she
	// starts only on the one whose image is built on the car's director
	// (carcore/director, s-3e1e6e3d); every other is refused by name, and with none accepted she does not start. None
	// given: no rules at all, as in 5b.
	Rules []string
}

// Car is her composed core.
type Car struct {
	D    *dialogue.Dialogue
	K    *core.Core
	Log  *nlog.Log
	opts Options
	who  *personaHost
	out  *os.File
}

// Paths of what she keeps, under her home.
func ConfigPath(home string) string {
	return filepath.Join(home, ".config", "nina-car", "dialogue.yaml")
}
func LogPath(home string) string { return filepath.Join(home, ".local", "share", "nina-car", "log.db") }
func EventsPath(home string) string {
	return filepath.Join(home, ".local", "state", "nina-car", "events.jsonl")
}
func CatalogPath(home string) string {
	return filepath.Join(home, ".local", "share", "nina-car", "catalog")
}

// Open composes her core under o.Home. Nothing runs before Run.
func Open(ctx context.Context, o Options) (*Car, error) {
	if o.Home == "" || o.Grpc == "" {
		return nil, fmt.Errorf("carcore: her home and her panel's address are needed (-home, -grpc)")
	}
	cfgPath := ConfigPath(o.Home)
	if err := writeMissing(cfgPath, defaultConfig, 0o644); err != nil {
		return nil, err
	}
	if err := writeMissing(filepath.Join(filepath.Dir(cfgPath), "charter.md"), defaultCharter, 0o644); err != nil {
		return nil, err
	}
	cfg, err := dialogue.LoadConfig(cfgPath)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(cfg.Expand(cfg.Charter)); err != nil { // not there (fsttm-live's own default): the car's
		cfg.Charter = filepath.Join(filepath.Dir(cfgPath), "charter.md")
	}
	if err := panelOnGRPC(cfg, o.Grpc); err != nil {
		return nil, err
	}
	for _, p := range []string{LogPath(o.Home), EventsPath(o.Home)} {
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			return nil, err
		}
	}
	out, err := os.OpenFile(EventsPath(o.Home), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, err
	}
	writers := []io.Writer{out}
	if o.Events != nil {
		writers = append(writers, o.Events)
	}
	L, err := nlog.Open(LogPath(o.Home))
	if err != nil {
		out.Close()
		return nil, err
	}
	var rules director.Found
	if len(o.Rules) > 0 {
		if rules, err = selectRules(L, o.Rules); err != nil {
			L.Close()
			out.Close()
			return nil, err
		}
	}
	// 5b: no world and no catalog yet (NoHome; her temperament comes with the car's catalog, 5c)
	k, err := core.Open(ctx, core.Config{Log: L, NoHome: true, Root: CatalogPath(o.Home), Temperament: "-",
		Car: carState, CarSource: carSource})
	if err != nil {
		out.Close()
		return nil, fmt.Errorf("her core: %w", err)
	}
	if rules.Image != "" { // none given: no director, and her core does no deed
		if err := openDirector(L, k, rules); err != nil {
			L.Close()
			out.Close()
			return nil, err
		}
	}
	d, err := dialogue.New(ctx, cfg, dialogue.NewEvents(writers...), voiceTools(k))
	if err != nil {
		out.Close()
		return nil, fmt.Errorf("her dialogue: %w", err)
	}
	charter, err := os.ReadFile(cfg.Expand(cfg.Charter))
	if err != nil {
		out.Close()
		return nil, fmt.Errorf("her charter: %w", err)
	}
	who := newPersonaHost(d, k.AsksAs, string(charter), PersonaPath(o.Home), o.Personas, d.Prefs().VoiceName)
	d.OnAction = who.Action // her panel's actions her dialogue does not know: who is here (the owner's)
	who.start()
	return &Car{D: d, K: k, Log: L, opts: o, out: out, who: who}, nil
}

// carState: the car's state as her rules read it. Nothing tells it yet (the Vehicle Observer will, s-e069938d), so it
// is unknown, which her rules take as driving: a question is said, and no card is put on her screens.
func carState() string { return core.CarUnknown }

const carSource = "not connected"

// Run starts her panel and her core's beat and runs her dialogue until ctx ends. Her panel is her only door: if it ends
// while she runs (its socket cannot be listened on, its server stops), she ends too, with its error, rather than run on
// unreachable (the platform's unit then restarts her, or fails visibly).
func (c *Car) Run(ctx context.Context) error {
	defer c.out.Close()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	ended, err := c.D.StartPluginsWatched(ctx) // a plugin the car does not carry, named in her config: refused here
	if err != nil {
		return err
	}
	go c.K.Run(ctx, time.Second)
	done := make(chan error, 1)
	go func() { done <- c.D.Run(ctx) }()
	select {
	case err := <-done:
		return err
	case e := <-ended:
		cancel()
		<-done
		if e.Err == nil {
			return fmt.Errorf("her panel (%s) ended: her only door", e.Name)
		}
		return fmt.Errorf("her panel (%s): %w", e.Name, e.Err)
	}
}

// panelOnGRPC: her config's web plugin set to gRPC alone at addr (its other settings kept: her panel's title, token).
func panelOnGRPC(cfg *dialogue.Config, addr string) error {
	web := map[string]any{}
	if n, ok := cfg.Plugins["web"]; ok {
		if err := n.Decode(&web); err != nil {
			return fmt.Errorf("plugins.web: %w", err)
		}
	}
	web["enabled"], web["addr"], web["grpc"] = true, "", addr
	var n yaml.Node
	if err := n.Encode(web); err != nil {
		return err
	}
	if cfg.Plugins == nil {
		cfg.Plugins = map[string]yaml.Node{}
	}
	cfg.Plugins["web"] = n
	return nil
}

// voiceTools: her core's tools, declared to her voice (none yet without a world: 5b).
func voiceTools(k *core.Core) dialogue.Tools {
	var decls []*genai.FunctionDeclaration
	funcs := map[string]dialogue.ToolFunc{}
	for _, t := range k.HomeTools() {
		t := t
		decls = append(decls, &genai.FunctionDeclaration{Name: t.Name, Description: t.Description, ParametersJsonSchema: t.Parameters})
		funcs[t.Name] = func(ctx context.Context, args map[string]any) map[string]any {
			status, text := t.Call(ctx, args)
			return map[string]any{"status": status, "text": text}
		}
	}
	if len(decls) == 0 {
		return dialogue.Tools{Funcs: funcs}
	}
	return dialogue.Tools{Decls: []*genai.Tool{{FunctionDeclarations: decls}}, Funcs: funcs}
}

// writeMissing writes b to path when nothing is there (her own edits are never overwritten).
func writeMissing(path string, b []byte, mode os.FileMode) error {
	if _, err := os.Stat(path); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, b, mode)
}
