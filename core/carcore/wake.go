package carcore

// HER NAME IS HEARD IN THE CAR ITSELF (since 26 December 2026; before it every sound that reached her was written down).
// Until then what she hears stays on the machine: her dialogue's own wake word (fsttm-live's wake.mode local, engine
// oww: openWakeWord in Go over the ONNX runtime, as Nina Live has it) holds a sentence in memory, and gives it to the
// service that writes it down only when her name is in it; else it is dropped. After her name she listens, and sleeps
// again when the talk ends (dialog.awake_for).
//
// IT FAILS CLOSED. In Nina Live a wake word that does not load leaves her name to the service: everything heard is sent
// there. Not in a car: with no wake word there is no microphone at all (sound.Config.Closed), her ears cannot reach
// the service from any other microphone either, and her status says why (micwords.go).

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"time"

	"github.com/nina-ai-dev/fsttm-live/pkg/dialogue"
	"google.golang.org/genai"
)

// AwakeFor: how long she listens after her name, or her last turn, with nothing said or replied (the car follows Nina
// Live; revisor, 30 December 2026). A variable for the tests alone.
var AwakeFor = 90 * time.Second

// WakeModels: where an image has her wake word's models (Options.WakeModels). They are no part of this repository.
const WakeModels = "/usr/share/nina/wake"

// wakeRuntime: the ONNX runtime they run in, by the name the system's loader finds it under (ORT_LIB names another).
const wakeRuntime = "libonnxruntime.so"

// wakeFiles: the two models openWakeWord shares among its words, and her name's own.
var wakeFiles = []string{"melspectrogram.onnx", "embedding_model.onnx", "nina.onnx"}

// wakeSentence: the folder, in the models', of the listener for her name in a sentence, and its words' file there.
const (
	wakeSentence = "kws"
	wakeKeywords = "nina-keywords.txt"
)

func dirHas(dir, file string) bool {
	st, err := os.Stat(filepath.Join(dir, file))
	return err == nil && st.Mode().IsRegular()
}

// noWakeWord: why her microphone is closed (micWords' key).
const noWakeWord = "NoWakeWord"

// byHerName: her dialogue begins asleep and hears her name itself, whatever her config says: no config opens her ear.
func byHerName(cfg *dialogue.Config, models string) {
	if models == "" {
		models = WakeModels
	}
	if os.Getenv("ORT_LIB") == "" {
		os.Setenv("ORT_LIB", wakeRuntime)
	}
	cfg.Dialog.StartAsleep = true
	// Asleep again after AwakeFor without a turn, as Nina Live (fsttm-live default.yaml: 90s). Not set, she never was:
	// on the Pi on 30 December 2026 one "Hey Nina" kept her listening for 16 minutes, all of it to the service that
	// writes it down. A question of hers still open keeps her awake (Open: her dialogue's Asking); a sound hushed for
	// her exchange, hushed_awake_for (30 s, fsttm-live's own).
	cfg.Dialog.AwakeFor = AwakeFor
	w := &cfg.Dialog.Wake
	w.Mode, w.Engine, w.Pref = "local", "oww", ""
	// Her name's model knows it said alone, and seldom at the head of a sentence said in one breath ("Nina, play the
	// radio": 6 of 60 clips; alone or before a pause 60 of 60). Nina Live's second listener hears it there (49 of 60 by
	// the two, and none of 84 without her name): sherpa's keyword spotter, on the machine too. Where the image has no
	// model of it, or this program is built without it (nosherpa), the first listens alone.
	w.KWS, w.Keywords, w.KWSThreshold = "", "", 0
	if kws := filepath.Join(models, wakeSentence); hearsInASentence && dirHas(kws, wakeKeywords) {
		w.KWS, w.Keywords, w.KWSThreshold = kws, filepath.Join(kws, wakeKeywords), 0.25
	}
	w.Model, w.Word = models, filepath.Join(models, wakeFiles[2])
	w.Label, w.Threshold = "NINA", 0.3 // Nina Live's (its phone's and its desk's)
}

// spotterSeen is told her dialogue's events and keeps whether its own wake word loaded (kws_ready, mode local). That
// word alone opens her ear: no word, or one it does not know, and it stays shut.
type spotterSeen struct{ ready atomic.Bool }

func (s *spotterSeen) Write(p []byte) (int, error) {
	if bytes.Contains(p, []byte("kws_ready")) {
		var row struct{ Ev, Mode, Engine string }
		if json.Unmarshal(p, &row) == nil && row.Ev == "kws_ready" && row.Mode == "local" && row.Engine == "oww" {
			s.ready.Store(true)
		}
	}
	return len(p), nil
}

// deafen: her ears never reach the service, from whichever microphone (a page's too). Before her dialogue runs.
func deafen(d *dialogue.Dialogue) {
	d.Ears.Open = func(context.Context) (*genai.Client, error) {
		return nil, errors.New("no wake word in this car: nothing she hears is sent")
	}
}

var (
	wasAwake = regexp.MustCompile(`(?m)^(  start_asleep:[ \t]*)false\b.*$`)
	wasCloud = regexp.MustCompile(`(?m)^(    mode:[ \t]*)cloud\b.*$`)
)

// untilHerName: a config kept from before is brought to what is so (byHerName), so that it does not say otherwise: its
// two settings, start_asleep and wake.mode, in the form the car wrote them, and nothing else. Nothing to change:
// nothing is written.
func untilHerName(path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	i := strings.Index("\n"+string(b), "\ndialog:")
	if i < 0 {
		return nil
	}
	head, rest, tail := string(b[:i]), string(b[i:]), ""
	if m := regexp.MustCompile(`(?m)\n[a-z]`).FindStringIndex(rest); m != nil { // to the next part
		rest, tail = rest[:m[0]], rest[m[0]:]
	}
	is := wasCloud.ReplaceAllString(wasAwake.ReplaceAllString(rest, "${1}true"), "${1}local")
	if is == rest {
		return nil
	}
	st, err := os.Stat(path)
	if err != nil {
		return err
	}
	next := path + ".new"
	if err := os.WriteFile(next, []byte(head+is+tail), st.Mode().Perm()); err != nil {
		return err
	}
	if err := os.Chmod(next, st.Mode().Perm()); err != nil {
		return err
	}
	return os.Rename(next, path)
}
