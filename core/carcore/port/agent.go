package port

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"google.golang.org/protobuf/proto"

	theia "github.com/perotheia/theia/go"

	"github.com/metis-lang-dev/metis-runtime/pkg/ontolink"

	"github.com/nina-ai-dev/nina-core/core"

	ivx "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs/system/ivx_plugin"
)

// The ledger's addresses (ivx manifests/addresses.yaml): a role's type, and a plugin's id as the instance.
const (
	pluginType = 0xd0495301
	ninaType   = 0xd0495305
	maxID      = 65535
)

// Config is what her node needs of her.
type Config struct {
	// LogValues: her log's line of a tool's call writes what was asked, but for places and secrets (held). For a test
	// unit alone, whose data are invented (the emulator: meta-ivx-emu gives -log-values); false (the Pi, any car): every
	// value is held (revisor's ruling, 28 December 2026, bugs.md #14).
	LogValues bool
	Plugins   []string   // the folders of installed plugins, the image's first
	Core      *core.Core // whose director is asked, and which runs a plugin's rules
	// Say has her say something aloud once, when the moment is free
	Say func(key, text string)
	// Know puts one line in her context, silently; a new one of the same key takes its place, "" takes it away
	Know func(key, line string)
	// Added gives her voice the tools of a plugin that was installed while she runs
	Added func([]VoiceTool) error
	// Sounds: a plugin of hers makes sound now, or none does any more (Pack.Sounds)
	Sounds func(on bool)
	Log    func(kind string, data map[string]any)
}

// VoiceTool is a plugin's tool as her voice has it.
type VoiceTool struct {
	Name, Description string
	Parameters        map[string]any
	Read              bool // it asks for nothing: no deed (her dialogue gate judges its addressee alone)
	Call              func(ctx context.Context, args map[string]any) (status, text string)
}

// Agent is NinaAgent: her node, and the plugins it knows.
type Agent struct {
	cfg   Config
	proc  *theia.Process
	node  *theia.Node
	calls *slog.Logger // each call of a plugin's tool: Theia's logger of her node (a test's own)
	callN atomic.Uint64
	ask   func(ctx context.Context, req, rep proto.Message) error // a test's node in place of the wire

	mu      sync.Mutex
	plugins map[uint32]*plugin
	served  map[uint32]*served // her own cards' nodes, in this process: no plugins to her
	byTool  map[string]*plugin
	order   []uint32
	loud    map[string]bool   // the plugins that sound
	claimed map[uint32]string // each id's last attach as her log has it: the same one again is no new row
	late    map[uint32]int    // ids whose address came before they were known: lateSeen looks for each (under mu)
	work    chan func()       // loading and taking away, one after the other, outside the node's handlers
}

// plugin is one of the record. Its tools stay hers while its process is away: a restart changes nothing she was told.
type plugin struct {
	a    *Agent
	inst Installed
	pack *Pack

	// under Agent.mu
	up   bool   // its address is bound
	cur  string // the start that attached here, "" none
	next string // one that attached while the one before was not yet seen to go
	live *life  // while its rules are loaded: it can be used
	// refused: why its rules were not taken at the last load ("" taken, or not tried): it runs, and she cannot use it
	refused string
	// decided: the start whose load has ended, taken or refused ("" none yet): its Attach is answered by it
	decided string
}

// New reads what is installed and makes her node. Run starts it.
func New(cfg Config) *Agent {
	a := &Agent{cfg: cfg, plugins: map[uint32]*plugin{}, served: map[uint32]*served{}, byTool: map[string]*plugin{}, loud: map[string]bool{}, work: make(chan func(), 256)}
	if a.cfg.Log == nil {
		a.cfg.Log = func(string, map[string]any) {}
	}
	found, why := ReadRecord(cfg.Plugins)
	for _, w := range why {
		a.log("refused", map[string]any{"why": w})
	}
	for _, i := range found {
		if _, err := a.know(i); err != nil {
			a.log("refused", map[string]any{"plugin": i.Name, "why": err.Error()})
		}
	}
	a.proc = theia.NewProcess("nina_car_core")
	a.node = a.proc.Node("nina_agent", theia.Addr{Type: ninaType})
	a.calls = a.node.Log()
	theia.OnCall(a.node, a.attach)
	theia.OnCast(a.node, a.changed)
	a.node.OnInit(func() error {
		// in a second stack on one host every instance is moved by the same number: her own is 0 as declared
		at := a.node.Addr().Instance
		return a.node.WatchAddrs(pluginType, at+1, at+maxID, a.seen)
	})
	return a
}

