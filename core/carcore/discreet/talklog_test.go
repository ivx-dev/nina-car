package discreet

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
)

// The car's morning of 29 Dec, as her dialogue wrote it (the words invented where they were a person's).
var talkMorning = []string{
	`{"ev":"oww_peak","t":1,"peak":0.1,"hit":false}`,
	`{"ev":"mic_level","t":2,"db":-40}`,
	`{"ev":"program_aside","t":3,"text":"Stop music please."}`,
	`{"ev":"aside","t":4,"since_spoke_s":12.5,"text":"helina"}`,
	`{"ev":"heard","t":5,"seq":10,"text":"babina","late":false}`,
	`{"ev":"turn","t":6,"turn":1,"text":"babina"}`,
	`{"ev":"tool","t":7,"name":"hvac_power","ms":32,"args":{"act":"request","evidence":"turn that thing on","on":true},` +
		`"result":{"status":"refused","gate":"rejected","text":"The person did not ask for this: their words were about something else."}}`,
	`{"ev":"reply_done","t":8,"said":"I didn't hear you ask for that.","audio":true}`,
	`{"ev":"voice_usage","t":9,"prompt":32233,"total":32380}`,
	`{"ev":"voice_closed","t":10,"err":"websocket: close 1008 (policy violation): Session closed due to client inactivity.","open_turns":0}`,
}

func talkLines(t *testing.T, talk bool) []map[string]any {
	t.Helper()
	var buf bytes.Buffer
	tl := (&Keeper{Talk: talk}).TalkLog()
	for _, l := range talkMorning[:1] { // no logger yet: nothing written, nothing fails
		if _, err := tl.Write([]byte(l + "\n")); err != nil {
			t.Fatal(err)
		}
	}
	tl.To(slog.New(slog.NewJSONHandler(&buf, nil)))
	for _, l := range talkMorning {
		if _, err := tl.Write([]byte(l + "\n")); err != nil {
			t.Fatal(err)
		}
	}
	var out []map[string]any
	for _, l := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("%q: %v", l, err)
		}
		out = append(out, m)
	}
	return out
}

func byEv(lines []map[string]any) map[string]map[string]any {
	out := map[string]map[string]any{}
	for _, l := range lines {
		out[l["ev"].(string)] = l
	}
	return out
}

// On a test unit (-log-values) her process's log has the dialogue: what was heard, what she said, each call with its
// values and result (a refusal with its reason, at WARN), the session's tokens and its closing with why, and every
// line she put aside, with why. The microphone's and the wake word's measurements stay out.
func TestTalkLogOnATestUnitHasTheDialogue(t *testing.T) {
	lines := talkLines(t, true)
	if len(lines) != len(talkMorning)-2 {
		t.Fatalf("%d lines, want %d: %v", len(lines), len(talkMorning)-2, lines)
	}
	ev := byEv(lines)
	if _, is := ev["oww_peak"]; is {
		t.Fatal("the wake word's scores in the log")
	}
	if l := ev["program_aside"]; l["text"] != "Stop music please." || !strings.Contains(l["why"].(string), "a program plays") {
		t.Fatalf("an aside without its words or why: %v", l)
	}
	if l := ev["aside"]; l["text"] != "helina" || !strings.Contains(l["why"].(string), "no window") {
		t.Fatalf("an aside without its words or why: %v", l)
	}
	if l := ev["heard"]; l["text"] != "babina" || l["msg"] != "dialogue" || l["level"] != "INFO" {
		t.Fatalf("what was heard: %v", l)
	}
	l := ev["tool"]
	if l["level"] != "WARN" || l["status"] != "refused" || !strings.Contains(l["reason"].(string), "did not ask for this") ||
		!strings.Contains(l["args"].(string), "turn that thing on") {
		t.Fatalf("the refused call: %v", l)
	}
	if ev["reply_done"]["said"] != "I didn't hear you ask for that." {
		t.Fatalf("what she said: %v", ev["reply_done"])
	}
	if ev["voice_usage"]["total"] != float64(32380) {
		t.Fatalf("the tokens: %v", ev["voice_usage"])
	}
	if l := ev["voice_closed"]; l["level"] != "WARN" || !strings.Contains(l["err"].(string), "inactivity") {
		t.Fatalf("the session's closing: %v", l)
	}
}

// In a car the same lines are there, every word of the conversation held, but not why or how much.
func TestTalkLogInACarHoldsTheWords(t *testing.T) {
	lines := talkLines(t, false)
	for _, l := range lines {
		b, _ := json.Marshal(l)
		for _, w := range []string{"Stop music", "helina", "babina", "turn that thing", "hear you ask"} {
			if strings.Contains(string(b), w) {
				t.Fatalf("%q of the conversation in a car's log: %s", w, b)
			}
		}
	}
	ev := byEv(lines)
	if l := ev["program_aside"]; l["text"] != Words("Stop music please.") || l["why"] == nil {
		t.Fatalf("an aside in a car: %v", l)
	}
	if ev["voice_usage"]["total"] != float64(32380) || ev["tool"]["level"] != "WARN" {
		t.Fatalf("the counts or the refusal's level lost: %v %v", ev["voice_usage"], ev["tool"])
	}
}
