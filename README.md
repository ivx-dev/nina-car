# nina-car

Nina in the car: her core for the cabin, on her panel's gRPC. Apache-2.0.

**Her Qt view is not here any more.** The desktop app `nina-qt`, the car's window `nina-car` (the persona component of
the IVX System UI, contract `ivx.persona/1`), the QML module `Nina` and her faces, scenes and icons live in
[ivx-hmi](https://github.com/ivx-dev/ivx-hmi) under `nina-qt/` (`nina-qt/qt`, `nina-qt/assets`), moved there with
their history from this repository's main 762a7e3 on 24 December 2026; `qt/` and `assets/` were removed here on
25 December 2026, when an image built her view from ivx-hmi and it was compared picture by picture with the one
before. The image's package of her view is `ivx-nina-view` (meta-ivx); her core's recipe stays on this repository.
The last commit here that has both folders is a29b756.

Nina is split three ways: **nina-core** (common: her event log, her world, her composition and dialogue checks, her
persona; Apache-2.0), **nina-live** (the Android app first, the plugin host and marketplace, her HTTP panel; GPL-3.0)
and **nina-car** (this repository). nina-car talks to her core over gRPC only (`panel.v1`), has its own plugin system
(cards as IVI Core plugins) and its own visualization.

## What is here

| path | what |
|---|---|
| `core/` | her core (Go, `cmd/nina-car-core`): fsttm-live's dialogue, her panel on gRPC alone (no HTTP listener), nina-core's core. Now her voice and her tasks; the cabin world next |

Coming: the cabin world (vehicle state from IVX's Vehicle Observer, on its ports: only the observer is connected to
KUKSA's Databroker, IVX-VEH VEH-P16) and the car ontology (cabin behaviour, audio focus, distraction limits; the
vehicle read-only, acting only through IVI Core). Later: driver and passenger (a mic array, a directional radar) and a
dialogue with two voices.

## Her core

    cd core && go build -tags grpc -o nina-car-core ./cmd/nina-car-core      # cgo: metis-lang's libmetis_rt, sherpa-onnx
    # a car's image adds pipewire (-tags grpc,pipewire: libpipewire-0.3) for -audio respeaker / pipewire
    # sherpa-onnx: her second listener, her name at the head of a sentence said in one breath (its library and model
    # about 9.5 MB in a car, nina-wake); -tags nosherpa leaves it out, and the first listens alone
    nina-car-core -home DIR -grpc unix:/run/nina/core.sock

Everything she keeps is under `-home` (her dialogue's config `.config/nina-car/dialogue.yaml`, written at the first
start; her log and events under `.local/`). Her panel's socket is her only door: no TCP port, and an audio device only with `-sound`. Build
with `CGO_CFLAGS=-I<metis-lang>/runtime/c CGO_LDFLAGS="-L<metis-lang>/runtime/build"` (metis-lang at the
`PIN_METIS_LANG` of `.github/workflows/ci.yml`); `ci/test.sh DEPS` runs her tests as CI does, with DEPS holding
the four checkouts at that file's pins (it refuses to run without them, since a test that needs one skips itself), and
says at the end how many passed and every skip by name. A bare `go test` skips the car's own tests.

**Before her name no sound leaves the car** (`core/carcore/wake.go`): she starts asleep and hears her name herself
(openWakeWord in Go over the ONNX runtime), whatever her config says. `-wake DIR` (`/usr/share/nina/wake`) has the models
`melspectrogram.onnx`, `embedding_model.onnx` and `nina.onnx`, which are in no repository of IVX; `libonnxruntime.so` is
found by the system's loader, or `ORT_LIB` names it. One of them missing: she has no microphone, and her status says so.

`-question-page` (**off in every image**): her open questions are given to a page of the car's shell, for when her
own window is small (`core/carcore/questionpage.go`): a read `/api/cards`, the same state told whole at each change,
and one change, a press (`choice_answer`), which goes to her panel as a press in her own window does. Her core alone
answers a question; the page decides nothing. In a car she serves it as the plugin the ledger names (id 26,
`nina-question`), and only when that plugin is installed and says `served_by: nina`; no image has such a plugin yet. On
a desktop it is at her pages' own door (`-pages`).

## Her microphone and her voice in the car

With `-sound` she has both, through PipeWire's `pw-record` and `pw-play`, which run as her children and so in her unit.
`-audio-port /run/ivx/audio.sock` names ivx-audiod's port: a new stream is muted in the car until its owner has the turn,
so she asks for it before her first word, and the music goes down while she speaks. Without `-sound` she is typed to.

- Her microphone is recorded only while the person has it on (`prefs.mic`; off at first): `nina-car-try -do "mic on"`.
- The car has no echo canceller yet, so her microphone gives silence while she speaks: she cannot be interrupted by
  voice. `-duplex` lifts that, for headphones. It opens again 0.4 s after the last sound of a reply has played
  (`-mic-tail`; not measured with a real speaker in a cabin yet): a person who answers sooner loses the beginning of
  the sentence. Her log says for each reply when it opened (`sound_voice`) and what her microphone held while it was
  shut (`sound_mute`). When a sound began under that silence and was still going on at the opening, the row has
  `missed_start`, her dialogue marks the person's turn that follows at once, and her log's claim for a deed asked in
  that turn says so too. It is counted only: such a turn is read as any other until her rules have a reading for it.
- `-audio-capture` (with `-audio-port`; **off in every image**): her microphone reaches her only while the audio
  service has granted her a route for it (IVX-AUD 9, ivx-hmi `audio/Capture.h`; `core/carcore/sound/capture.go`).
  Without a grant she is deaf and her status says her microphone is off; taken from her by a call, the car's mute or
  with the device, she does not ask again until the person turns to her; the service gone, she is deaf at once and
  asks again when it is back. Each change is a row `sound_capture {hearing, why}` in her log. No ivx-audiod has the
  capture's operations yet (it answers `InvalidValue`): with the switch on today she is deaf and says so. Tested
  against a stand-in of the service only.
- While a plugin sounds, she sleeps after each reply, and her name comes before each request: a song's words are not the
  person's.
- `-panel-group` opens her panel's socket to her group (0660), for a view that runs as another user.
- `-rules-keep` (off as a car ships): what her director keeps between two questions (its `keeps.yaml`) is kept, and rebuilt
  from her log at a start. What the car reports as wrong with itself (`carcore/carfaults.go`) needs it: without, only what may
  be said at once is ever said, and nothing waits for a calm road, for the car to stand or for the next drive.
- `-heard-from-lone-seat` (off as a car ships): when exactly one seat is taken (the Vehicle Observer answers and every
  seat is known), a spoken turn is heard from that seat and has its role: driver owner, front seat member, rear seat
  guest. Two taken, nobody, a seat not known: as without it, every spoken word is the owner's. Turning it on in a car
  is the owner's word: a lone person in the rear may then not do what the owner may.

`nina-car-try -ask "play some jazz"` types to her with her own model, and prints what she calls and says.

## Who stands in for her

Somebody else can be here for a while, as in Nina Live, with a character, voice, moods where they run, face and wake word of their own. Each is a plugin
of the car, `ivx-plugin-persona-NAME`, files alone, which a person installs in the marketplace and chooses on her settings page; while whoever was chosen is
not installed, Nina is here. How one is made: [`PACKAGE.md`](core/carcore/personapack/PACKAGE.md). No name of one is in this repository. On a desktop, `-personas DIR` names a folder of them, such
as `personas/` of [nina-plugins](https://github.com/nina-ai-dev/nina-plugins). The tests take every person of it at `PIN_NINA_PLUGINS` in
`.github/workflows/ci.yml`, as it is and as a package, so one that the car cannot take fails there by name.

## Her rules in the car

`-rules DIR` names where the image keeps her personality (nina-car-personality-plugin). Her core opens its whole
composition: her twelve members and her routines under the car's director, which is asked about every deed, a plugin's and her own.
With no `-rules` she talks, and no deed is done.

**Her world in the car** is the cabin's (`core/carcore/cabinworld`): the semantic world her members run on, with its
schedule, so she keeps timers: set by voice, they ring, she says them, and one that still runs is there after a
restart. The place her members read (present, absent) is the seats, as the Vehicle Observer says them; after a start
it is not known until the observer answers, which is not the same as empty. Nothing of a seat enters her world's log,
its snapshot or its hash. Of her own tools her voice has `home_timers` and `home_routines`; not her music (the car's is its radio plugin),
not `home_habits` (it does not repeat a plugin's deed yet) and not `home_read` (it reads a home).

**Her routines in the car** (`core/carcore/routines.go`): what she does by herself at its time, read back and kept at the
person's yes, as at home. A step may only be the climate, the music, the news or the weather read, a page brought, a
reminder: what a plugin declares of a deed says which it is, and a deed that says nothing of itself is none. It runs only
while the car is on; more than half an hour late it is let go. They are listed on a page of Agenda's.

The image has to install the plugin's `domains/` whole (its members' manifests and the built image; of her ontology
the one file `ontology/port/her.rows`). On a plugin installed with the image alone she starts on its director without
a world, as before, and her log says so (`rules_director`, `"world":"none"`).

**The car's state** is read from the platform's State Management (Theia's `StateMgmtCtl.GetState`; `core/carcore/carstate`):
at the moment her core needs it, and twice a second to notice a change. Its `PARKED`, `READY` and `DRIVING` are her
rules' parked, started and driving; every other word of it (the machine's own: `RUNNING`, `DEGRADED`, ...), a word
older than 2 s by her own clock, and nobody answering are unknown, which her rules treat as driving. So a question of
hers is a card on her screens while the car stands, and is only said on the road and wherever nobody tells the state
(a desk without the platform). Her log has every state taken, with its source and the source's own word (`sys`
`car_state`). She calls no other operation of State Management, and no option selects another source.

**A question of hers is a card** on her panel (`core/carcore/cards.go`), as on Nina Live: her core tells each card
that asks at every change of it as her panel's event `card` (panel.proto's `AskedCard`: open, answered, lapsed,
replaced, withdrawn), kept with her conversation, and a press comes back as the action `choice_answer`. A press is
the same yes a voice gives. When the car drives off the card is withdrawn and the question stays open in words; when
the car stands it opens again as the same card. Every screen is the owner's today: no seat gives a role yet.
**So a question is answered yes or no in the car, and nothing else:** the standing yes ("Always for this" on Nina
Live's card, "always" said) is not offered, not named to her model and not taken, tapped or said, because whoever
reaches the glass would give a lasting permission in the owner's name. "Always" said alone answers nothing; "yes,
always" is a yes for this once. It is her core's word of the deployment (`NoStandingYes`), set here, and comes in
when the owner rules whose role a touch carries.

**Who sits where** she asks the Vehicle Observer about once a second (`CabinSeating.SeatsGet`; `core/carcore/cabin`),
and keeps the stays: one unbroken stretch of somebody in a seat, with a number of her own that is never given twice. A
stay ends when the observer's number for it changes, the seat reads empty or is not known, the observer's source
becomes another, the observer has not answered for 3 s, and with her own process. Presence only, never who, and
nothing of a seat is in her log: it has whether the observer answers, its source's name and the number of seats (`sys`
`cabin_seats`). A judging package's readings are answered from the stays.

**What judges a class of deeds in the car** (`core/carcore/carworld`) is a package with no plugin and no code: its
certified `host.yaml` declares, for its judging verb, what its answer may be (as sets of atoms, or by families: of
each family exactly one atom, of the free atoms any), and that declaration is its question. Her car core loads it before any plugin attaches and answers its readings from her own process: of the
atoms it declares, those that hold in one snapshot of the car's world (one look at the car's state, one at the
seats, and the thing the deed is on). Her core takes the answer only if it is one the declaration allows (exactly one
declared set, or one atom of every family); anything else is no answer, and the deed does not go on. Written as
sets, a declaration is the product of what it asks; families say the same in one line each.

