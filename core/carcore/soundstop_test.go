package carcore

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/nina-ai-dev/nina-car/core/carcore/sound"
)

// Her sound_stop answers her what became of it: stopped, nothing playing, a service that cannot yet, one that does not
// answer; the last two are not done (failed), and each is in her log. CONTROL: a success is never said for an error.
func TestSoundStopSaysWhatBecameOfIt(t *testing.T) {
	for _, c := range []struct {
		n             int
		err           error
		status, words string
	}{
		{1, nil, "done", soundStopped},
		{0, nil, "done", soundNothing},
		{0, sound.ErrNoEndMedia, "failed", soundCannot},
		{0, errors.New("dial unixpacket: no such file"), "failed", soundUnreached},
	} {
		var logged []map[string]any
		tool := soundStop(func(context.Context) (int, error) { return c.n, c.err }, func(kind string, data map[string]any) {
			if kind == "sound_stop" {
				logged = append(logged, data)
			}
		})
		status, words := tool.Call(context.Background(), map[string]any{"act": "request", "evidence": "stop the video"})
		if status != c.status || words != c.words {
			t.Errorf("%d, %v: %s %q", c.n, c.err, status, words)
		}
		if len(logged) != 1 || logged[0]["ended"] != c.n || (c.err != nil) != (logged[0]["error"] != nil) {
			t.Errorf("%d, %v: logged %v", c.n, c.err, logged)
		}
	}
	if tool := soundStop(nil, nil); tool.Read || tool.Name != soundStopName {
		t.Fatalf("sound_stop is a deed of hers: %+v", tool)
	}
}

// With the audio service's socket her voice has sound_stop, and a stop heard over what plays is "stop what is playing",
// not the radio alone; without the socket she has no such tool. CONTROL: a tail of her config's own stays.
func TestTheCarStopsWhateverPlays(t *testing.T) {
	for _, c := range []struct {
		port, extra, tail string
		tool              bool
	}{{"/run/ivx/audio.sock", "", StopTail, true}, {"", "", StopTail, false}} {
		home := carHome(t, "http://127.0.0.1:1", c.extra)
		ctx, cancel := context.WithCancel(context.Background())
		car, err := Open(ctx, Options{Home: home, Grpc: "unix:" + socket(t), AudioPort: c.port})
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		has := voiceTools(nil, car.K, nil, nil, car.own...).Funcs[soundStopName] != nil
		tail := car.D.Cfg.Dialog.Words.StopTail
		car.Log.Close()
		cancel()
		if has != c.tool || tail != c.tail {
			t.Errorf("audio port %q: sound_stop %v, stop tail %q", c.port, has, tail)
		}
	}
	home := carHome(t, "http://127.0.0.1:1", "")
	b, err := os.ReadFile(ConfigPath(home))
	if err != nil {
		t.Fatal(err)
	}
	s := strings.Replace(string(b), "\ndialog:\n", "\ndialog:\n  words:\n    stop_tail: \", stop the radio now.\"\n", 1)
	if s == string(b) {
		t.Fatal("no dialog in the car's config")
	}
	if err := os.WriteFile(ConfigPath(home), []byte(s), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	car, err := Open(ctx, Options{Home: home, Grpc: "unix:" + socket(t)})
	if err != nil {
		t.Fatal(err)
	}
	defer car.Log.Close()
	if tail := car.D.Cfg.Dialog.Words.StopTail; tail != ", stop the radio now." {
		t.Errorf("her config's own tail replaced: %q", tail)
	}
}