func (a *Agent) log(kind string, d map[string]any) { a.cfg.Log("plugin_"+kind, d) }

// Title: the title of the installed plugin whose rules have this name, as a person reads it ("" none such).
func (a *Agent) Title(rules string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, p := range a.plugins {
		if p.inst.Rules() == rules {
			return p.inst.Title
		}
	}
	return ""
}

// know takes a plugin of the record: its pack is read, its tools are hers. One she knows already is read anew.
func (a *Agent) know(i Installed) (*plugin, error) {
	pack, err := ReadPack(filepath.Join(i.Dir, "nina"))
	if err != nil {
		return nil, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, t := range pack.Tools {
		if o := a.byTool[t.Name]; o != nil && o.inst.ID != i.ID {
			return nil, fmt.Errorf("its tool %s is %s's", t.Name, o.inst.Name)
		}
	}
	p := a.plugins[i.ID]
	if p == nil {
		p = &plugin{a: a}
		a.plugins[i.ID], a.order = p, append(a.order, i.ID)
	}
	for n, o := range a.byTool { // an update may have fewer
		if o == p {
			delete(a.byTool, n)
		}
	}
	p.inst, p.pack = i, pack
	for _, t := range pack.Tools {
		a.byTool[t.Name] = p
	}
	return p, nil
}

// Prompt is what her system prompt says of the plugins, from each one's prompt.md on this device's disk: of all that are
// installed, by id, whether their processes run or not. "" when there is none.
func (a *Agent) Prompt() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.plugins) == 0 {
		return ""
	}
	parts := []string{"# What is plugged in\n\nThese are installed in the car. One of them may not be running at the moment: its tools say so then."}
	for _, id := range slices.Sorted(maps.Keys(a.plugins)) {
		parts = append(parts, a.plugins[id].pack.Prompt)
	}
	return strings.Join(parts, "\n\n")
}

// Run serves her node until ctx ends. An error carries the exit code the supervisor should see (ExitCode).
func (a *Agent) Run(ctx context.Context) error {
	stop := context.AfterFunc(ctx, a.proc.Stop)
	defer stop()
	worker := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case f := <-a.work:
				f()
			case <-worker:
				return
			}
		}
	}()
	code := a.proc.Run()
	close(worker)
	<-done
	a.mu.Lock()
	var left []*life
	for _, p := range a.plugins {
		if p.live != nil {
			left = append(left, p.live)
			p.live = nil
		}
	}
	a.mu.Unlock()
	for _, l := range left {
		l.end()
	}
	if code != 0 && ctx.Err() == nil {
		return exitError(code)
	}
	return nil
}

type exitError int

func (e exitError) Error() string {
	if int(e) == theia.ExitAddressTaken {
		return "her port to the plugins: its address is taken by another process"
	}
	return "her port to the plugins ended (the reason is in its log)"
}

// ExitCode is the code her process should end with for err: Theia's own when her port ended, else 1.
func ExitCode(err error) int {
	var e exitError
	if errors.As(err, &e) {
		return int(e)
	}
	return 1
}

// attach: a plugin's node says it is there. She answers at once and works after it: she never calls a plugin from
// here, or both could wait for each other. What it says is a claim; the folder is the record's, never the peer's.
func (a *Agent) attach(m *ivx.PluginAttach) (*ivx.PluginAttached, error) {
	reason, why, say, unread := a.judge(m)
	answer := reason.String()
	if reason == ivx.PluginReason_PluginReason_PLUGIN_OK {
		// Its rules are loaded after this answer is begun, by her worker, and her core may refuse them: a plugin told
		// "yes" that she cannot use would stand as ready on the Plugins card. So the load is waited for, for a moment,
		// and A YES THAT IS NOT KNOWN IS NOT SAID (ivx-controller, s-9421bfa0): not decided in that time, she gives no
		// answer, and the node asks again after a second (ivx-hmi plugins/common/Attach.cc).
		switch refused, known := a.loaded(m.Plugin, m.Start); {
		case !known:
			answer, why = "none yet", strings.TrimSpace("the load of this start is not decided yet "+why)
		case refused != "":
			reason, why, say = ivx.PluginReason_PluginReason_PLUGIN_REFUSED, refused, sayFault
			answer = reason.String()
		}
	}
	// A plugin she refuses says Attach again every 5 s for good (ivx-hmi common/Attach.cc): the same claim with the
	// same answer is one row in her log, not one every 5 s (revisor, s-9421bfa0 step 4, finding 10c).
	claim := strings.Join([]string{m.Name, m.Start, m.Version, m.Model, answer, why}, "\x00")
	a.mu.Lock()
	again := a.claimed[m.Plugin] == claim
	if a.claimed == nil {
		a.claimed = map[uint32]string{}
	}
	a.claimed[m.Plugin] = claim
	a.mu.Unlock()
	if !again {
		a.log("attach", map[string]any{"plugin": m.Name, "id": m.Plugin, "start": m.Start, "version": m.Version,
			"model": m.Model, "reason": answer, "why": why, "said": said(say)})
		if unread { // one kind, one way: every refusal of a pack has this row with the long form, as a refused load has
			a.log("refused", map[string]any{"plugin": m.Name, "why": why})
		}
	}
	if answer == "none yet" {
		return nil, errNotYet
	}
	return &ivx.PluginAttached{Reason: reason, Why: said(say)}, nil
}

