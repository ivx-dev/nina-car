// Package carcore composes Nina's core for the car (nina-split step 5): fsttm-live's dialogue (her voice, or a text
// mind), her panel on gRPC alone (fsttm-live's web plugin with no HTTP listener: the car's one transport, the user:
// "nina live and car keep their own transport http and grpc . no need to keep both in each"), and nina-core's core.
//
// 5b: her voice and her tasks, no world yet (nina-core's NoHome). The cabin world (5c) and audio focus (5d) come next.
//
// Everything she keeps is under her home (Options.Home, her process's HOME): her dialogue's config
// (.config/nina-car/dialogue.yaml, written from car.yaml at the first start), her charter beside it, her log
// (.local/share/nina-car/log.db) and her events (.local/state/nina-car/events.jsonl). She opens an audio device only
// with Options.Sound, and no TCP port of her own: her panel's socket is the only door (IVX: unix:/run/nina/core.sock).
package carcore

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	sw "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/semworld"
	"github.com/nina-ai-dev/fsttm-live/pkg/dialogue"
	_ "github.com/nina-ai-dev/fsttm-live/pkg/plugins/web" // her panel (gRPC alone); no gpio in the car
	"google.golang.org/genai"
	"gopkg.in/yaml.v3"

	"github.com/nina-ai-dev/nina-core/core"
	"github.com/nina-ai-dev/nina-core/dialoguegate"
	nlog "github.com/nina-ai-dev/nina-core/log"
	"github.com/nina-ai-dev/nina-core/routines"
	"github.com/nina-ai-dev/nina-core/tasks"
	"github.com/nina-ai-dev/nina-core/timers"
	nworld "github.com/nina-ai-dev/nina-core/world"

	"github.com/nina-ai-dev/nina-car/core/carcore/cabin"
	"github.com/nina-ai-dev/nina-car/core/carcore/cabinworld"
	"github.com/nina-ai-dev/nina-car/core/carcore/carstate"
	"github.com/nina-ai-dev/nina-car/core/carcore/carworld"
	"github.com/nina-ai-dev/nina-car/core/carcore/contracts"
	"github.com/nina-ai-dev/nina-car/core/carcore/director"
	"github.com/nina-ai-dev/nina-car/core/carcore/discreet"
	"github.com/nina-ai-dev/nina-car/core/carcore/faults"
	"github.com/nina-ai-dev/nina-car/core/carcore/notices"
	"github.com/nina-ai-dev/nina-car/core/carcore/port"
	"github.com/nina-ai-dev/nina-car/core/carcore/readings"
	"github.com/nina-ai-dev/nina-car/core/carcore/sound"
	"github.com/nina-ai-dev/nina-car/core/carcore/voicefrom"
	"github.com/nina-ai-dev/nina-car/core/carcore/vss"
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
	// Pages: her pages' own door (pagedoor.go), where no IVI Core asks for them: a desktop's Nina Qt. "" none.
	Pages string
	// PagesGroup: the door is a car's (ivx-docs IVX-HMI-DAY §4, revisor's ruling (c'), 27 December 2026): her settings
	// page alone is on it, for Nina Qt's day and night (/api/appearance and its event), since her typed panel is
	// fsttm-live's and carries no appearance; every other page is IVI Core's, over Theia. Its socket is 0660 in this
	// group, which Nina Qt's user alone is in beside hers. "": a desktop's door, its owner's alone (0600), every page.
	PagesGroup string
	// Events: her events also written here (JSONL; nil: only to her events file)
	Events io.Writer
	// SentWait: how long she waits for what became of a deed that its plugin only took before she answers (nina-core
	// Config.SentWait): the car confirms a zone's temperature in about 0.2 s (claudia's ten, 25 December 2026: 10 to
	// 218 ms), and without a wait she was always answered "asked for" and said it as done all the same. 0: the
	// car's, SentWait (600 ms); negative: no wait, the answer is "asked for" and the end is told later.
	SentWait time.Duration
	// LogAge, LogRows: her log's history is bounded at her start and once a day (logbound.go): the rows older than
	// LogAge or beyond the newest LogRows go. 0: the car's (LogAge: 30 days, LogRows: 200,000); negative: that
	// bound is off. LogBoundEvery: how often after her start; 0: once a day. A test's is short.
	LogAge        time.Duration
	LogRows       int64
	LogBoundEvery time.Duration
	// Notices: what she had to tell and her voice did not say (no key, no network, no voice) goes to the car's notices
	// (carcore/notices: the node of ivx-hmi's notices plugin), which present it when the car's presenter asks. False
	// (a car as it ships): to nobody, as before: her log and her panel's event "unsaid" have it.
	Notices bool
	// RulesKeep: what her rules keep between two questions (her director's keeps.yaml) is kept, and rebuilt from her
	// event log at a start (nina-core Config.RulesKeep, rules.keep). The owner, 2 January 2027: on in the car, by its
	// configuration (-rules-keep). False: each question to her rules starts from nothing, as before,
	// and of the car's faults (carfaults.go) only what can be said at once is ever said.
	RulesKeep bool
	// EventsBound: her events' file is set aside when a line would take it past this many bytes (bounded.go);
	// 0: EventsBound, the car's. A test's is small.
	EventsBound int64
	// Personas: persons' folders beside those among the car's plugins (each one's, or a folder of them): who may stand in
	// for her, the owner's choice (personas.go). A desktop's or a test's; a car has them as plugins
	Personas []string
	// Rules: the plugins of her rules installed for the car (each a plugin's folder, or a folder of them; the image's
	// read-only plugin directory; a root in the installed plugins' directory is refused whole, rules.go). Given, she
	// starts only on the one whose image is built on the car's director
	// (carcore/director, s-3e1e6e3d); every other is refused by name, and with none accepted she does not start. None
	// given: no rules at all, as in 5b.
	Rules []string
	// Plugins: the folders of the car's installed plugins (the image's first): each is a process of its own, which
	// attaches to her port and which she calls with its own typed messages (port), or a person who can stand in for her,
	// files alone (personas.go). None: no port at all
	Plugins []string
	// BenchJudges: built folders of judging packages (host.yaml with judges:, image/), each loaded before any plugin
	// attaches and taken at its own checksum, which only a test build does: the program's flag for it exists only
	// with the build tag bench. A product's judge is the image's, at the checksum its listing pins (with the cabin's
	// package).
	BenchJudges []string
	// BenchHold: a test build's too (-hold): her classes a plugin's deed of which is asked first (nina-core
	// Config.HoldClasses). A product names none.
	BenchHold []string
	// Sound: she has a microphone and a voice on this device, through PipeWire (sound). Without it she is typed to.
	Sound bool
	// AudioPort: ivx-audiod's socket, where she asks for her turn to be heard; "": she asks nobody
	AudioPort string
	// AudioCapture: with Sound: her microphone reaches her only while the audio service has granted her a route
	// (sound/capture.go; IVX-AUD 9). Off: her microphone is PipeWire's recorder, and nobody is asked. Off in every
	// image: no audio service has the capture's operations yet, and with it on she would be deaf and saying so.
	AudioCapture bool
	// Duplex: she hears while she speaks (headphones, or an echo canceller before her microphone)
	Duplex bool
	// MicSource: her microphone from this PipeWire source of MicChannels channels, MicSpeech the one she hears and
	// MicRef the echo reference (sound/reference.go): the ReSpeaker array's [processed speech, what it plays]. "": the
	// default source, mono, shut by times after her voice
	MicSource                      string
	MicChannels, MicSpeech, MicRef int
	// MicFloor: voiced frames quieter than this (dBFS) are not a voice; 0: the car's -38, as the ReSpeaker array. A
	// laptop's own microphone gives a softly said word far lower: Nina Live there hears from -60, and at -38 Nina Qt
	// on a PC lost the "Hey" of "Hey Nina" (the user, 27 December 2026)
	MicFloor float64
	// BargeMargin: the board's own barge-in margin (dB of the echo reference, fsttm-live audio.barge), over its audio
	// part's (-audio): a board whose array is set to another gain than its part assumes (its configuration package,
	// with the array's values: pi4-nuc-5, 30 December 2026, the array at gain 4 and 0.5 dB). 0: the part's.
	BargeMargin float64
	// ArrayState: ivx-audiod's state of the board's microphone array (/run/ivx/respeaker.json): MicFloor and
	// BargeMargin are hers only while it says held, else the shipped ones (arraystate.go). "": always hers, as given.
	ArrayState string
	// Audio: a file with an "audio:" part in Nina Live's own keys (device, out, channels, speech, ref, echo_cancel,
	// barge_level, ...): given, her dialogue opens her microphone and her speaker itself, as Nina Live does (fsttm-live's
	// capture and speaker), and the car's own sound (Sound, package sound) is not started. Its microphone is never
	// shut while she speaks, so a voice over hers is a barge-in (N09-1071: SYSTEM →(K,G) BOTHs); her echo is the
	// canceller's to take away, before her endpointer (the user, 27 December 2026: Nina Qt as Nina Live on the PC)
	Audio string
	// QuestionPage: her open questions are given to a page of the car's shell, and a press on it comes back
	// (questionpage.go); off: the node is not there.
	QuestionPage bool
	// MicTail: her microphone stays silent this long after the last sound of her voice has played (sound.Config.Tail);
	// 0: 400 ms. Not measured with a real speaker in a cabin yet.
	MicTail time.Duration
	// PanelGroup: her group may reach her panel too (its socket 0660): her view runs as another user than she
	PanelGroup bool
	// Temperament: her temperament's file (nina-core persona, the form of Nina Live's catalog/persona.yaml). Given,
	// her moods run in the car as in Nina Live (moods.go). "" (a car as it ships today): they do not.
	Temperament string
	// WakeModels: the folder of her wake word's models; "" WakeModels (wake.go). Without them she has no microphone.
	WakeModels string
	// AgendaByVoice: her model is given her tool for what is coming (agendacard.go: agenda_coming), so that she
	// says what the Agenda card shows. It sends the titles of the account's events to her model in the cloud when
	// she is asked: the owner's to switch on (ivx-controller, 25 December 2026). False (a car as it ships): she
	// has no such tool, shows the Agenda when asked and says that she cannot read it out yet.
	AgendaByVoice bool
	// LoneSeat: when exactly one seat is taken, a turn is heard from that seat and has its role, by the owner's roles
	// by seat (loneseat.go). Not given (a car as it ships): every spoken word is the owner's.
	LoneSeat bool
	// LogValues: her logs have a plugin's values, but for places and secrets: a test unit's alone
	// (port.Config.LogValues), and her events' file what was said. Not given (the Pi, any car): every value held that is
	// not harmless by its type, and of the conversation the lengths alone.
	LogValues bool
}

