// nina-car-core: Nina's core in the car (carcore): her dialogue, her panel on gRPC alone, nina-core's core. As her Qt
// app's launcher starts it (-home DIR -grpc unix:SOCK), or the image's nina-car-core.service (IVX:
// -grpc unix:/run/nina/core.sock). Ends on SIGTERM or SIGINT, or when the process that started it ends (Linux).
package main

import (
	"context"
	"flag"
	"log"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/nina-ai-dev/nina-car/core/carcore"
	"github.com/nina-ai-dev/nina-car/core/carcore/port"
)

func main() {
	home := flag.String("home", "", "her home: everything she keeps is under it (her process's HOME)")
	grpcAddr := flag.String("grpc", "", "her panel's address: unix:/path (or host:port)")
	pagesAddr := flag.String("pages", "", "her pages' own door where no IVI Core asks for them (a desktop's Nina Qt): unix:/path, never a port. In a car only with -pages-group: there it carries her settings page alone, for Nina Qt's day and night, since her typed panel (fsttm-live's, pinned) has no appearance")
	pagesGroup := flag.String("pages-group", "", "with -pages in a car: the door is the car's, her settings page alone on it, its socket 0660 in this group (Nina Qt's user and hers alone)")
	personaDirs := flag.String("personas", "", "the persona packages installed for the car: folders, colon separated (each a package or a folder of them)")
	rulesDirs := flag.String("rules", "", "the plugins of her rules installed for the car: folders, colon separated (each a plugin or a folder of them); she starts only on one built on the car's director")
	pluginDir := flag.String("plugins", "", "the folder of the image's plugins (IVX: "+port.ImagePlugins+"): each attaches to her port (Theia); none: no port")
	installedDir := flag.String("installed-plugins", port.InstalledPlugins, "the folder of the plugins installed on the device: read only where -platform allows it")
	platform := flag.String("platform", port.PlatformFile, "what the image says of itself: whether plugins may be installed")
	hears := flag.Bool("sound", false, "a microphone and a voice on this device, through PipeWire (pw-record, pw-play); without it she is typed to")
	audioPort := flag.String("audio-port", "", "with -sound or -audio: the audio service's socket, where she asks for her turn (IVX: /run/ivx/audio.sock)")
	audioCapture := flag.Bool("audio-capture", false, "with -sound and -audio-port: her microphone reaches her only while the audio service has granted her a route; without a grant she is deaf and says so (off in every image: no audio service has the capture's operations yet)")
	wakeModels := flag.String("wake", carcore.WakeModels, "the folder of her wake word's models; without them she has no microphone (nothing she hears leaves the car before her name)")
	micSource := flag.String("mic-source", "", "with -sound: her microphone from this PipeWire source (the ReSpeaker array's 2 channels: ivx_respeaker_speech_ref); empty: the default source, mono")
	micChannels := flag.Int("mic-channels", 1, "with -mic-source: its channels")
	micSpeech := flag.Int("mic-speech", 0, "with -mic-source: the channel she hears (the array's processed speech)")
	micRef := flag.Int("mic-ref", -1, "with -mic-source: the echo reference's channel (what the array plays); her microphone is shut while her sound is in it, unless the person speaks over her; -1: none")
	duplex := flag.Bool("duplex", false, "with -sound: she hears while she speaks (headphones, or an echo canceller)")
	micFloor := flag.Float64("mic-floor", 0, "voiced frames quieter than this (dBFS) are not a voice; 0: the car's -38 (the ReSpeaker array); a laptop's own microphone: -60, as Nina Live there")
	bargeMargin := flag.Float64("barge-margin", 0, "dB: a voice this close to her echo reference is the person's (fsttm-live audio.barge), over the -audio part's; the board's, where its array has another gain; 0: the part's")
	arrayState := flag.String("array-state", "", "ivx-audiod's state of the board's microphone array (/run/ivx/respeaker.json): -mic-floor and -barge-margin are hers only while it says held, else the shipped ones; \"\": always hers")
	audioFile := flag.String("audio", "", "a file with an 'audio:' part in Nina Live's keys (device, out, channels, ref, echo_cancel, barge_level ...): her dialogue opens her microphone and speaker itself, as Nina Live does, never shut while she speaks; not with -sound")
	micTail := flag.Duration("mic-tail", 0, "with -sound: her microphone stays silent this long after the last sound of her voice has played (the room, the sound card's buffers); 0: 400ms; under 250ms it opens when her dialogue says the reply is complete, about that long after")
	panelGroup := flag.Bool("panel-group", false, "her group may reach her panel's socket too (her view runs as another user)")
	agendaByVoice := flag.Bool("agenda-by-voice", false, "her model is given her tool for what is coming (the Agenda's list): the titles of the account's events then go to her model in the cloud when she is asked; not given (a car as it ships): she shows the Agenda and says that she cannot read it out yet")
	temperament := flag.String("temperament", "", "her temperament's file (the form of Nina Live's catalog/persona.yaml): given, her moods run in the car, and with them her greeting of whoever gets in after the cabin was empty (her own switch, off until the person turns it on); not given (a car as it ships), they do not")
	sentWait := flag.Duration("sent-wait", 0, "how long she waits for what became of a deed its plugin only took before she answers (a car that confirms in 0.2 s is then answered 'done'); 0: 600ms, the car's; negative: no wait, the answer is 'asked for' and the end is told later")
	loneSeat := flag.Bool("heard-from-lone-seat", false, "when exactly one seat is taken (the observer answers and every seat is known), a spoken turn is heard from that seat and has its role: driver owner, front seat member, rear seat guest; so a lone person in the rear may not do what the owner may. Not given (a car as it ships): every spoken word is the owner's")
	questionPage := flag.Bool("question-page", false, "her open questions are given to a page of the car's shell, for when her own window is small, and a press on it comes back to her; off: no such node (off in every image)")
	rulesKeep := flag.Bool("rules-keep", false, "what her rules keep between two questions is kept, and rebuilt from her event log at a start (nina-core rules.keep; the owner, 2 January 2027: on in the car); off: each question starts from nothing, as before")
	toNotices := flag.Bool("notices", false, "what she had to tell and her voice did not say goes to the car's notices (the notices plugin's node); without it, to nobody")
	logAge := flag.Duration("log-age", 0, "her log's history older than this goes, at her start and once a day (what was asked of her and what she answered is in it); 0: 720h, thirty days; negative: no bound by age")
	logRows := flag.Int64("log-rows", 0, "her log's history beyond its newest this many rows goes; 0: 200000; negative: no bound by number")
	logValues := flag.Bool("log-values", false, "her logs have what a plugin was asked and answered, but for places and secrets (held), and what was said: for a test unit whose data are invented (the emulator); not given (the Pi, any car): a value is held unless its declared type is harmless, and what was said is held")
	flag.String("tipc", "", "her port's address, as Theia's supervisor passes it (read by Theia's runtime)")
	flag.Parse()
	if *home == "" {
		*home = os.Getenv("HOME")
	}
	if *grpcAddr == "" {
		log.Fatal("nina-car-core: -grpc unix:/path is needed (her panel's only door)")
	}
	if *audioFile != "" && *hears {
		log.Fatal("nina-car-core: -audio or -sound, not both (her dialogue's own microphone, or the car's)")
	}
	if err := os.MkdirAll(*home, 0o700); err != nil {
		log.Fatal(err)
	}
	os.Setenv("HOME", *home) // her key and every ~/ of her config are her home's
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var roots []string
	if *personaDirs != "" {
		roots = strings.Split(*personaDirs, ":")
	}
	var rules []string
	if *rulesDirs != "" {
		rules = strings.Split(*rulesDirs, ":")
	}
	var plugins []string
	if *pluginDir != "" {
		var why error
		if plugins, why = port.Roots(*pluginDir, *installedDir, *platform); why != nil {
			log.Print(why)
		}
	}
	car, err := carcore.Open(ctx, carcore.Options{Home: *home, Grpc: *grpcAddr, Pages: *pagesAddr, PagesGroup: *pagesGroup, Personas: roots, Rules: rules, Plugins: plugins, BenchJudges: benchJudges(), BenchHold: benchHold(),
		Sound: *hears, WakeModels: *wakeModels, AudioPort: *audioPort, AudioCapture: *audioCapture, Duplex: *duplex, MicSource: *micSource, MicChannels: *micChannels, MicSpeech: *micSpeech, MicRef: *micRef, MicFloor: *micFloor, BargeMargin: *bargeMargin, ArrayState: *arrayState, Audio: *audioFile, MicTail: *micTail, QuestionPage: *questionPage, PanelGroup: *panelGroup, Temperament: *temperament, AgendaByVoice: *agendaByVoice, SentWait: *sentWait, LogAge: *logAge, LogRows: *logRows, LogValues: *logValues, Notices: *toNotices, RulesKeep: *rulesKeep, LoneSeat: *loneSeat})
	if err != nil {
		log.Fatal(err)
	}
	// From here what this process writes down is her node's, through Theia's logger (the owner, 28 December 2026:
	// every process logs through Theia's log service; bugs.md #14): Go's log and slog's default go to it. What was
	// refused before (a flag, her home) stays on stderr, the words to whoever started her.
	if lg := car.Logger(); lg != nil {
		slog.SetDefault(lg)
	}
	if err := car.Run(ctx); err != nil && ctx.Err() == nil {
		log.Print(err)
		os.Exit(port.ExitCode(err))
	}
}