**Which classes need a judge is said by the car's rules, not by the judge** (her director's unit
`ontology/policy/judging`: heating, cooling, climate, and every class under one of them). A deed of such a class is
done by nobody while no judge of it is loaded, whatever became of the judge: never loaded, refused, a file that is
no YAML at all, taken away. A product has no judge yet, so in a product these deeds are declined with her sentence.

**A test build's two flags** (the build tag `bench`; a product has neither, and CI holds that): `-judge DIR[:DIR]`
loads judging packages from folders at their own checksum, and `-hold CLASS[,CLASS]` puts every request for a
plugin's deed of those classes to her director as one that came with no words of the person's own, so that it is
held for their yes and her question is heard with her real model (which always quotes the person, so that nothing
is held otherwise). Her log says of each that it was the bench (`sys bench_hold`).

| Atom | Holds when |
|---|---|
| `car(parked)` `car(started)` `car(driving)` `car(state_unknown)` | the car's state is that one: exactly one holds |
| `present(P)` | somebody sits at position P, by a stay that stands |
| `about(T)` | the deed is on the thing its judge calls T |

No atom says that a seat is empty: empty and not known are one to a rule. A package that declares an atom she cannot
tell is refused by name when it is loaded, and a judge refused shuts its classes. Her log has of a reading that it
was answered, and of her own (`sys` `car_readings`) the car's state, each source's name and the age of its answer:
nothing of a seat. What a judging's own row says (the rear's air, referred) is the deed's outcome and stays; it
implies that somebody sat there then.

