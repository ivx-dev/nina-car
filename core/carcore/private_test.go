package carcore

import (
	"context"
	"os"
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
