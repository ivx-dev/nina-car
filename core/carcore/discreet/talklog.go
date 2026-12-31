package discreet

import (
	"context"
	"encoding/json"
	"log/slog"
	"sort"
	"strings"
	"sync/atomic"
)

// talkKinds: her dialogue's events that her process's log has (Theia's, nina-core.log), each with why, for those that
// put the person's words aside, what decided it. The rest of her events (the microphone's levels, the wake word's
// scores, the endpointer's) stay in her events' file alone. #37 (the owner, 2026-12-29: "I don't see any logging about
// our dialogue ... for debugging, not seeing what happening in her chat, in the logs, is just nonsense").
var talkKinds = map[string]string{
	// what was heard and what she said
	"heard": "", "turn": "", "reply_done": "", "delivered": "", "tool": "", "mind_tool": "", "mind_tool_quiet": "",
	"stop_word_turn": "", "program_stop": "", "barge_in": "", "mind_interrupted": "", "reply_stalled": "",
	// her voice stopped, and why: a voice over hers paused her (barge_pause: ref, the echo reference's level), she went
	// on (barge_resume: paused_ms, why) or was cut (cut: heard_s of written_s). The owner, 30 Dec 2026: "hard to
	// distinguish where it's underrun on the sound output or it's just my barge in"; on the Pi that morning the 3-4 s
	// gaps were her own echo pausing her (barge_pause, then barge_resume after 3.2 s, why timeout), seen only in her
	// events' file
	"barge_pause": "a voice over hers: she paused", "barge_resume": "", "barge_onset_ignored": "", "barge_hold": "",
	"late_barge": "", "program_barge_onset": "", "cut": "",
	"levels": "her microphone's levels: the board's while its array holds, else the shipped",
	// her attention
	"wake": "", "sleep": "", "program": "", "program_sleep": "", "program_listen": "", "program_listen_over": "",
	// what she put aside, and why
	"aside":             "awake, but no name and no window: the follow-up was over",
	"program_aside":     "a program plays: no name and no window",
	"asleep_ignored":    "asleep: her name was not in the words",
	"asleep_local":      "asleep: voice without her name, not sent to be transcribed",
	"program_busy":      "a program plays and she was replying: no name",
	"busy":              "she was replying: not taken",
	"echo":              "her own voice heard back",
	"stop_word_echo":    "a stop word in her own voice",
	"stop_word_idle":    "a stop word with nothing to stop",
	"stop_word_weak":    "a stop word no louder than her own echo: the words decide",
	"stop_done":         "a bare stop that cut her: done, no turn",
	"floor_refused":     "the floor was not hers",
	"voice_leftover":    "words of a closed turn",
	"busy_queued":       "",
	"stop_word":         "",
	"voice_context":     "",
	"mind_fallback":     "",
	"voice_unreachable": "",
	// her live sessions: open, closed and why, resumed, tokens, limits, the services' errors
	"voice_connected": "", "voice_closed": "", "voice_session_closed": "", "voice_turn_closed": "", "voice_usage": "",
	"voice_go_away": "", "voice_resume_failed": "", "voice_timeout_reset": "", "voice_warm_failed": "", "mind_usage": "",
	"mind_error": "", "mind_closed": "", "mind_closed_asleep": "", "ears_connected": "", "ears_closed": "",
	"ears_session_closed": "", "ears_go_away": "", "ears_error": "", "ears_continued": "", "stops_error": "",
}

// TalkLog writes her dialogue's events (one JSON object a line, as her events' file takes them) to her process's
// log, held as that file holds them (Keeper: the conversation's words only on a test unit, -log-values; in a car
// they stay held). Never a key, a token or the sign-in: her dialogue's events have none, and what a plugin gave is
// held as in her events' file. Until To gives it a logger, it writes nothing.
type TalkLog struct {
	k   *Keeper
	log atomic.Pointer[slog.Logger]
}

// TalkLog: her dialogue's events for her process's log, held by k.
func (k *Keeper) TalkLog() *TalkLog { return &TalkLog{k: k} }

// To: the logger the lines go to (nil: none).
func (t *TalkLog) To(l *slog.Logger) { t.log.Store(l) }

func (t *TalkLog) Write(line []byte) (int, error) {
	l := t.log.Load()
	if l == nil {
		return len(line), nil
	}
	raw, ok := object(strings.TrimSuffix(string(line), "\n"))
	if !ok {
		return len(line), nil
	}
	ev, _ := raw["ev"].(string)
	why, ok := talkKinds[ev]
	if !ok {
		return len(line), nil
	}
	d, ok := object(t.k.event(string(line)))
	if !ok {
		return len(line), nil
	}
	level := slog.LevelInfo
	if failed(ev, d) {
		level = slog.LevelWarn
	}
	attrs := []any{"ev", ev}
	if own, _ := d["why"].(string); why != "" && own != "" { // the kind's and the event's own: one key, both
		why = why + " (" + own + ")"
		delete(d, "why")
	}
	if why != "" {
		attrs = append(attrs, "why", why)
	}
	if r, is := d["result"].(map[string]any); is && ev == "tool" {
		if s, _ := r["status"].(string); s != "" && s != "done" && s != "ok" && s != "sent" {
			attrs = append(attrs, "status", s)
			if text, _ := r["text"].(string); text != "" { // a refusal's reason, as the gate gave it her
				attrs = append(attrs, "reason", text)
			}
		}
	}
	keys := make([]string, 0, len(d))
	for k := range d {
		if k != "ev" && k != "t" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		attrs = append(attrs, k, plain(d[k]))
	}
	l.Log(context.Background(), level, "dialogue", attrs...)
	return len(line), nil
}

// failed: a service's error, a session closed by one, or a call not done.
func failed(ev string, d map[string]any) bool {
	if strings.HasSuffix(ev, "_error") || strings.HasSuffix(ev, "_failed") || ev == "voice_unreachable" || ev == "floor_refused" {
		return true
	}
	if _, is := d["err"]; is {
		return true
	}
	if _, is := d["error"]; is {
		return true
	}
	if r, is := d["result"].(map[string]any); is {
		s, _ := r["status"].(string)
		return s == "refused" || s == "error" || s == "failed"
	}
	return false
}

// plain: a value as one field of a log line: objects and lists as JSON.
func plain(v any) any {
	switch v.(type) {
	case map[string]any, []any:
		if b, err := json.Marshal(v); err == nil {
			return string(b)
		}
		return Held
	}
	return v
}