A product loads its judge from the image at the checksum its listing pins (not built yet: it comes with the cabin's
package). Until then the only way in is a test build's: `go build -tags grpc,bench` has a flag `-judge DIR`
(built folders, colon separated, each taken at its own checksum, in her log as `sys` `judge` with `bench: true`). A
binary built without the tag does not know the flag. The stand-in for it is
`core/carcore/port/testjudge/steward/rules/build`.

An image installs these of the plugin, and nothing else of `domains/` is read:

| Path | What |
|---|---|
| `plugin.yaml` | the manifest |
| `domains/composition.yaml`, `domains/image.golden` | which composition, and which image of it |
| `domains/build/` | the image itself |
| `domains/ontology/port/her.rows` | from nina-narratives, at the commit the image was built from. In the plugin's repository `domains/ontology` is a link, so the file has to be put there. Without it she does not start |

## Her port to the plugins

`-plugins DIR` names the folder of the image's plugins, on IVX `/usr/share/ivx/plugins`, which ivx-hmi's packages
fill. This repository keeps no copy of any plugin: her own four cards (settings, agenda, narration, timers) are in
ivx-hmi's `plugins/` with the car's others. On a desk (Nina Qt) give her a folder of four links into a checkout of
ivx-hmi:

    mkdir -p HER && for n in agenda narration settings timers; do ln -sfn IVX-HMI/plugins/$n HER/$n; done
    nina-car-core -plugins HER ...