// errNotYet: no answer to an Attach whose load is not decided: her node sends none for an error.
var errNotYet = errors.New("her load of this plugin is not decided yet: no answer, it asks again")

// sayFault: her sentence for a pack she cannot use, whatever is wrong with it. The card speaks to a person in a car:
// it never carries a file's or a rule's words (ivx-controller, s-9421bfa0). What is wrong is in her log (plugin_refused),
// where the one who can mend it reads.
const sayFault = "Nina cannot use it: its part for her has a fault. It has to be installed again."

// loadWait: how long an Attach's answer waits for the load of the process that attaches. A plugin's node waits 500 ms
// for her answer (ivx-hmi plugins/common/Attach.cc) and asks again after it; a load is some tens of milliseconds.
var loadWait = 300 * time.Millisecond

// loaded: whether her core took the rules of the process that attaches: why not ("" when it took them), and whether
// that is known within loadWait. Nothing of a plugin is asked meanwhile (her load reads files and her own director), so
// neither waits for the other. Waited for only when the load is on its way: asked for by this Attach or one before it,
// or about to be by lateSeen; one that waits for an address her node has not yet been told of cannot come while this
// answer is out, and is not known at once.
func (a *Agent) loaded(id uint32, start string) (refused string, known bool) {
	for end := time.Now().Add(loadWait); ; time.Sleep(2 * time.Millisecond) {
		a.mu.Lock()
		p := a.plugins[id]
		if p == nil {
			a.mu.Unlock()
			return "", false
		}
		decided, refused, coming := p.decided == start, p.refused, p.cur == start || (p.next == start && a.late[id] > 0)
		a.mu.Unlock()
		switch {
		case decided:
			return refused, true
		case !coming || !time.Now().Before(end):
			return "", false
		}
	}
}

// said: one sentence for a person, as the answer's `why` holds it (PluginAttached.why, 159 bytes): cut at a whole
// character, and no byte in it that is no text (the message would not be sent).
func said(s string) string {
	const most = 159
	s = strings.ToValidUTF8(s, "?")
	if len(s) <= most {
		return s
	}
	n := most - len("…")
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "…"
}