// Car is her composed core.
type Car struct {
	quiet *peace  // nil: no rules
	later *laters // nil: no rules, or no plugins
	// faults: what the car reports as wrong with itself, told to her rules; nil: no rules, no plugins, or no contract for it
	faults *carFaults
	talk   *herTalk
	turn   *turnTold // what a person's words tell her rules; nil: no contract of it
	says   *carSays  // nil: her world reads nothing of the car
	// what is heard of the car in this run, and what an event of it goes through (carreadings.go); nil: nothing is read
	heardOf *readings.Fold
	reads   func(sw.Event)
	dom     *cabinworld.Domain // her world's domain; nil: no world
	D       *dialogue.Dialogue
	K       *core.Core
	Log     *nlog.Log
	opts    Options
	who     *personaHost
	port    *port.Agent // nil: no plugins given
	// switched: a plugin was switched off or on, and her prompt is to be given anew
	switched chan struct{}
	own      []port.VoiceTool // her voice's tools that are this process's own (what is coming)
	steps    *routineSteps    // what a step of her routines is in this car; nil: she keeps no routines
	gate     *port.Gate       // her dialogue gate around every tool
	wheel    wheelSector      // which directions of a voice are the wheel's place (wheelplace.go)
	ears     *sound.Sound
	// board, shipped: her levels while the board's array holds its values and while it does not (Options.ArrayState)
	board, shipped levels
	// setLevels, runDialogue: her dialogue's, between Run and it (a test sees their order)
	setLevels   func(floor, margin float64)
	runDialogue func(context.Context) error
	voice       *sound.VoiceTurn // her voice's turn while her own dialogue plays it (-audio with -audio-port); nil: none asked
	// deafFor: why her microphone is closed for as long as she runs (noWakeWord; "": it is not)
	deafFor string
	out     io.Closer // her events' file (bounded.go)
	// waited: what Run started and waited for at its end, by name (a test reads it after Run)
	waited []string
	told   *notices.Publisher // nil: her unsaid notes go to no notices (Options.Notices)
	car    *carstate.Watch    // the car's state, from the platform's State Management
	seats  *cabin.Watch       // who sits where, from the Vehicle Observer
	world  *carworld.World    // the car's world as a judging package's readings are answered from it
	pages  *pageDoor          // her pages' own door (Options.Pages); nil in a car: her pages over Theia alone
	net    *netWatch          // her network's changes (netwatch.go)
}

// Paths of what she keeps, under her home.
func ConfigPath(home string) string {
	return filepath.Join(home, ".config", "nina-car", "dialogue.yaml")
}
func LogPath(home string) string { return filepath.Join(home, ".local", "share", "nina-car", "log.db") }
func EventsPath(home string) string {
	return filepath.Join(home, ".local", "state", "nina-car", "events.jsonl")
}