Her four alone, not the whole of ivx-hmi's `plugins/`: the others are the car's, each a process with a node that does
not run on a desk, and she would wait for them. Those installed on the device,
in `/var/lib/ivx/plugins` (`-installed-plugins`), are read only where `/etc/ivx/platform.yaml` (`-platform`) allows it, by
IVI Core's own rule (`port/platform.go`). Each plugin is a process of its own with
a Theia node, and Theia's supervisor starts it, as it starts her. It attaches to her node `NinaAgent` (TIPC type
0xd0495305, instance 0) and her core then loads its rules. Her voice has its tools from its folder `nina/`: nothing of
any plugin is compiled into her.

- Its words, its rules and its text for her system prompt (`nina/prompt.md`, 2 KiB at most) are read from that folder on
  the disk, never from the process. So the prompt follows what is installed, not what runs. Of a plugin installed while
  she runs she has the tools at once, and its text when she next falls asleep, because a new prompt ends a conversation.
- A tool is an operation of the plugin's own interface. She makes the typed request from `nina/messages.binpb`.
- A deed is asked of her director, then of the plugin's own rules on its state of that moment, and then called once.
- A read whose answer is "not there yet" (a search that is out) is called again by her core, not by her model, until the
  answer is there: `again: {while: {phase: [SOME_ASKING]}, within_ms: 20000}` on the tool, in a pack of `form: 3`. It ends
  when that time is over, when the person cuts her turn, and when the plugin's process ends.