// judge: her answer to an Attach, why as her log says it, the sentence for a person that the answer carries when it
// is a no ("" with a yes), and whether the no is that its pack could not be read.
func (a *Agent) judge(m *ivx.PluginAttach) (ivx.PluginReason, string, string, bool) {
	a.mu.Lock()
	own := a.served[m.Plugin]
	a.mu.Unlock()
	if own != nil { // whoever says so is not that node: hers says Attach to IVI Core only
		return ivx.PluginReason_PluginReason_PLUGIN_NO_SUCH, "the id is her own card's, " + own.Name,
			"This number belongs to a card that Nina shows herself, " + own.Name + ".", false
	}
	found, why := ReadRecord(a.cfg.Plugins) // read anew: it may have been installed or updated while she runs
	var inst *Installed
	for i := range found {
		if found[i].ID == m.Plugin {
			inst = &found[i]
		}
	}
	if inst == nil || m.Start == "" {
		say := "No plugin with this number is installed for Nina."
		if inst != nil {
			say = "Its process did not say which start of it this is."
		}
		return ivx.PluginReason_PluginReason_PLUGIN_NO_SUCH, strings.Join(append([]string{"no plugin of this id is installed for her"}, why...), "; "), say, false
	}
	if inst.Name != m.Name {
		return ivx.PluginReason_PluginReason_PLUGIN_NO_SUCH, fmt.Sprintf("the id is %s's", inst.Name),
			"This number is installed as another plugin, " + inst.Title + ".", false
	}
	a.mu.Lock()
	p := a.plugins[inst.ID]
	a.mu.Unlock()
	isNew := p == nil
	p, err := a.know(*inst)
	if err != nil {
		say := sayFault
		if newer := (NewerForm{}); errors.As(err, &newer) { // the one fault of a pack a person can act on
			say = "Nina cannot read its part for her: " + newer.Error() + "."
		}
		return ivx.PluginReason_PluginReason_PLUGIN_REFUSED, err.Error(), say, true
	}
	bare := ""
	switch {
	case m.Model == p.pack.Bound: // its messages and their sizes are the installed ones
	case m.Model == p.pack.Model && p.pack.Form < 2:
		// its messages are; of their sizes its build says nothing (finding 10b). A pack of the form before the line:
		// taken, and said. From form 2 on the node says the word that covers them, or does not attach.
		bare = "its model's word does not cover bounds.options: a node built with other sizes would attach too"
	default:
		return ivx.PluginReason_PluginReason_PLUGIN_OTHER_MODEL, "installed: " + p.pack.Bound + " (messages alone: " + p.pack.Model + ")",
			"Its process speaks other messages than its installed files say. It has to be built and installed again.", false
	}
	if isNew && a.cfg.Added != nil {
		tools := a.toolsOf(p)
		a.do(func() {
			if err := a.cfg.Added(tools); err != nil {
				a.log("tools", map[string]any{"plugin": inst.Name, "error": err.Error()})
			}
		})
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	switch {
	case p.up && p.cur == m.Start: // the same process again: nothing of it was lost
	case p.up && p.cur == "":
		p.cur = m.Start
		a.load(p)
	default: // its address, or the end of the one before it, is seen in a moment
		p.next = m.Start
	}
	return ivx.PluginReason_PluginReason_PLUGIN_OK, bare, "", false
}

// seen: a plugin's address came or went. An address of an installed plugin that brings nothing for her (no nina/: the
// videos, the map) is passed over: it is not unknown, and no attach of it is to come. One that belongs to no plugin of
// the record is said, and looked at again for a moment, for a plugin installed while she runs.
func (a *Agent) seen(at theia.Addr, up bool) {
	id := at.Instance - a.node.Addr().Instance
	a.mu.Lock()
	if a.served[id] != nil { // her own card's node: she does not attach to herself
		a.mu.Unlock()
		return
	}
	if p := a.plugins[id]; p != nil {
		a.addr(p, up)
		a.mu.Unlock()
		return
	}
	a.mu.Unlock()
	if !up || NothingForHer(a.cfg.Plugins, id) != "" { // the record is read outside mu: attach reads it too
		return
	}
	a.mu.Lock()
	if a.late == nil {
		a.late = map[uint32]int{}
	}
	a.late[id]++ // told when it attaches: then the record is read again
	a.mu.Unlock()
	a.log("unknown", map[string]any{"id": at.Instance, "why": "a node is there that the record does not have"})
	go a.lateSeen(at)
}

// lateSeen: the address of a plugin that is installed while she runs is there before it attaches. Its attach waits for
// the address to be seen (next), so it is seen again once the plugin is known.
func (a *Agent) lateSeen(at theia.Addr) {
	id := at.Instance - a.node.Addr().Instance
	defer func() { a.mu.Lock(); a.late[id]--; a.mu.Unlock() }()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(lateLook) {
		a.mu.Lock()
		if p := a.plugins[id]; p != nil {
			a.addr(p, true)
			a.mu.Unlock()
			return
		}
		a.mu.Unlock()
	}
}

// lateLook: how often lateSeen looks whether the plugin is known by now. Shorter than an Attach's answer waits for
// the load (loadWait), so that the load it brings is seen by that answer.
const lateLook = 20 * time.Millisecond

// addr, with mu held.
func (a *Agent) addr(p *plugin, up bool) {
	if p.up == up {
		return
	}
	p.up = up
	if !up {
		p.cur = ""
		a.unload(p)
		return
	}
	if p.next != "" {
		p.cur, p.next = p.next, ""
		a.load(p)
	}
}

// do runs f after what was asked before it. It never waits: a full queue means loading hangs, and that is said.
func (a *Agent) do(f func()) {
	select {
	case a.work <- f:
	default:
		a.log("busy", map[string]any{"why": "loading does not get on: dropped"})
	}
}

// load has a plugin's rules loaded, and makes it usable, with mu held.
func (a *Agent) load(p *plugin) {
	inst, pack, start := p.inst, p.pack, p.cur
	a.do(func() {
		l := newLife(a, inst, pack, start)
		var sum []byte
		var err error
		if pack.Rules { // one that only reads has none: nothing to load, its tools are hers as they are
			sum, err = os.ReadFile(filepath.Join(inst.Dir, "nina", "rules", "build", "sha256"))
		}
		if err == nil && pack.Rules {
			rules := filepath.Join(inst.Dir, "nina", "rules")
			err = a.cfg.Core.LoadPackage(core.PluginPackage{Plugin: inst.Name, Carry: l.carry, Read: l.read,
				Pkg: ontolink.Package{Name: inst.Rules(), Dir: filepath.Join(rules, "build"), Image: filepath.Join(rules, "build", "image"),
					SHA256: strings.TrimSpace(string(sum))}})
		}
		if err == nil && pack.Rules && pack.Things != nil { // what each of its things is: a type its port has, by her link's own check
			if err = a.cfg.Core.PackageThing(inst.Name, "", pack.Things.Kind); err != nil {
				a.cfg.Core.UnloadPackage(inst.Name)
				err = fmt.Errorf("nina/tools.yaml: things: kind: %w", err)
			}
		}
		for _, class := range pack.About { // what a plugin that only reads says it is about is a class of hers
			if known, asked := a.cfg.Core.KnownClass(class); err == nil && asked && !known { // no director: nobody reads it either
				err = fmt.Errorf("nina/tools.yaml: about: %s is no class of hers", class)
			}
		}
		for _, class := range pack.Keeps() { // each class its state speaks of is one its rules begin or end
			if err == nil {
				if err = a.cfg.Core.PackageGoing(inst.Name, class, false); err != nil {
					a.cfg.Core.UnloadPackage(inst.Name)
				}
			}
		}
		if err != nil {
			a.log("refused", map[string]any{"plugin": inst.Name, "why": err.Error()})
			a.mu.Lock()
			p.refused, p.decided = err.Error(), start
			a.mu.Unlock()
			l.end()
			return
		}
		a.mu.Lock()
		p.live, p.refused, p.decided = l, "", start
		a.mu.Unlock()
		go l.follow()
		a.log("loaded", map[string]any{"plugin": inst.Name, "version": inst.Version, "start": start, "form": pack.Form, "late": pack.Late})
	})
}

// sounds: this plugin makes sound, or not. She is told when the first begins and when the last ends.
func (a *Agent) sounds(name string, on bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	before := len(a.loud) > 0
	if on {
		a.loud[name] = true
	} else {
		delete(a.loud, name)
	}
	if now := len(a.loud) > 0; now != before && a.cfg.Sounds != nil {
		a.do(func() { a.cfg.Sounds(now) })
	}
}

// unload takes a plugin's rules away: its open deeds end as not known. With mu held; from now on its tools refuse.
func (a *Agent) unload(p *plugin) {
	if l := p.live; l != nil {
		l.end() // at once: a call that is out ends now
		p.live = nil
	}
	name, title := p.inst.Name, p.inst.Title
	a.do(func() {
		a.mu.Lock()
		l := p.live // one whose loading was under way when its address went
		p.live = nil
		a.mu.Unlock()
		if l != nil {
			l.end()
		}
		if a.cfg.Know != nil {
			a.cfg.Know("plugin "+name, title+": not running")
		}
		a.sounds(name, false)
		if err := a.cfg.Core.UnloadPackage(name); err != nil { // one that brought no rules: none to take away, and no fault
			a.log("unloaded", map[string]any{"plugin": name, "error": err.Error()})
			return
		}
		a.log("unloaded", map[string]any{"plugin": name})
	})
}

// changed: "my state changed". What it is now is asked.
func (a *Agent) changed(m *ivx.PluginChanged) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if p := a.plugins[m.Plugin]; p != nil && p.live != nil && p.live.start == m.GetStamp().GetStart() {
		p.live.look()
	}
}