// SystemPath: her system prompt as she started with it, written anew at each start: her charter and the installed
// plugins' parts.
func SystemPath(home string) string {
	return filepath.Join(home, ".local", "state", "nina-car", "system.md")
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
	if err := untilHerName(cfgPath); err != nil {
		return nil, err
	}
	cfg, err := dialogue.LoadConfig(cfgPath)
	if err != nil {
		return nil, err
	}
	byHerName(cfg, o.WakeModels)
	floor := o.MicFloor
	if o.ArrayState != "" {
		floor = 0 // the shipped floor in her config; the board's only while the array holds (followArray)
	}
	carLevels(cfg, o.MicSource != "" && o.MicChannels > 1, floor)
	if o.Audio != "" {
		if err := byDialogue(cfg, o.Audio); err != nil {
			return nil, err
		}
	}
	if o.ArrayState == "" {
		boardLevels(cfg, o.BargeMargin)
	}
	board, shipped := arrayLevels(cfg, o.MicFloor, o.BargeMargin) // used with ArrayState alone
	if _, err := os.Stat(cfg.Expand(cfg.Charter)); err != nil {   // not there (fsttm-live's own default): the car's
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
	bound := o.EventsBound
	if bound <= 0 {
		bound = EventsBound
	}
	out, err := openBounded(EventsPath(o.Home), bound)
	if err != nil {
		return nil, err
	}
	spotter := &spotterSeen{}
	keeper := &discreet.Keeper{Talk: o.LogValues} // what of a plugin's values, and of what is said, the disk may have
	// her dialogue in her process's log too (Theia's: nina-core.log), held as her events' file holds it: the words of
	// the conversation on a test unit alone (#37); its logger is her node's, given once her node is made
	talk := keeper.TalkLog()
	writers := []io.Writer{keeper.Events(out), spotter, talk}
	if o.Events != nil {
		writers = append(writers, o.Events)
	}
	for i, w := range writers { // where a voice came from is in no log (wheelplace.go)
		writers[i] = noAngles(w)
	}
	L, err := discreet.Open(LogPath(o.Home), keeper)
	if err != nil {
		out.Close()
		return nil, err
	}
	alive := lastAlive(ctx, L) // her last life before this start, read before she writes a row (arrival.go)
	// her network watched for her services that are tried again (netwatch.go): a change tries them at once
	net := watchNet(ctx, func(kind string, data map[string]any) { L.Append(now(), "sys", kind, "", "", data, 1) })
	var rules director.Found
	if len(o.Rules) > 0 {
		if rules, err = selectRules(L, o.Rules); err != nil {
			L.Close()
			out.Close()
			return nil, err
		}
	}
	// The car's state as her rules read it: the platform's State Management, asked by a watch of hers (carstate). Until
	// it answers, and whenever its word is too old or says nothing of the car, the state is unknown, which her rules
	// take as driving: a question is said, and no card is put on her screens.
	watch := &carstate.Watch{Ask: askCar()}
	// Who sits where, as the cabin's fold keeps it (cabin): her world's place is read from it, and a judging
	// package's readings are answered from it.
	fold := &cabin.Fold{}
	// Her cards that ask (a question before a deed) go to every screen of her panel as its event "card", at each
	// change of one (cards.go). Her dialogue, which has her panel, is opened after her core: told from then on.
	var cards atomic.Pointer[func(core.CardView)]
	// Her moods (moods.go): off, unless her temperament's file is given and holds.
	moods, temperament := moodsOf(o.Temperament, func(data map[string]any) { L.Append(now(), "sys", "moods", "", "", data, 1) })
	var told *notices.Publisher
	if o.Notices {
		told = &notices.Publisher{Wire: askNotices(), Now: now,
			Log: func(kind string, d map[string]any) { L.Append(now(), "sys", kind, fmt.Sprint(d["id"]), "", d, 1) }}
	}
	conf := core.Config{Log: L, NoHome: true, Root: CatalogPath(o.Home), Temperament: temperament, SentWait: o.sentWait(),
		Car: watch.State, CarSeen: watch.Seen, CarSource: carstate.SourceSM, Seats: seatsOf(o.LoneSeat),
		// A question is answered yes or no in the car, for this deed and this moment: no standing yes, tapped or
		// said, until the owner rules whose role a touch and a turn carry (today every one is the owner's).
		NoStandingYes: true,
		HoldClasses:   o.BenchHold,
		RulesKeep:     o.RulesKeep,
		OnCard: func(v core.CardView) {
			if tell := cards.Load(); tell != nil {
				(*tell)(v)
			}
		}}
	// With her rules she has her world (the host plan's step 3): her personality's whole composition, the one image
	// selectRules judged, runs on the cabin's semantic world (cabinworld), under its own director: her timers are
	// set, ring and outlive a restart. Without rules: no world, no director, and her core does no deed, as before.
	// A plugin installed with its image alone (no unit's manifest: an image from before this step) cannot be opened
	// whole: she starts on its director alone, as she did, and her log says so (openDirector). TO GO when every
	// image installs the plugin's domains whole.
	composed := rules.Image != "" && shipsUnits(rules.Root)
	var table *readings.Table                      // what her world reads of the car (nil: nothing)
	var cabinDom atomic.Pointer[cabinworld.Domain] // her world's domain, once made
	herself := &herTalk{}                          // whether she is heard saying what may wait (hertalk.go)
	var turn *turnTold                             // what a person's words tell her rules (turntold.go; nil: no contract of it)
	if composed {
		mapPath, err := cabinCatalog(conf.Root, rules.Root)
		if err != nil {
			L.Append(now(), "sys", "rules_none", "", "", map[string]any{"name": rules.Name, "err": err.Error()}, 1)
			L.Close()
			out.Close()
			return nil, fmt.Errorf("she does not start on %s v-%s: %w", rules.Name, rules.Hash, err)
		}
		cabinworld.Register()
		conf.NoHome, conf.Composed, conf.Map, conf.WorldBeat = false, true, mapPath, worldBeat
		// of her ontology the plugin ships the one file her director's host reads (port/her.rows): named, not looked for
		conf.Ontology = filepath.Join(rules.Root, "domains", "ontology")
		// what her rules may be told, and in which atoms: her world's contracts, installed with them (package contracts)
		set, contractsErr := contracts.Read(filepath.Join(rules.Root, "domains", contracts.Dir))
		if contractsErr == nil {
			conf.TurnReadings = whoIsThere(set, fold.Look, o.LoneSeat)
			herself.port, _ = set.Port(talkPort)
			turn = newTurnTold(set) // what a person's words tell (turntold.go)
		}
		if turn != nil {
			conf.Concluded = turn.concluded
		} else {
			why := "no contract of a turn"
			if contractsErr != nil {
				why = contractsErr.Error()
			}
			L.Append(now(), "sys", "turn_told_none", "", "", map[string]any{"name": rules.Name, "err": why}, 1)
		}
		// what her world reads of the car: the table her rules' package installs beside port/her.rows (carreadings.go)
		if t, err := readings.Read(filepath.Join(conf.Ontology, readings.File)); err != nil {
			L.Append(now(), "sys", "readings_none", "", "", map[string]any{"name": rules.Name, "err": err.Error()}, 1)
		} else {
			table = t
			// the states' words, which is told for several things, and the road's edge are the contracts'
			if contractsErr == nil || len(t.States) > 0 {
				err := contractsErr
				if err == nil {
					err = t.Bind(set)
				}
				if err != nil {
					t.States = nil
					L.Append(now(), "sys", "readings_none", "", "", map[string]any{"name": rules.Name, "of": "states", "err": err.Error()}, 1)
				}
			}
			conf.Carriers = t.Carriers() // a car has no provides.yaml: these are her only levels
			// An idea nobody asked for is her own talk. Ask moment before
			// making a note, even when no plugin can carry the proposal.
			conf.MayOffer = func(k *core.Core) bool {
				for _, reading := range k.Cfg.HostReadings() {
					if strings.HasPrefix(reading, "road(") {
						out, err := k.Tell(reading, "word_due(talk)")
						return err == nil && slices.Contains(out, "word_goes(talk)")
					}
				}
				return true // no reading yet
			}
			conf.HostReadings = func() []string {
				if d := cabinDom.Load(); d != nil {
					return append(d.Readings(), herself.reading()...)
				}
				return nil
			}
		}
		conf.Domain = func(string) (nworld.Domain, error) {
			d := cabinworld.NewWith(fold.Look, table)
			cabinDom.Store(d)
			return d, nil
		}
	}
	// What is before the person and her (intents.go): a thing a plugin shows, read again from the plugin by its id.
	// Its readers are made with her port, below; asked before that, it cannot tell.
	var intents atomic.Pointer[intentDoor]
	conf.ReadItem = func(ctx context.Context, it core.Item) (core.Entry, error) {
		if d := intents.Load(); d != nil {
			return d.readItem(ctx, it)
		}
		return core.Entry{}, errors.New("nothing here reads what was touched")
	}
	// what they wished for later on this trip (later.go), made with her port below
	var later atomic.Pointer[laters]
	var wrong atomic.Pointer[carFaults] // the car's faults (carfaults.go), made there too
	conf.Late = func(atom string) {
		if l := later.Load(); l != nil {
			l.concluded(atom)
		}
		if f := wrong.Load(); f != nil {
			f.concluded(atom)
		}
	}
	if told != nil {
		conf.Unsaid, conf.UnsaidGone = told.Told, told.Gone
	}
	// her dialogue gate: what a turn was, to whom, and in which words, with every call of a tool (port/gate.go); her
	// tasks' calls too, so it is there before her core
	var k *core.Core
	gate := port.NewGate(func(kind, key string, data any) { L.Append(now(), "gate", kind, key, "", data, 1) },
		func(tool string, args map[string]any) bool { return k != nil && k.NoDeed(tool, args) })
	// her tasks (agentloop.go): the tasks: block of her config; only with her rules, whose escalate package starts them
	ts, err := carTasks(cfgPath)
	if err != nil {
		L.Close()
		out.Close()
		return nil, fmt.Errorf("her tasks: %w", err)
	}
	// which directions of a voice are the wheel's place (wheelplace.go). One that is not read keeps her from nothing:
	// every voice's place is then unknown, and her log says why, with no angle in it
	wheel, err := carWheel(cfgPath)
	if err != nil {
		L.Append(now(), "sys", "wheel_sector", "", "", map[string]any{"set": false, "why": err.Error()}, 1)
	}
	if ts.Enabled && !composed {
		L.Append(now(), "sys", "tasks_none", "", "", map[string]any{"why": "no rules: nothing starts a task"}, 1)
	}
	if ts.Enabled && composed {
		conf.Tasks = ts.Config(taskCharter, taskPlace, "", filepath.Join(filepath.Dir(LogPath(o.Home)), "task-models.json"), cfg.Expand)
		if conf.Tasks.KeyFile == "" { // her voice's own key file, read at run time (never in a config, a log or a package)
			conf.Tasks.KeyFile = cfg.Expand(cfg.Key)
		} else {
			conf.Tasks.KeyFile = cfg.Expand(conf.Tasks.KeyFile)
		}
		conf.Tasks.Gate, conf.TaskForce = gate.G.TaskCall, gate.G.TaskFrom
		conf.Escalate = tasks.On(ts.Escalate)
	}
	if herClock != nil {
		conf.Now = herClock
	}
	k, err = core.Open(ctx, conf)
	if err != nil {
		out.Close()
		if composed { // her composition was not taken: named, and no start without it
			L.Append(now(), "sys", "rules_none", "", "", map[string]any{"name": rules.Name, "err": err.Error()}, 1)
			return nil, fmt.Errorf("she does not start on %s v-%s: %w", rules.Name, rules.Hash, err)
		}
		return nil, fmt.Errorf("her core: %w", err)
	}
	if rules.Name != "" { // her own packages as the car has them: her settings' market part (packagescard.go)
		k.MarketView = func() map[string]any { return packagesOfACar(rules) }
	}
	// every state taken is in her log with its source and the source's own word; when the value her rules read moved,
	// they are asked again how an open question is put (a card comes back when the car stands, and leaves on the road)
	watch.Changed = func(state, word, why string, moved bool) {
		L.Append(now(), "sys", "car_state", "", "", map[string]any{"state": state, "source": carstate.SourceSM, "word": word, "why": why}, 1)
		if moved {
			k.CarChanged()
			if dom := cabinDom.Load(); dom != nil {
				if again := dom.LookAgain(carMode); len(again) > 0 { // what is well in a parked car may not be on the way
					if _, err := k.Tell(again...); err != nil {
						L.Append(now(), "sys", "reading_untold", "", "", map[string]any{"of": "car_state", "edges": len(again), "err": err.Error()}, 1)
					}
				}
			}
		}
	}
	switch {
	case composed: // her composition's own director is asked: a plugin's deed, and her own
		L.Append(now(), "sys", "rules_director", "", "", map[string]any{"name": rules.Name, "image": rules.Hash,
			"answers": "her own deeds and plugins'", "world": "cabin", "car_source": carstate.SourceSM}, 1)
	case rules.Image != "": // the image alone, as an image before step 3 installs it: her director, and no world
		if err := openDirector(L, k, rules); err != nil {
			L.Close()
			out.Close()
			return nil, err
		}
	}
	// What judges a class of deeds is loaded before any plugin attaches: a deed of a judged class never meets a
	// moment without its judge. Its readings are answered here, from one look at the car's state and at the seats
	// (carworld). One that is refused is in her log by name, and its classes are shut.
	world := &carworld.World{Car: watch.Look, Cabin: fold.Look}
	for _, dir := range o.BenchJudges {
		name, err := carworld.Load(k, world, func(kind string, data map[string]any) { L.Append(now(), "sys", kind, "", "", data, 1) }, dir, "")
		why := ""
		if err != nil {
			why = err.Error()
		}
		L.Append(now(), "sys", "judge", "", "", map[string]any{"judge": name, "folder": dir, "taken": err == nil, "why": why, "bench": true}, 1)
	}
	var d *dialogue.Dialogue
	var agent *port.Agent
	switched := make(chan struct{}, 1) // a plugin was switched off or on
	if len(o.Plugins) > 0 {
		agent = port.New(port.Config{Plugins: o.Plugins, Core: k, LogValues: o.LogValues,
			Say: func(key, text string) {
				if err := d.NoteKey(key, "important", text); err != nil {
					L.Append(now(), "sys", "plugin_say", "", "", map[string]any{"error": err.Error()}, 1)
				}
			},
			Know: func(key, line string) { d.Context(key, line) },
			Sounds: func(on bool) { // a song's words are not the person's: while it sounds, her name comes first
				word := "off"
				if on {
					word = "on"
				}
				if err := d.Do("program", word); err != nil {
					L.Append(now(), "sys", "plugin_sounds", "", "", map[string]any{"error": err.Error()}, 1)
				}
			},
			Meant: k.ItFor,
			Done: func(tool string, args map[string]any) {
				if l := later.Load(); l != nil {
					l.done(tool, args)
				}
				if f := wrong.Load(); f != nil {
					go f.done(tool, args) // a question to her rules: not inside the answer of a tool
				}
			},
			Switched: func() {
				select {
				case switched <- struct{}{}:
				default: // told, and not yet looked at
				}
			},
			Added: func(ts []port.VoiceTool) error { return d.AddTools(pluginTools(gate, ts)) },
			Log:   func(kind string, data map[string]any) { L.Append(now(), "sys", kind, "", "", data, 1) }})
		keeper.Ask(agent)
	}
	if k.Tasks != nil { // a task's tools as the car gives them (agentloop.go), asked at each task's start
		k.Tasks.SetCatalog(taskCatalog(k, agent))
		L.Append(now(), "sys", "tasks_on", "", "", map[string]any{"provider": ts.Provider, "model": ts.Model, "escalate": conf.Escalate,
			"max_turns": conf.Tasks.MaxTurns, "max_tokens": conf.Tasks.MaxTokens}, 1)
	}
	// Her Timers card: a plugin to IVI Core whose node is here (timerscard.go). She keeps timers when she has her
	// world (her rules given); without one k.Timers is nil and there is no card.
	if agent != nil && k.Timers != nil {
		serveTimers(agent, k.Timers.Items, L.Subscribe(64),
			func(kind string, data map[string]any) { L.Append(now(), "sys", kind, "", "", data, 1) })
	}
	// What is coming (agendacard.go): Nina Live's Agenda, served where the car has it installed (a plugin of IVI Core
	// that says served_by: nina). No calendar is signed in in a car yet: her timers alone, and it says so.
	// Her pages' own door (pagedoor.go), where no IVI Core asks for them (a desktop's Nina Qt): opened only when Pages
	// is given. A car's door (PagesGroup) carries her settings page alone (settingsDoor); every other page there is
	// answered over Theia alone (door stays nil for them).
	var door, settingsDoor *pageDoor
	if o.Pages != "" {
		settingsDoor = newPageDoor()
		settingsDoor.group = o.PagesGroup
		if _, err := settingsDoor.serve(ctx, o.Pages); err != nil {
			return nil, err
		}
		if o.PagesGroup == "" {
			door = settingsDoor
		}
	}
	var own []port.VoiceTool // her tools that are her process's own: of a card served here
	if agent != nil {        // what the plugins' cards and pages offer to be asked of what they show (intents.go)
		door := &intentDoor{att: k, plugins: agent, gate: gate.Intent, now: time.Now,
			do: func(action, arg string) error { return d.Do(action, arg) },
			status: func() (bool, string) {
				st := d.Status()
				return st.Awake, st.Unreachable
			},
			after: func(t time.Duration, f func()) { time.AfterFunc(t, f) },
			log:   func(kind string, data map[string]any) { L.Append(now(), "sys", kind, "", "", data, 1) }}
		intents.Store(door)
		own = append(own, door.tool())
		serveIntents(agent, door, func() (<-chan map[string]any, func()) { return d.Subscribe() })
	}
	// quiet for this trip, asked in words (peace.go), and a wish for later on it (later.go): both need her rules
	sysRow := func(kind string, data map[string]any) { L.Append(now(), "sys", kind, "", "", data, 1) }
	var quiet *peace
	if composed {
		quiet = &peace{core: k.DNDAsked, car: watch.State, know: func(line string) { d.Context("peace", line) }, log: sysRow, now: time.Now}
		own = append(own, quiet.tool())
		if agent != nil {
			l := &laters{tell: k.Tell, deedOf: agent.DeedOf, car: watch.State, arrived: arrivedBy(agent.Look), near: nearBy(agent.Look),
				peace: quiet.since,
				ask: func(text string) error {
					askAwake(d, laterNote, text, func(err error) { sysRow("later", map[string]any{"what": "not asked", "err": err.Error()}) })
					return nil
				},
				know: func(line string) { d.Context(laterNote, line) }, log: sysRow, now: time.Now}
			// on goroutines of their own, as askAwake: the dialogue takes them when it can, and not at all once it has ended
			awake := func() {
				if !d.Status().Awake {
					_ = d.Do("wake", "")
				}
			}
			l.promised = &promised{l: l, car: watch.State, log: sysRow, now: time.Now, back: func() { go d.Withdraw(promisedNote) },
				can: agent.Doable, more: gate.G.GoesOn,
				note: func(text string) {
					go func() {
						awake()
						if err := d.NoteKey(promisedNote, "important+ask", text); err != nil {
							sysRow("later", map[string]any{"what": "not noted", "err": err.Error()})
						}
					}()
				},
				say: func(sentence string) {
					go func() {
						awake()
						k.View.SayKey(laterNote, "important+ask", promisedSaid, "Say exactly this sentence to them now, and nothing else: \""+sentence+"\" Call nothing for it.", sentence)
					}()
				}}
			gate.G.NotNow = l.promised.notNow
			later.Store(l)
			own = append(own, l.tools()...)
			// what the car reports as wrong with itself: the contract beside her ontology, in her rules' package
			if c, err := faults.Read(filepath.Join(filepath.Dir(conf.Ontology), faults.File)); err != nil {
				sysRow("faults_none", map[string]any{"name": rules.Name, "err": err.Error()})
			} else if dom := cabinDom.Load(); dom != nil && k.World != nil {
				kept, drive := dom.Faults()
				wrong.Store(&carFaults{c: c, w: faults.New(c, kept, drive, func(ev sw.Event) {
					if _, err := k.World.Apply(ev); err != nil {
						sysRow("faults", map[string]any{"what": "not kept", "of": ev.ID, "err": err.Error()})
					}
				}), state: func(ctx context.Context) ([]byte, error) { return agent.StateOf(ctx, faultPlugin) }, explain: explainBy(agent.Look),
					tell: k.Tell, asks: k.TellAsked, car: watch.State, road: func() string { return roadOf(dom.Readings()) },
					say: func(level, key, text, words string) { k.View.SayKey(faultNote, level, key, text, words) }, log: sysRow, now: time.Now})
				sysRow("faults_on", map[string]any{"systems": len(c.Family), "stands": c.Stands.String(), "absent": c.Absent.String(), "keeps": o.RulesKeep})
			}
		}
	}
	if turn != nil {
		turn.ask, turn.due, turn.log = k.TellAsked, k.Tell, sysRow
		turn.reads = func(port, key string) bool {
			return table != nil && slices.ContainsFunc(table.Groups(), func(g readings.Group) bool { return g.Port.Name == port && g.Key == key })
		}
		turn.note = func(level, key, text string) { k.View.SayKey(turnNote, level, key, text, "") }
		turn.stop = func() error { return herself.stops(func() error { return d.Do("stop", "") }) }
		turn.question = func(key, text string) {
			askAwake(d, key, text, func(err error) { sysRow("turn_told", map[string]any{"what": "not asked", "err": err.Error()}) })
		}
		f := wrong.Load()
		turn.back = func(atom string) {
			if f != nil {
				f.concluded(atom)
			}
		}
		turn.through = map[string]func(context.Context, string, string) (string, error){faults.Name: func(ctx context.Context, system, atom string) (string, error) {
			if f == nil {
				return "Nothing in this car reads what it reports. Say so.", nil
			}
			return f.turn(ctx, system, atom)
		}}
		own = append(own, turn.tool())
	}
	// what the car's own sensors say of here and now, a line of her context (carsays.go)
	var says *carSays
	var heard *readings.Fold // what is heard of the car in this run, on the link up now (carreadings.go)
	var reads func(sw.Event) // what it makes, into her world and, where a reading moved, to her rules
	if table != nil {
		heard = readings.NewFold(table)
		if dom := cabinDom.Load(); dom != nil && k.World != nil {
			reads = takeReadings(k.World.Apply, dom.Moved, k.Tell, sysRow)
		}
		says = &carSays{car: watch.State, know: func(line string) { d.Context(carNote, line) }, heard: heard.Heard, madeUp: madeUpCar()}
	}
	// whatever plays, stopped through the audio service (soundstop.go), on the connection of her turns: the one of the
	// car's sound or of her voice, bound below once it is made (the service keeps one connection of hers)
	var mediaEnd atomic.Pointer[func(context.Context) (int, error)]
	if o.AudioPort != "" {
		own = append(own, soundStop(func(ctx context.Context) (int, error) {
			if f := mediaEnd.Load(); f != nil {
				return (*f)(ctx)
			}
			return 0, errNoTurn
		}, func(kind string, data map[string]any) { L.Append(now(), "sys", kind, "", "", data, 1) }))
	}
	// Her routines (routines.go): what a step of one is in a car, and, below, her page of them (routinescard.go)
	var steps *routineSteps
	agendaServes := agent != nil && port.Serves(o.Plugins, agendaCardName, agendaCardID)
	if agendaServes || door != nil {
		var items func() []timers.Item
		if k.Timers != nil {
			items = k.Timers.Items
		}
		var rs func() []routines.Item
		if k.Routines != nil {
			rs = k.Routines.Items
		}
		var a *port.Agent
		if agendaServes {
			a = agent
		}
		// The calendar of the account the car carries, where its sign-in is in her home (calendar.go): read only.
		// Her tool for the same list goes to her voice with her others where the option says so (AgendaByVoice).
		cal := newGoogleCalendar(filepath.Join(o.Home, ".config", "nina", "google-token.json"))
		cal.changed = net.Changed()
		coming := serveAgenda(ctx, a, door, items, L.Subscribe(64), time.Now,
			func(kind string, data map[string]any) { L.Append(now(), "sys", kind, "", "", data, 1) }, cal, rs)
		if o.AgendaByVoice {
			own = append(own, coming)
		}
		L.Append(now(), "sys", "agenda_by_voice", "", "", map[string]any{"on": o.AgendaByVoice}, 1)
	}
	// "What I am doing and why" (narrationcard.go): her trace as a card, served where the car has it installed (a
	// plugin of IVI Core that says served_by: nina). It needs no world: it reads her log.
	if agent != nil && port.Serves(o.Plugins, narrationCardName, narrationCardID) {
		serveNarration(agent, L, func(kind string, data map[string]any) { L.Append(now(), "sys", kind, "", "", data, 1) })
	}
	if k.Routines != nil {
		steps = carRoutines(k, agent, own, func(key, text string) {
			if err := d.NoteKey(key, "important", text); err != nil {
				L.Append(now(), "sys", "routine_say", "", "", map[string]any{"error": err.Error()}, 1)
			}
		}, func(kind string, data map[string]any) { L.Append(now(), "sys", kind, "", "", data, 1) })
		if agent != nil && port.Serves(o.Plugins, routinesCardName, routinesCardID) {
			serveRoutines(agent, steps.items, k.RoutineButton, L.Subscribe(64),
				func(kind string, data map[string]any) { L.Append(now(), "sys", kind, "", "", data, 1) })
		}
	}
	charter, err := os.ReadFile(cfg.Expand(cfg.Charter))
	if err != nil {
		out.Close()
		return nil, fmt.Errorf("her charter: %w", err)
	}
	var parts func() string
	if agent != nil { // her voice opens with the installed plugins' parts in: they are read from the disk, now
		parts = agendaOnScreen(agent.Prompt, agendaServes, o.AgendaByVoice)
		cfg.Charter = SystemPath(o.Home)
		if err := os.WriteFile(cfg.Charter, []byte(withPlugins(string(charter), parts)), 0o600); err != nil {
			out.Close()
			return nil, err
		}
	}
	// What the car's systems reported since her last turn is told her under the car's word, not her dialogue's
	// default, a home's ("HOME (reported by the home's systems ..."). Her config's own line, if it has one, stays.
	if strings.TrimSpace(cfg.Dialog.Words.Reported) == "" {
		cfg.Dialog.Words.Reported = Reported
	}
	// A stop heard over what plays is sent to her as her name and this tail (fsttm-live's StopTail, whose own is "stop
	// the radio"): in a car a film or any player may be what plays, and her sound_stop stops it whatever it is.
	if strings.TrimSpace(cfg.Dialog.Words.StopTail) == "" {
		cfg.Dialog.Words.StopTail = StopTail
	}
	// The language her transcriber is given as a hint, where neither the person (prefs.language, first) nor her config
	// names one: the car's screens', not the process's locale, which in the car is C (the car, 2026-12-29: with no
	// language, "Hey Nina" came back in Devanagari letters, and her name was not matched). A hint, not a lock: the
	// service still hears another language spoken (its languageCodes: "hints about the languages present").
	if len(cfg.Dialog.Languages) == 0 {
		cfg.Dialog.Languages = []string{ScreenLanguage}
	}
	if agent != nil {
		talk.To(agent.Logger())
	}
	d, err = dialogue.New(ctx, cfg, dialogue.NewEvents(writers...), voiceTools(gate, k, steps, agent, own...))
	if err != nil {
		out.Close()
		return nil, fmt.Errorf("her dialogue: %w", err)
	}
	// a question of hers open (her card's, the held calls it asks for) keeps her awake past AwakeFor until it is
	// answered or lapses (fsttm-live dialog.Config.Asking): she does not fall asleep over her own question
	herself.heard.Store(func() bool { return d.Status().Speaking })
	d.Asking = func() bool { return len(k.Asking()) > 0 }
	// where a voice came from, asked of the car's audio service at an utterance's end (voicefrom), where the unit has a
	// table of the wheel's place (wheelplace.go). Without one nobody is asked, and no turn has a direction
	if wheel.set {
		from := &voicefrom.Asker{Ask: askVoice(), Changed: func(answers, standIn bool) {
			L.Append(now(), "sys", "voice_from", "", "", map[string]any{"answers": answers, "stand_in": standIn}, 1)
		}}
		d.Direction = from.Direction
	}
	if o.Audio != "" { // her dialogue plays her voice itself: the sound bubble is its gain, now and at each change
		d.SetGain(bubbleGain(d.Prefs()))
		d.OnPrefs = func(p dialogue.Prefs) { d.SetGain(bubbleGain(p)) }
	}
	deafFor := ""
	if !spotter.ready.Load() {
		deafFor = noWakeWord
		deafen(d)
	}
	// which of her two listeners are at work (wake.go): her name alone, and at the head of a sentence. With the first
	// alone "Nina, play the radio" in one breath mostly passes her by; without the first she has no microphone.
	L.Append(now(), "sys", "wake_word", "", "", map[string]any{"name": deafFor == "", "sentence": deafFor == "" && cfg.Dialog.Wake.KWS != "", "models": cfg.Dialog.Wake.Model}, 1)
	// With no key nothing can hear the person or answer them (her ears, her wake and her voice are the cloud's): her
	// status says so, and her panel shows it in place of its invitation to speak (the owner met "Say Nina" in a guest
	// with no key and asked what was broken, 24 December 2026). A car's words: nobody types a key into a car's page;
	// it is placed when the car is provisioned. With a key there, her own sentence (the network's).
	keyFile := cfg.Expand(cfg.Key)
	d.Unreachable = func(err error) string {
		if !hasKey(keyFile) {
			return noKeyWords
		}
		if dialogue.ReachWhy(err) == "network" { // the car's own words for no internet (its bar: "no internet")
			return noNetworkWords
		}
		return "" // her own sentence
	}
	// a question the reply timeout gave up with nothing of hers: the car's words, once, in place of her silence (fsttm-live
	// Dialogue.NoReply; revisor, 2 January 2027); a note or a reminder keeps its silence
	d.NoReply = func(called bool) string {
		if called { // a deed may be done: asked again, it would be done twice
			return noReplyCalledWords
		}
		return noReplyWords
	}
	// why, for her screens (status unreachable_why; revisor, 31 December 2026): "key" while none is placed; else the
	// dialogue's reading ("network" or "")
	d.UnreachableWhy = func(error) string {
		if !hasKey(keyFile) {
			return "key"
		}
		return ""
	}
	// Her core's voice is her dialogue, as in Nina Live (its app: k.SetVoice(d)): what her core has to say by itself
	// reaches her (a timer's ring is an urgent note: said at the next free floor whether she is talking or asleep),
	// what it knows is her silent context (the timers set, the time), and its settings are told to her panel's
	// pages. Without it her core's notes reached nobody in a car (claudia, 24 December 2026: a ring right to the
	// second that no one heard).
	k.SetVoice(d)
	// What she has to tell and her voice cannot say (no key, no network) is kept in words for the person (nina-core
	// view and core/unsaid.go: her log's row, her panel's event "unsaid", Core.Unsaid): whether her mind is reached
	// is her dialogue's status, which her core does not know. With Options.Notices they go to the car's notices.
	k.View.Reached = func() bool { return d.Status().Unreachable == "" }
	persons := personaRoots{given: o.Personas, installed: o.Plugins}
	if agent != nil {
		persons.off = agent.Off // as IVI Core says it
	}
	who := newPersonaHost(d, k.AsksAs, string(charter), parts, PersonaPath(o.Home), persons, d.Prefs().VoiceName)
	if moods { // a stand-in's own temperament while it stands in, and a mood held (personas.go)
		who.runMoods(k, temperament)
	}
	// her panel's actions her dialogue does not know: a press on one of her cards, and who is here (the owner's)
	tellCards, press := askedCards(d, k)
	cards.Store(&tellCards)
	d.OnAction = func(action, arg string) (bool, error) {
		if ok, err := press(action, arg); ok {
			return true, err
		}
		if ok, err := who.Action(action, arg); ok {
			return true, err
		}
		if coreActions[action] || moods && moodActions[action] { // her settings, kept by her core as in Nina Live (nina-core core/settings.go)
			return k.Action(action, arg)
		}
		return false, nil
	}
	if l := later.Load(); l != nil {
		l.promised.her = who.names
	}
	who.start()
	// Her settings as Nina Live's page (settingspage.go), served where the car has it installed (a plugin of IVI Core
	// that says served_by: nina): the page's calls answered by her panel inside this process.
	// The voice key of the car's keyboard (keyboardnode.go): the System UI's road to her dictation. No plugin and no
	// card: served whenever her port runs.
	if agent != nil {
		serveKeyboard(agent, d.PanelCall, d.Subscribe,
			func(kind string, data map[string]any) { L.Append(now(), "sys", kind, "", "", data, 1) })
	}
	// Day and night as the person chose it, and as the car senses it (appearance.go): told at her start, at a choice,
	// and at each change of DayNightMode heard on the Databroker, when this car has one (vss: IVX_VEHICLE_BROKER).
	look := openAppearance(AppearancePath(o.Home), d.Log)
	look.told()
	if to, ok := vss.FromEnv(); ok {
		go hearDayNight(ctx, to, look, func(kind string, data map[string]any) { L.Append(now(), "sys", kind, "", "", data, 1) })
	}
	// what her world reads of the car, from the same Databroker (carreadings.go)
	if to, ok := vss.FromEnv(); ok && table != nil && reads != nil {
		go hearReadings(ctx, to, table, heard, reads, func(kind string, data map[string]any) { L.Append(now(), "sys", kind, "", "", data, 1) })
	}
	serves := agent != nil && port.Serves(o.Plugins, settingsPageName, settingsPageID)
	if serves || settingsDoor != nil {
		var a *port.Agent
		if serves {
			a = agent
		}
		// The car's software (software.go): UCM is asked, and whether the car stands is her car watch's word
		parked := func() (bool, bool) {
			st := watch.State()
			return st == carstate.Parked, st != carstate.StateUnknown
		}
		serveSettings(ctx, a, settingsDoor, d.PanelCall, d.Subscribe,
			func(kind string, data map[string]any) { L.Append(now(), "sys", kind, "", "", data, 1) }, moods, askUCM(), parked, look)
	}
	// Her questions on a page of the shell, for when her own window is small (questionpage.go). Off in every image.
	if asks := agent != nil && port.Serves(o.Plugins, questionPageName, questionPageID); o.QuestionPage && (asks || door != nil) {
		var a *port.Agent
		if asks {
			a = agent
		}
		serveQuestions(ctx, a, door, k.OpenCards, d.PanelCall, d.Subscribe,
			func(kind string, data map[string]any) { L.Append(now(), "sys", kind, "", "", data, 1) })
	}
	// Who sits where: the Vehicle Observer asked about once a second, and the fold that keeps the stays (cabin). Her
	// log has whether the observer answers, its source's name and how many seats the car's map has: nothing of a
	// seat's reading is for a log. A judging package's readings are answered from the stays (carworld).
	seats := &cabin.Watch{Ask: askSeats(), Fold: fold, Changed: func(answers bool, source string, n int) {
		L.Append(now(), "sys", "cabin_seats", "", "", map[string]any{"answers": answers, "source": source, "seats": n}, 1)
	}}
	var seen []func(cabin.Look)
	if moods { // her greeting, where her moods run: somebody sits where the cabin was empty (arrival.go)
		seen = append(seen, newArrivals(func(since float64) { k.Arrived(since) }, now, alive).Seen)
	}
	if o.LoneSeat { // one seat taken: a turn is heard from there (loneseat.go)
		seen = append(seen, func(l cabin.Look) { k.HeardFrom(loneSeat(l)) })
	}
	L.Append(now(), "sys", "heard_from", "", "", map[string]any{"lone_seat": o.LoneSeat}, 1)
	if len(seen) > 0 {
		seats.Seen = func(l cabin.Look) {
			for _, f := range seen {
				f(l)
			}
		}
	}
	car := &Car{quiet: quiet, later: later.Load(), faults: wrong.Load(), turn: turn, talk: herself, says: says, heardOf: heard, reads: reads, dom: cabinDom.Load(), D: d, K: k, Log: L, net: net, opts: o, out: out, who: who, port: agent, switched: switched, gate: gate, wheel: wheel, car: watch, seats: seats, world: world, pages: settingsDoor, own: own, steps: steps, told: told, deafFor: deafFor, board: board, shipped: shipped, setLevels: d.SetLevels, runDialogue: d.Run}
	if o.Sound && o.Audio == "" {
		record, play := sound.PipeWire()
		if o.MicSource != "" {
			record = sound.PipeWireFrom(o.MicSource, o.MicChannels)
		}
		car.ears = sound.New(sound.Config{Her: d, Record: record, Play: play, Channels: o.MicChannels, Speech: o.MicSpeech, Ref: o.MicRef, Focus: o.AudioPort, Duplex: o.Duplex, Tail: o.MicTail, Capture: o.AudioCapture, Heard: car.heard, Closed: deafFor,
			Switches: func() (bool, bool) { p := d.Prefs(); return p.Mic, p.Voice },
			Level:    func() float64 { p := d.Prefs(); return sound.Carries(p.Bubble, p.BubbleSlope, p.BubbleOffset) },
			Log:      func(kind string, data map[string]any) { L.Append(now(), "sys", kind, "", "", data, 1) }})
	}
	if o.Audio != "" && o.AudioPort != "" {
		car.voice = sound.NewVoiceTurn(o.AudioPort, func(kind string, data map[string]any) { L.Append(now(), "sys", kind, "", "", data, 1) })
	}
	switch {
	case car.voice != nil:
		end := car.voice.EndMedia
		mediaEnd.Store(&end)
	case car.ears != nil:
		end := car.ears.EndMedia
		mediaEnd.Store(&end)
	}
	return car, nil
}

// coreActions: her panel's actions that her core takes in a car, from any of her screens: do not disturb and its
// times of day. Her look, her temperament and her greeting's switch are taken only where her moods run (moods.go:
// moodActions).
// noKeyWords: her words while the car has no key of hers (her status's unreachable; said to who writes to her)
const noKeyWords = "I have no key yet, so I can't hear or answer you. It is placed when the car is set up."

// noNetworkWords: with a key placed, the network gave no answer before a connection stood (revisor, 31 December 2026)
const noNetworkWords = "I can't reach the internet right now, so I can't answer you."

// noReplyWords: her mind gave nothing before the reply timeout, to a question somebody waits for (SITL, 2 January 2027:
// five of 46 turns of a local model, and she stayed silent). English, as the car's screens (ScreenLanguage).
const noReplyWords = "Sorry, I lost that. Say it again, please."

// noReplyCalledWords: the same, after a tool was called in that turn (revisor, 2 January 2027)
const noReplyCalledWords = "Sorry, I can't tell you how that went. Please have a look."

// hasKey: the file is there and holds something. Its content goes nowhere.
func hasKey(path string) bool {
	b, err := os.ReadFile(path)
	return err == nil && len(strings.TrimSpace(string(b))) > 0
}

var coreActions = map[string]bool{"dnd": true, "dnd_spans": true}

// askCar: who is asked how the car stands: Theia's State Management. (A variable for her tests alone: no option, no
// configuration and no environment selects another source, so a product cannot read a stand-in's word.)
var askCar = carstate.AskSM

// herClock: her core's clock, in seconds; nil: the car's own (now). (A variable for her tests alone, as askCar is: a
// test drives her clock on through hours that are not waited for.)
var herClock func() float64

// SentWait: how long her core waits in a car for what became of a deed its plugin only took, before she answers. The
// car's default (ivx-controller, 25 December 2026, after claudia's count in a guest: with it ten of ten were said as
// done and each was confirmed after 4 to 210 ms, her first sound 1.3 to 1.7 s after the ask with it and without; a
// deed that failed was told once).
const SentWait = 600 * time.Millisecond

func (o Options) sentWait() time.Duration {
	if o.SentWait == 0 {
		return SentWait
	}
	return max(o.SentWait, 0)
}

// StopTail: what follows her name in the turn a stop heard over what plays becomes (her dialogue's
// dialog.words.stop_tail): what plays, not the radio alone.
const StopTail = ", stop what is playing."

// ScreenLanguage: the language of the car's screens (BCP-47). IVX's words are in English alone; when its screens
// have others, the car's own choice of them is read here instead.
const ScreenLanguage = "en"

// Reported: the heading over what the car's systems reported since her model's last turn (her dialogue's
// dialog.words.reported; ivx-controller's orders: "the heading's word for the place").
const Reported = "CAR (reported by the car's systems since your last turn; for you, not to announce):"

// askNotices: how the car's notices are asked. (For her tests alone, as askCar is.)
var askNotices = notices.AskNotices

// askSeats: who is asked who sits where: the Vehicle Observer. (For her tests alone, as askCar is.)
var askSeats = cabin.AskObserver

// askVoice: who is asked where a voice came from: the car's audio service. (For her tests alone, as askCar is.)
var askVoice = voicefrom.AskAudio

// Run starts her panel and her core's beat and runs her dialogue until ctx ends. Her panel is her only door: if it ends
// while she runs (its socket cannot be listened on, its server stops), she ends too, with its error, rather than run on
// unreachable (the platform's unit then restarts her, or fails visibly).
//
// At its end Run waits for what it started (her beat, her log's bounding, the car's state, the seats and the rest:
// RunEndWait at most, and a row in her log names what did not end), then closes her log: after Run nothing of this
// core writes a row. Her log numbers its rows from a count read at its opening, so a beat still going of a core that
// had "ended" could give a row the number the next start on the same home gives its first (CI, 25 December 2026:
// "UNIQUE constraint failed: events.seq", a test that starts her twice). Nothing changes while she runs.
func (c *Car) Run(ctx context.Context) error {
	defer c.out.Close()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var parts []runPart
	start := func(name string, f func()) {
		ended := make(chan struct{})
		parts = append(parts, runPart{name, ended})
		go func() { defer close(ended); f() }()
	}
	defer func() { cancel(); c.end(parts) }() // after her port and her ears, which are waited for below
	events, unsubscribe := c.D.Ev.Subscribe()
	// Her panel keeps the last "personas" it saw, for a view that comes later, and it starts after Open told who can be
	// here: told again each time her panel says that it listens.
	turns, unheard := c.D.SubscribePrivate() // with where a turn's voice came from, which hears ends (wheelplace.go)
	start("her turns", func() {
		defer unheard()
		followTurns(ctx, turns, c.hears, c.gate.G.Spend, c.K.ConfirmSaysTaken, c.D.Context)
	})
	// her mind tried again while she is unreachable for the network (mindretry.go)
	start("her mind, tried again", func() {
		tryMind(ctx, mindReach{unreachable: func() string { return c.D.Status().Unreachable }, connect: c.D.Mind.Connect,
			log: func(kind string, data map[string]any) { c.Log.Append(now(), "sys", kind, "", "", data, 1) }, changed: c.net.Changed()})
	})
	listens, deaf := c.D.Ev.Subscribe()
	start("who is here, told again", func() {
		defer deaf()
		for {
			select {
			case <-ctx.Done():
				return
			case e, ok := <-listens:
				if !ok {
					return
				}
				if e["ev"] == "web" && e["error"] == nil {
					c.who.tell()
				}
			}
		}
	})
	// a person installed, updated or removed while she runs
	start("who can be here", func() { c.who.follow(ctx, time.Second) })
	ended, err := c.D.StartPluginsWatched(ctx) // a plugin the car does not carry, named in her config: refused here
	if err != nil {
		unsubscribe()
		return err
	}
	if c.opts.PanelGroup {
		err = openToGroup(ctx, c.opts.Grpc, events)
	}
	unsubscribe()
	if err != nil {
		return err
	}
	start("her beat", func() { c.K.Run(ctx, time.Second) })
	start("her log's bounding", func() { c.keepLogBounded(ctx) })
	if c.told != nil {
		start("her notices", func() { c.told.Run(ctx) })
	}
	start("the car's state", func() { c.car.Run(ctx) }) // asked at her start and from then on
	start("the seats", func() { c.seats.Run(ctx) })
	if c.quiet != nil {
		start("quiet, asked for", func() { c.quiet.run(ctx, time.Second) })
	}
	if c.later != nil {
		start("what waits for later", func() { c.later.run(ctx, 2*time.Second) })
		start("what was not kept for later", func() { c.later.promised.run(ctx) })
	}
	if c.turn != nil {
		start("what a person's words told", func() { c.turn.run(ctx) })
	}
	if c.faults != nil {
		start("what the car reports as wrong", func() { c.faults.run(ctx, faultBeats) })
	}
	if c.says != nil {
		start("what the car reads", func() { c.says.run(ctx, 2*time.Second) })
	}
	if c.voice != nil {
		start("her voice's turn", func() { c.voice.Run(ctx) })
		start("her voice's turn, wanted", func() {
			holdVoiceTurn(ctx, c.voice.Want, func() bool {
				st := c.D.Status()
				return voiceWanted(st.Speaking, st.Replying, c.D.Prefs().Voice)
			}, voiceLook, voiceTail)
		})
	}
	if c.ears != nil {
		heard := make(chan struct{})
		go func() { c.ears.Run(ctx); close(heard) }()
		defer func() { cancel(); <-heard }()
	}
	if c.opts.ArrayState != "" { // the levels set before her microphone opens, and followed while she runs
		waitArray(ctx, c.opts.ArrayState, 5*time.Second, 250*time.Millisecond)
		l, _, _ := boardOrShipped(c.opts.ArrayState, c.board, c.shipped)
		c.setLevels(l.floor, l.margin)
		start("the array's state", func() {
			followArray(ctx, c.opts.ArrayState, c.board, c.shipped, time.Second, c.setLevels, c.D.Log)
		})
	}
	done := make(chan error, 1)
	go func() { done <- c.runDialogue(ctx) }()
	var plugins chan error // nil: never
	if c.port != nil {
		plugins = make(chan error, 1)
		go func() { plugins <- c.port.Run(ctx) }()
		events, unsubscribe := c.D.Ev.Subscribe()
		defer unsubscribe()
		start("who is here, after a plugin came", func() {
			for {
				select {
				case <-ctx.Done():
					return
				case e := <-events:
					if e["ev"] == "sleep" { // a plugin that was installed, updated or switched off while she was awake
						c.who.refresh()
					}
				case <-c.switched: // awake, it ends her conversation: her tools are other ones already (Tools.Offer)
					if !c.D.Status().Awake {
						c.who.refresh()
					}
				}
			}
		})
		defer func() { cancel(); <-plugins }() // it takes its last calls back before her core goes
	}
	select {
	case err := <-done:
		return err
	case err := <-plugins:
		plugins <- nil // for the wait above
		cancel()
		<-done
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

// RunEndWait is how long Run waits at its end for what it started, all together.
var RunEndWait = 3 * time.Second

// runPart is one thing Run started, by its name for her log, and the sign that it ended.
type runPart struct {
	name  string
	ended chan struct{}
}

// end waits for Run's parts (RunEndWait at most, all together), says in her log which did not end, and closes her log.
func (c *Car) end(parts []runPart) {
	late := time.After(RunEndWait)
	var still []string
	for _, p := range parts {
		c.waited = append(c.waited, p.name)
	}
	for i, p := range parts {
		select {
		case <-p.ended:
			continue
		case <-late:
		}
		for _, q := range parts[i:] { // the time is over: whoever has not ended by now
			select {
			case <-q.ended:
			default:
				still = append(still, q.name)
			}
		}
		break
	}
	if len(still) > 0 {
		c.Log.Append(c.K.Cfg.Now(), "sys", "run_end", "", "", map[string]any{"still_running": still, "waited": RunEndWait.String()}, 1)
	}
	c.Log.Close()
}

// openToGroup lets her group reach her panel's socket, once hers is there (her panel says so; before that, one may be
// there that a core before her left). Its folder is the unit's to open.
func openToGroup(ctx context.Context, addr string, events <-chan map[string]any) error {
	path, ok := strings.CutPrefix(addr, "unix:")
	if !ok {
		return nil
	}
	late := time.After(5 * time.Second)
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-late:
			return fmt.Errorf("her panel's socket for her group: not there in 5 s")
		case e := <-events:
			if e["ev"] == "web" && e["grpc"] != nil {
				if e["error"] != nil {
					return nil // Run hears of it
				}
				return os.Chmod(strings.TrimPrefix(path, "//"), 0o660)
			}
		}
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

// notInTheCar: domains of hers that the car does not have. Music is a plugin's there: "play some jazz" is the radio's,
// and her own music rules have no player (ivx-controller's working ruling, s-9421bfa0 step 4; the owner may change it:
// this is its one place).
//
// Habits ("again", "the usual") is not offered either, yet: it repeats what she did by her own tools (a timer) and
// not a plugin's deed. Tried with the real radio: after a play and a stop, "again" answers "Let me see what you did
// last." and nothing follows. In a car "again" is the radio's nearly always, so the offer would lead nowhere where
// it is most asked. Its member runs. Back in when her habits know a plugin's deed.
var notInTheCar = map[string]bool{"music": true, "habits": true}

// notOfACabin: tools her core adds by itself that have nothing to read in a car. home_read reads a home as its own
// model has it (rooms, devices, readings); the cabin's world has no line of that kind, and what the car is reaches
// her through its plugins' own reading tools.
var notOfACabin = map[string]bool{"home_read": true}

// notYetInACar: verbs of her own tools that her host refuses in a car, each with the sentence her model is given.
// A reminder by an occasion: "when I leave" is due in a car when every seat is empty, so it would be said to nobody
// (tried: it follows the seats). She reminds at a time. Back when leaving means the car switched off with the
// driver still in it (ivx-controller, 24 December).
var notYetInACar = map[string]map[string]string{"home_timers": {"REMIND": "In the car I can remind you at a time."}}

// atATime: a refused verb whose call already names a time is hers to put right, by the verb the car has for it (SITL,
// 2026-12-29: "Remind me every weekday at eight to call the office" came as REMIND with at and every, was refused "In
// the car I can remind you at a time.", and she gave up): sent back to be called again.
var atATime = map[string]map[string]func(args map[string]any) string{"home_timers": {"REMIND": func(args map[string]any) string {
	switch {
	case filled(args["every"]):
		return dialoguegate.Repair("In the car a reminder that comes back is intent REPEAT, with its at and every")
	case filled(args["at"]):
		return dialoguegate.Repair("In the car a reminder at a clock time is intent ALARM, with its at")
	}
	return ""
}}}

// filled: an argument the call gives (a model sends "" or "false" for one it leaves out).
func filled(v any) bool {
	s := strings.TrimSpace(fmt.Sprint(v))
	return v != nil && s != "" && s != "false" && s != "0" && s != "<nil>"
}

// refusing: t, with the verbs the car does not offer yet refused before her rules are asked, and said so in her log.
func refusing(k *core.Core, t tasks.Tool) func(context.Context, map[string]any) (string, string) {
	verbs := notYetInACar[t.Name]
	if verbs == nil {
		return t.Call
	}
	return func(ctx context.Context, args map[string]any) (string, string) {
		verb, _ := args["intent"].(string)
		sentence, no := verbs[strings.ToUpper(strings.TrimSpace(verb))]
		if !no {
			return t.Call(ctx, args)
		}
		if put := atATime[t.Name][strings.ToUpper(strings.TrimSpace(verb))]; put != nil {
			if repair := put(args); repair != "" {
				sentence = repair
			}
		}
		k.Log.Append(k.Cfg.Now(), "sys", "not_in_a_car", t.Name, "", map[string]any{"verb": verb, "said": sentence}, 1)
		return "refused", sentence
	}
}

// worldBeat: how often her world settles on its own clock (a timer falls due within it).
const worldBeat = time.Second

// voiceTools: her core's tools, the installed plugins', and her process's own (a card served in it: what is coming),
// declared to her voice (her core has none without a world).
func voiceTools(gate *port.Gate, k *core.Core, steps *routineSteps, plugins *port.Agent, own ...port.VoiceTool) dialogue.Tools {
	var all []port.VoiceTool
	for _, t := range k.HomeTools() {
		if !notInTheCar[t.Domain] && !notOfACabin[t.Name] {
			call := refusing(k, t)
			if t.Name == "home_routines" && steps != nil {
				call = steps.ask(call)
			}
			all = append(all, port.VoiceTool{Name: t.Name, Description: t.Description, Parameters: t.Parameters, Call: call})
		}
	}
	if plugins != nil {
		all = append(all, plugins.Tools()...)
	}
	all = append(all, own...)
	tools := pluginTools(gate, all)
	if plugins != nil { // asked at each session and each turn: those of a plugin that is switched off are not hers
		tools.Offer = plugins.Offers
	}
	return tools
}

// pluginTools: tools as her voice has them, each behind her dialogue gate (gate nil: a test's, as they are).
func pluginTools(gate *port.Gate, all []port.VoiceTool) dialogue.Tools {
	var decls []*genai.FunctionDeclaration
	funcs := map[string]dialogue.ToolFunc{}
	for _, t := range all {
		parameters, call := gate.Tool(t)
		decls = append(decls, &genai.FunctionDeclaration{Name: t.Name, Description: t.Description, ParametersJsonSchema: parameters})
		funcs[t.Name] = call
	}
	if len(decls) == 0 {
		return dialogue.Tools{Funcs: funcs}
	}
	return dialogue.Tools{Decls: []*genai.Tool{{FunctionDeclarations: decls}}, Funcs: funcs}
}

// UnsensedSeats is the car's table of seats while nothing senses which seat a turn comes from: a turn is from no seat
// (""), and that is the owner's, so whoever speaks to her asks and answers as the owner (the owner's rule until
// direction is sensed: the speaker's yes counts). The table has to be there: the car's rules take the authority unit
// and are told the role of whoever answered with every yes; with no table her core told them nobody's, and no yes
// counted for anything she asked. When the cabin says where a turn came from (Core.HeardFrom), the seats' own roles
// go in here, and a seat it does not have is a guest's.
func UnsensedSeats() *core.Seats { return &core.Seats{Roles: map[string]string{"": core.Owner}} }

// seatsOf: her core's table of seats: the owner's roles by seat where one taken seat says where a turn came from
// (Options.LoneSeat, loneseat.go), the unsensed table else.
func seatsOf(loneSeat bool) *core.Seats {
	if loneSeat {
		return SeatedSeats()
	}
	return UnsensedSeats()
}

// hears: an event of her dialogue, for her gate and her port: a turn with the place its voice came from, as one word,
// and no angle any more (wheelplace.go).
func (c *Car) hears(e map[string]any) {
	e = c.wheel.placed(e)
	c.gate.Observe(e)
	c.turn.began(e)
	c.talk.hears(e)
	if c.later != nil {
		c.later.promised.hears(e)
	}
	if c.port != nil {
		c.port.Heard(e) // when they spoke, for what her deeds bring onto the screen
	}
}

// followTurns gives her dialogue gate the turns its tools' calls belong to, and a person's words to her open question
// first: when they answer it (a yes, a no), the turn is that answer and asks for nothing else (spend), and what became
// of it stands in her context beside the turn, so that she says it and guesses nothing.
func followTurns(ctx context.Context, events <-chan map[string]any, observe func(map[string]any), spend func(string) bool,
	answer func(via, words string, taken func()) (bool, string), know func(key, line string)) {
	for {
		select {
		case <-ctx.Done():
			return
		case e, ok := <-events:
			if !ok {
				return
			}
			observe(e)
			words, _ := e["text"].(string)
			if note, _ := e["note"].(bool); e["ev"] != "turn" || note || strings.TrimSpace(words) == "" {
				continue // her own turn, a note, or nothing said
			}
			answered, became := answer(core.ViaRoom, words, func() { spend("") })
			line := ""
			if answered {
				spend(became)
				line = "Their answer to your question: " + became
			}
			know("answer", line)
		}
	}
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

// byDialogue: her microphone and speaker are her dialogue's own (Options.Audio): the file's "audio:" part over her
// config's, key by key, in fsttm-live's names (what it does not name stays the car's: carLevels).
// path: a file, or the name of one of the car's own (carAudio: respeaker, pipewire).
func byDialogue(cfg *dialogue.Config, path string) error {
	b, err := carAudio.ReadFile("audio/" + path + ".yaml")
	if strings.ContainsRune(path, '/') || err != nil {
		if b, err = os.ReadFile(path); err != nil {
			return fmt.Errorf("her audio: %w", err)
		}
	}
	var part struct {
		Audio yaml.Node `yaml:"audio"`
	}
	if err := yaml.Unmarshal(b, &part); err != nil {
		return fmt.Errorf("her audio %s: %w", path, err)
	}
	if part.Audio.Kind != yaml.MappingNode {
		return fmt.Errorf("her audio %s: no audio part", path)
	}
	if err := part.Audio.Decode(&cfg.Audio); err != nil {
		return fmt.Errorf("her audio %s: %w", path, err)
	}
	return nil
}

// carAudio: the car's own audio parts, by name (-audio NAME): respeaker (the array's speech and reference, its echo
// cancelled by the array) and pipewire (a PipeWire microphone with no reference: an emulator's).
//
//go:embed audio/*.yaml
var carAudio embed.FS

// carFloor: the ReSpeaker array's (carLevels).
const carFloor = -38

// carLevels: how her dialogue tells a voice in a car, set at each start (her config is written once and kept, so a car's
// home made before them gets them too; nobody edits a car's). As Nina Live hears on the same ReSpeaker array (the owner's
// working card, 27 December 2026): VAD mode 3, hang 700 ms, voiced frames under -38 dBFS not a voice, an utterance at
// most 25 s. Her voice's own level (audio.level) is the car's (sound/loudness.go), not taken. With the array's echo
// reference (ref): her microphone gives her the person's voice over hers only (sound/reference.go), and HomeFrame
// carries no reference, so her barge-in is by level (fsttm-live audio.barge -1, barge_level -38: 8 of 15 voiced frames
// that loud while she speaks).
// floor: a machine's own (Options.MicFloor), 0 the array's -38.
func carLevels(cfg *dialogue.Config, ref bool, floor float64) {
	if floor == 0 {
		floor = carFloor
	}
	cfg.Audio.VADMode, cfg.Audio.Hang, cfg.Audio.MinLevel, cfg.Audio.MaxUtt = 3, 700*time.Millisecond, floor, 25*time.Second
	if ref {
		cfg.Audio.Barge, cfg.Audio.BargeLevel = -1, -38
	}
}

// boardLevels: what the board's configuration says over her audio part's: the barge-in margin, set where the board's
// array has its own gain (0: the part's).
func boardLevels(cfg *dialogue.Config, margin float64) {
	if margin != 0 {
		cfg.Audio.Barge = margin
	}
}

// bubbleGain: her voice's gain (1: as recorded) for the sound bubble of her settings, where her dialogue plays it
// itself (-audio): as sound/loudness.go carries it where the car plays it (the owner, 2026-12-28: the gain in her
// settings' sound bubble "doesn't work now"; with -audio nothing applied it). fsttm-live keeps it to [0.2, 2] and never
// clips it.
func bubbleGain(p dialogue.Prefs) float64 {
	return math.Pow(10, sound.Carries(p.Bubble, p.BubbleSlope, p.BubbleOffset)/20)
}

// Logger: her node's logger, Theia's (THEIA_LOGGER: the supervisor's file for her), nil where she has no plugins and so
// no node of Theia's.
func (c *Car) Logger() *slog.Logger {
	if c.port == nil {
		return nil
	}
	return c.port.Logger()
}