- An answer "started" is not the end: the plugin's state settles the deed. She reads it when the plugin says that it
  changed, and once more when the tool's `within_ms` is over.
- A deed that its plugin took brings the plugin's page onto the screen, whatever stood there: her core tells the car's screen
  (`ScreenAttend`, `core/carcore/port/attention.go`), her model does nothing for it, and no deed waits for it. A read, a deed
  refused or failed brings nothing. The plugin's `plugin.yaml` may say otherwise at its top: `attention: none`, or for a tool
  `none`, a node of its menu, or a node for each value of one field of the call. When the person last spoke goes with it: a
  hand on the screen after that wins. The screen's log says what came of each; hers has a line, `attention stays`, for one
  that never reached it.
- When its process ends, a call that is out and a deed that is only sent end as not known. Its tools stay hers and say
  that it is not running, until it attaches again.
- A plugin that a person switched off in Settings is not there for her: no tool of it is offered, her prompt has nothing of
  it, and a call that comes all the same is told that it is off. She asks IVI Core for that (`CarPluginsNow`, state `off`)
  and keeps nothing of it (`port/switched.go`). Her prompt follows at once when she sleeps, else when she next falls asleep.
  A person who is switched off cannot be here: Nina is, the choice stays, and switched on again that person is back.

The messages every plugin, IVI Core and Nina share are the package `system.ivx_plugin`, and Nina's node is
`system.nina_port`. The one source of both is `manifests/` in the repository ivx, and nothing here keeps a copy:
`core/carcore/port/model/fetch.sh` takes them from ivx's main, and `core/carcore/port/gen.sh` makes the Go in `msgs/`.
`core/carcore/port/testdata/web-radio` is a small plugin that shows every file. The car's real radio is in ivx-hmi:
CI takes its folder from there (`port/radio.sh`) and tries it, and ivx-hmi's `scripts/nina-radio` runs both together. Without `-plugins` she opens no port, and
Theia is not needed. With it, a taken address ends her with exit code 78, which the supervisor does not restart.

## Build and test

Her core: Go, in `core/` (`cmd/nina-car-core`), built as the image builds it with `-tags grpc`; it links
metis-lang's runtime (libmetis_rt, cgo) and sherpa-onnx (its Go module's library) and its tests want her rules as the car's image ships them
(`CAR_PERSONALITY`: a checkout of nina-car-personality-plugin). The CI's `core` job is the recipe, step by step.

Her view: in ivx-hmi, `nina-qt/README.md` and `nina-qt/qt/README.md`.

CI (`.github/workflows/ci.yml`): at a push her core's vet and tests. Every four hours and by hand, the long run: her
view built from ivx-hmi's main (both builds, their unit tests, the car installed into a stage) and
[ivx-testing](https://github.com/ivx-dev/ivx-testing) (the car's tests; nina-car-tests until 27 December 2026) against view and core together: project `car`
(ivx.persona/1 end to end, the installed layout and manifest) and project `qt` (the Qt view through its test probe).