// Tools are the tools of every installed plugin, running or not.
func (a *Agent) Tools() (out []VoiceTool) {
	a.mu.Lock()
	order := append([]uint32{}, a.order...)
	a.mu.Unlock()
	for _, id := range order {
		out = append(out, a.toolsOf(a.plugins[id])...)
	}
	return out
}

func (a *Agent) toolsOf(p *plugin) (out []VoiceTool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, t := range p.pack.Tools {
		name := t.Name
		out = append(out, VoiceTool{Name: name, Description: t.Description, Parameters: p.pack.Schema(t), Read: t.Read,
			Call: func(ctx context.Context, args map[string]any) (string, string) { return a.Call(ctx, name, args) }})
	}
	return out
}

// Logger: her node's, Theia's logger (THEIA_LOGGER), for what else of this process is written down.
func (a *Agent) Logger() *slog.Logger { return a.calls }

// Call is her voice's call of a plugin's tool. Each is one line of her node's log, through Theia's logger (the owner,
// 28 December 2026: every process logs through Theia's log service; bugs.md #14).
func (a *Agent) Call(ctx context.Context, tool string, args map[string]any) (status, text string) {
	id, began, plugin := a.callN.Add(1), time.Now(), ""
	defer func() { a.logCall(id, plugin, tool, args, status, time.Since(began)) }()
	status, text, plugin = a.call(ctx, tool, args)
	return status, text
}

