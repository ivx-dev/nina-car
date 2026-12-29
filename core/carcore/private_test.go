package carcore

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The car's own log and events' file hold a plugin's values, by the types of the plugins that are installed: the rows
// her core and her dialogue write of a call (port's TestNoPrivateValueReachesALog has every way a call can go).
func TestTheCarsLogAndEventsHoldAPluginsValues(t *testing.T) {
	home := carHome(t, "http://127.0.0.1:1", "")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	car, err := Open(ctx, Options{Home: home, Grpc: "unix:" + socket(t), Plugins: []string{installed(t, "The radio.")}})
	if err != nil {
		t.Fatal(err)
	}
	defer car.Log.Close()
	heard, done := car.D.Ev.Subscribe()
	defer done()
	const who = "Ann Example +1-555-0101"
	answer := `{"phase":"RADIO_STOPPED","name":"` + who + `"}`
	if _, err := car.Log.Append(1, "ontology", "package-call", "", "", map[string]any{"plugin": "web_radio", "verb": "RADIO_PLAY",
		"frame": map[string]any{"station": who}, "status": "sent"}, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := car.Log.Append(1, "ontology", "package-carry", "", "", map[string]any{"plugin": "web_radio", "status": "sent", "text": answer}, 1); err != nil {
		t.Fatal(err)
	}
	car.D.Log("tool", map[string]any{"name": "radio_play", "args": map[string]any{"station": who}, "result": map[string]any{"status": "ok", "text": answer}, "ms": 4})
	if e := <-heard; e["args"].(map[string]any)["station"] != who { // CONTROL: whoever follows her events has them
		t.Errorf("a follower was told %v", e)
	}
	file, err := os.ReadFile(EventsPath(home))
	if err != nil {
		t.Fatal(err)
	}
	car.Log.Close()
	// the files themselves, not only what a SELECT finds: a value written and then replaced may stay in a page
	for _, f := range []string{"log.db", "log.db-wal"} {
		b, err := os.ReadFile(filepath.Join(home, ".local", "share", "nina-car", f))
		if err != nil && (f == "log.db" || !os.IsNotExist(err)) {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "Ann Example") || strings.Contains(string(b), "555-0101") {
			t.Errorf("the bytes of %s hold the name or the number", f)
		}
	}
	for where, all := range map[string]string{
		"her log":          strings.Join(append(rows(t, home, "ontology", "package-call"), rows(t, home, "ontology", "package-carry")...), "\n"),
		"her events' file": string(file),
	} {
		if strings.Contains(all, "Ann") || strings.Contains(all, "0101") {
			t.Errorf("%s has the name or the number:\n%s", where, all)
		}
		for _, useful := range []string{`"station":"[held 23]"`, `\"phase\":\"RADIO_STOPPED\"`, `\"name\":\"[held 23]\"`} {
			if !strings.Contains(all, useful) {
				t.Errorf("%s has no %s:\n%s", where, useful, all)
			}
		}
	}
}

// What was said is in her events' file by its length alone: the name to be called is in the person's words, the number
// a plugin gave in hers. CONTROL: a test unit (-log-values) has the whole dialogue, what she was told to say too (#37),
// but a sign-in's address held.
func TestTheCarsEventsHoldWhatWasSaid(t *testing.T) {
	for _, unit := range []bool{false, true} {
		home := carHome(t, "http://127.0.0.1:1", "")
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		car, err := Open(ctx, Options{Home: home, Grpc: "unix:" + socket(t), Plugins: []string{installed(t, "The radio.")}, LogValues: unit})
		if err != nil {
			t.Fatal(err)
		}
		defer car.Log.Close()
		const who = "Ann Example +1-555-0101"
		for ev, f := range map[string]map[string]any{
			"heard":        {"seq": 1, "text": "Call " + who, "late": false},
			"turn":         {"turn": 1, "text": "Call " + who, "context": "(the person heard only: " + who + ")"},
			"reply_done":   {"said": "I am calling " + who, "total_s": 1.5},
			"ears_refusal": {"text": who},
			"not_yet_made": {"a_new_name": who, "list": []string{who}}, // an event of a later dialogue
			"mind_error":   {"err": "dial tcp: no route to host"},
			"note_queued":  {"level": "important", "text": "Bob Sample rings"},
			"card":         {"text": "Sign in at https://accounts.google.com/o/oauth2/v2/auth?client_id=CLIENT-WORD"},
		} {
			car.D.Log(ev, f)
		}
		b, err := os.ReadFile(EventsPath(home))
		if err != nil {
			t.Fatal(err)
		}
		file := string(b)
		if n := strings.Count(file, "Ann Example"); (n == 0) == unit {
			t.Errorf("a test unit %v: the name is written %d times:\n%s", unit, n, file)
		}
		if strings.Contains(file, "Bob Sample") != unit {
			t.Errorf("a test unit %v: a note's words written %v:\n%s", unit, !unit, file)
		}
		if strings.Contains(file, "CLIENT-WORD") || strings.Contains(file, "accounts.google.com") {
			t.Errorf("a test unit %v: the sign-in's address is written:\n%s", unit, file)
		}
		if !strings.Contains(file, "dial tcp: no route to host") || !strings.Contains(file, `"level":"important"`) {
			t.Errorf("a test unit %v: what finds a fault is gone:\n%s", unit, file)
		}
		if !unit && !strings.Contains(file, `"said":"[held 36]"`) {
			t.Errorf("how long her answer was is gone:\n%s", file)
		}
	}
}

// Her dialogue is in her process's log (Theia's, nina-core.log; #37): on a test unit with its words, what she put
// aside with why; in a car every word held. CONTROL: without the dialogue's writer nothing of it is there.
func TestTheCarsProcessLogHasHerDialogue(t *testing.T) {
	for _, unit := range []bool{false, true} {
		path := filepath.Join(t.TempDir(), "nina-core.log")
		t.Setenv("THEIA_LOGGER", "file:"+path)
		home := carHome(t, "http://127.0.0.1:1", "")
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		car, err := Open(ctx, Options{Home: home, Grpc: "unix:" + socket(t), Plugins: []string{installed(t, "The radio.")}, LogValues: unit})
		if err != nil {
			t.Fatal(err)
		}
		defer car.Log.Close()
		car.D.Log("heard", map[string]any{"seq": 1, "text": "Nina, play the radio", "late": false})
		car.D.Log("program_aside", map[string]any{"text": "Stop music please."})
		car.D.Log("voice_usage", map[string]any{"prompt": 32233, "total": 32380})
		car.D.Log("oww_peak", map[string]any{"peak": 0.1})
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		log := string(b)
		for _, want := range []string{"ev=heard", "ev=program_aside", `why="a program plays: no name and no window"`, "total=32380"} {
			if !strings.Contains(log, want) {
				t.Errorf("a test unit %v: %s is not in her log:\n%s", unit, want, log)
			}
		}
		if strings.Contains(log, "oww_peak") {
			t.Errorf("the wake word's scores in her log:\n%s", log)
		}
		if words := strings.Contains(log, "play the radio") && strings.Contains(log, "Stop music please."); words != unit {
			t.Errorf("a test unit %v: the conversation's words written %v:\n%s", unit, words, log)
		}
	}
}
