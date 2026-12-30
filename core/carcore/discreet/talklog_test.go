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
	`{"ev":"stop_done","t":11,"seq":12,"text":"Hold on, please.","why":"it cut her voice: the stop button by voice"}`,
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
	if l := ev["stop_done"]; l["text"] != "Hold on, please." || !strings.Contains(fmtAny(l["why"]), "no turn") ||
		!strings.Contains(fmtAny(l["why"]), "the stop button by voice") { // the kind's why and the event's, one key
		t.Fatalf("a bare stop done, without its words or why: %v", l)
	}
}

func fmtAny(v any) string { s, _ := v.(string); return s }

// In a car the same lines are there, every word of the conversation held, but not why or how much.
func TestTalkLogInACarHoldsTheWords(t *testing.T) {
	lines := talkLines(t, false)
	for _, l := range lines {
		b, _ := json.Marshal(l)
		for _, w := range []string{"Stop music", "helina", "babina", "turn that thing", "hear you ask", "Hold on"} {
			if strings.Contains(string(b), w) {
				t.Fatalf("%q of the conversation in a car's log: %s", w, b)
			}
		}
	}
	ev := byEv(lines)
	if l := ev["program_aside"]; l["text"] != Words("Stop music please.") || l["why"] == nil {
		t.Fatalf("an aside in a car: %v", l)
	}
	if l := ev["stop_done"]; l["text"] != Words("Hold on, please.") {
		t.Fatalf("a bare stop done in a car: %v", l)
	}
	if ev["voice_usage"]["total"] != float64(32380) || ev["tool"]["level"] != "WARN" {
		t.Fatalf("the counts or the refusal's level lost: %v %v", ev["voice_usage"], ev["tool"])
	}
}

// On a test unit every event of her dialogue is written as it is: a call of a tool of her own (no plugin's pack asked
// about it), what she was told to say (note_*, card). A sign-in's address, code or token is held all the same, at any
// depth, in her events' file and in her process's log (the owner's word on #37: "never keys, tokens or the sign-in").
func TestATestUnitHasTheWholeDialogueButNoSignIn(t *testing.T) {
	k := &Keeper{Talk: true}
	for _, c := range []struct{ line, want string }{
		{`{"ev":"tool","name":"web_question","args":{"question":"weather in Springfield"},"result":{"status":"done","text":"Sunny, 21 degrees."}}`,
			"weather in Springfield|Sunny, 21 degrees."},
		{`{"ev":"note_queued","level":"important","text":"Bob Sample rings"}`, "Bob Sample rings"},
		{`{"ev":"card","text":"Your drive home takes 20 minutes"}`, "Your drive home takes 20 minutes"},
	} {
		got := k.event(c.line)
		for _, w := range strings.Split(c.want, "|") {
			if !strings.Contains(got, w) {
				t.Errorf("%q held on a test unit: %s", w, got)
			}
		}
	}
	var buf bytes.Buffer
	tl := k.TalkLog()
	tl.To(slog.New(slog.NewJSONHandler(&buf, nil)))
	for _, l := range []string{
		`{"ev":"tool","name":"google_sign_in","args":{"act":"request"},"result":{"status":"done","text":"Open https://accounts.google.com/o/oauth2/v2/auth?client_id=CLIENT-WORD&code_challenge=CHALLENGE-WORD"}}`,
		`{"ev":"tool","name":"google_status","result":{"status":"done","items":[{"token":"ya29.a0AbC-123"},{"code":"4/0AQlEd8x"}]}}`,
		`{"ev":"heard","text":"my code is 4/0AQlEd8x"}`,
		`{"ev":"reply_done","said":"Your refresh_token is 1//0gREFRESH-WORD"}`,
	} {
		if _, err := tl.Write([]byte(l)); err != nil {
			t.Fatal(err)
		}
		if got := k.event(l); strings.Contains(got, "WORD") || strings.Contains(got, "ya29.") || strings.Contains(got, "4/0AQ") {
			t.Errorf("a sign-in's secret in her events' file: %s", got)
		}
	}
	if log := buf.String(); strings.Contains(log, "WORD") || strings.Contains(log, "ya29.") || strings.Contains(log, "4/0AQ") {
		t.Errorf("a sign-in's secret in her process's log:\n%s", log)
	}
	if !strings.Contains(buf.String(), "google_sign_in") {
		t.Errorf("the call itself is gone from her log:\n%s", buf.String())
	}
}

// Her voice's pauses are in her process's log, with their numbers, so that a gap in her voice tells its cause there: a
// voice over hers (barge_pause, barge_resume) or her words cut (cut); an underrun has none of these (the owner, 30 Dec).
// The words two of them carry (cut's said, late_barge's heard and kept) are held in a car as every word is; on a test
// unit (Talk) they are there.
func TestTalkLogHasHerPauses(t *testing.T) {
	for _, talk := range []bool{false, true} {
		var buf bytes.Buffer
		tl := (&Keeper{Talk: talk}).TalkLog()
		tl.To(slog.New(slog.NewJSONHandler(&buf, nil)))
		for _, l := range []string{
			`{"ev":"vad_start","t":1,"seq":34,"ref":46}`,
			`{"ev":"barge_pause","t":2,"seq":34,"ref":345}`,
			`{"ev":"barge_resume","t":3,"seq":34,"paused_ms":3221,"why":"timeout"}`,
			`{"ev":"cut","t":4,"heard_s":4.55,"written_s":12.99,"said":"private words of hers"}`,
			`{"ev":"late_barge","t":5,"seq":35,"heard":"private words of his","kept":"private words kept"}`,
		} {
			if _, err := tl.Write([]byte(l + "\n")); err != nil {
				t.Fatal(err)
			}
		}
		got := map[string]map[string]any{}
		for _, l := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
			var m map[string]any
			if err := json.Unmarshal([]byte(l), &m); err != nil {
				t.Fatalf("%q: %v", l, err)
			}
			got[m["ev"].(string)] = m
		}
		if _, has := got["vad_start"]; has {
			t.Error("vad_start is the endpointer's: in her events' file alone")
		}
		if p := got["barge_pause"]; p == nil || p["ref"] != float64(345) || p["why"] == nil {
			t.Errorf("barge_pause: %v", p)
		}
		if r := got["barge_resume"]; r == nil || r["paused_ms"] != float64(3221) {
			t.Errorf("barge_resume: %v", r)
		}
		if c := got["cut"]; c == nil || c["heard_s"] != 4.55 || c["written_s"] != 12.99 {
			t.Errorf("cut: %v", c)
		}
		if got["late_barge"] == nil {
			t.Error("late_barge is not in the log")
		}
		if words := strings.Contains(buf.String(), "private words"); words != talk {
			t.Errorf("Talk %v: the words in the log %v\n%s", talk, words, buf.String())
		}
	}
}