// logCall: the call's line. What was asked is named, never its values: a place, a person, a number she was told are
// the person's (held); her answer's words are not written either, only how it ended.
func (a *Agent) logCall(id uint64, plugin, tool string, args map[string]any, status string, took time.Duration) {
	if a.calls == nil {
		return
	}
	names := make([]string, 0, len(args))
	for k := range args {
		names = append(names, k)
	}
	sort.Strings(names)
	level := slog.LevelInfo
	if status != "ok" && status != "sent" {
		level = slog.LevelWarn
	}
	values := any("[held]")
	if a.cfg.LogValues {
		values = shown(args)
	}
	a.calls.Log(context.Background(), level, "tool call", "call", id, "plugin", plugin, "tool", tool,
		"args", strings.Join(names, ","), "values", values, "status", status, "ms", took.Milliseconds())
}

// heldField: a field whose value is a place, a secret or an account's address, held even where values are written.
var heldField = regexp.MustCompile(`(?i)address|location|latitude|longitude|^lat$|^lon$|^lng$|coord|destination|route|place|street|city|` +
	`postcode|zip|where|password|passphrase|secret|token|key|pin$|otp|code$|credential|cookie|e?mail|account|login|username`)

// shown: what was asked, as written to her log where values are: places and secrets held, at any depth; JSON.
func shown(args map[string]any) string {
	var hold func(name string, v any) any
	hold = func(name string, v any) any {
		if name != "" && heldField.MatchString(name) {
			return "[held]"
		}
		switch x := v.(type) {
		case map[string]any:
			out := make(map[string]any, len(x))
			for k, e := range x {
				out[k] = hold(k, e)
			}
			return out
		case []any:
			out := make([]any, len(x))
			for i, e := range x {
				out[i] = hold("", e)
			}
			return out
		case string:
			if utf8.RuneCountInString(x) > 200 {
				return string([]rune(x)[:200]) + "…"
			}
		}
		return v
	}
	b, err := json.Marshal(hold("", args))
	if err != nil {
		return "[held]"
	}
	return string(b)
}

func (a *Agent) call(ctx context.Context, tool string, args map[string]any) (status, text, plugin string) {
	a.mu.Lock()
	p := a.byTool[tool]
	var l *life
	refused := ""
	if p != nil {
		l, refused = p.live, p.refused
	}
	a.mu.Unlock()
	if p == nil {
		return "refused", fmt.Sprintf("Not done: there is no %s any more. Say so.", tool), ""
	}
	switch {
	case l == nil && refused != "": // it runs, and her part of it was not taken: the words for one that is away would be false
		return "refused", fmt.Sprintf("Not done: %s is installed and running, but its part for you was not taken when it was loaded (%s). "+
			"It will not come right by itself: it has to be installed again. Say so; do not try another way.", p.inst.Title, refused), p.inst.Name
	case l == nil:
		return "refused", fmt.Sprintf("Not done: %s is not running at the moment; it may come back by itself, but do not promise it. Say so; do not try another way.", p.inst.Title), p.inst.Name
	}
	status, text = l.call(ctx, l.pack.byName[tool], args)
	return status, text, p.inst.Name
}
