# Day and night in a car: the units (for the image)

What the image needs for IVX-HMI-DAY v0.1 (ivx-docs), as this branch and ivx-hmi `nina-qt` have it. Values in `<>` are
the image's: the Databroker's address, its certificate, and the token files. None of them goes into a repository.

## The provider: a new unit, `nina-car-daynight.service`

Built from this module like her core, without cgo (`CGO_ENABLED=0 go build ./cmd/nina-car-daynight`).

    [Unit]
    Description=Day and night for the car's screen (VSS Vehicle.Cabin.Infotainment.HMI.DayNightMode)
    Wants=network-online.target
    After=network-online.target systemd-modules-load.service

    [Service]
    ExecStart=/usr/bin/nina-car-daynight
    DynamicUser=yes
    Environment=IVX_VEHICLE_BROKER=<host:port>
    Environment=IVX_VEHICLE_BROKER_CA=<its CA file> IVX_VEHICLE_BROKER_NAME=<the name in its certificate>
    # the token: provide DayNightMode, nothing else (the area is the Vehicle Observer's answer, over TIPC)
    LoadCredential=vehicle-token:<the provider's token file, 0600 root>
    Environment=IVX_VEHICLE_BROKER_TOKEN=%d/vehicle-token
    Restart=always
    RestartSec=2
    # 2: no Databroker in this car (IVX_VEHICLE_BROKER unset); starting again does not help
    RestartPreventExitStatus=2
    NoNewPrivileges=yes
    ProtectSystem=strict
    ProtectHome=yes
    PrivateTmp=yes

    [Install]
    WantedBy=multi-user.target

It asks the Vehicle Observer's area cell over Theia (TIPC: hence systemd-modules-load), every 10 s until there is one, then
once a minute. Its log: its start, whether the area is known, DAY/NIGHT changes and the Databroker's coming and going by a
status word only.

## Her core: `nina-car-core.service`, three changes

    ExecStart=... -panel-group -pages unix:/run/nina/pages.sock -pages-group nina
    Environment=IVX_VEHICLE_BROKER=<host:port>
    Environment=IVX_VEHICLE_BROKER_CA=<its CA file> IVX_VEHICLE_BROKER_NAME=<the name in its certificate>
    # the token: read Vehicle.Cabin.Infotainment.HMI.DayNightMode, nothing else
    LoadCredential=vehicle-token:<her core's token file, 0600 root>
    Environment=IVX_VEHICLE_BROKER_TOKEN=%d/vehicle-token

- The door's socket is in her RuntimeDirectory (`/run/nina`, 0750), 0660 in her group `nina`. That is the group her
  panel's socket already uses (`-panel-group`), which the System UI's user, Nina Qt's, is in. Nothing else is in it.
  Never a port.
- In a car the door carries her settings page alone (`-pages-group`). Nina Qt asks it `/api/appearance` and takes its
  `appearance` events, and nothing else (ivx-hmi `nina-qt/qt/src/doorlook.h`).
- Without IVX_VEHICLE_BROKER her core hears no DayNightMode; the appearance setting still works, and Auto stays dark.

## Her core's microphone and voice: her dialogue's own, never shut (`nina-car-core.service`, since 27 December 2026)

    ExecStart=... -audio respeaker ...      # a car with the ReSpeaker array
    ExecStart=... -audio pipewire ...       # the emulator: a PipeWire microphone, no reference

- Built with `-tags grpc,nosherpa,pipewire` (or `grpc,pipewire` with the wake word's sentence listener): fsttm-live's
  `pipewire:` device, PipeWire's own streams through libpipewire (the recipe's DEPENDS gains `pipewire`; at run time
  `libpipewire-0.3.so.0`, already in the image). Without the tag she starts deaf: her log says
  `capture_error` "built without PipeWire" and tries again.
- `-audio NAME` takes one of her own audio parts (carcore/audio/NAME.yaml, in Nina Live's keys); a path takes a file.
  Her dialogue opens the microphone and her voice itself, as Nina Live does: the microphone is never shut while she
  speaks, so a voice over hers is a barge-in (FSTTM: SYSTEM →(K,G) BOTHs), by the array's reference (`barge: 12` dB)
  or, with no reference, by level (`barge_level: -38`).
- respeaker: the array cancels her echo itself (its channel 0); no echo canceller is loaded. pipewire: none either
  (an emulator's virtual microphone has no room).
- Keep `-audio-port /run/ivx/audio.sock`: ivx-audiod keeps her voice muted until her unit has the turn, and with
  `-audio` her core asks for it itself while she speaks or replies with her voice on (carcore/voiceturn.go), the
  microphone not asked for. Checked in a guest on 27 December 2026: her unit's Assistant stream muted without the
  turn, unmuted with it.
- Not with `-sound` (refused). Her voice's stream has media.role Assistant, her microphone's Communication.

### The array's own settings (`nina-car-respeaker`, since 27 December 2026)

    nina-car-respeaker AGCONOFF 0 AGCGAIN 1     # root, when 2886:0018 appears (udev): set, read back, "NAME VALUE"

- With `-audio respeaker` her microphone stays open while she speaks, so the array's echo canceller decides whether she
  hears herself. Its firmware AGC (on at power-up, as found on the Pi) lifts the residual echo with the voice: on 27
  December her own voice paused her every few seconds. The calibration (fsttm-live scripts/calib/README.md) runs with
  AGCONOFF 0 and AGCGAIN 1.
- Exit 0: read back as set. 1: a value read back is another. 2: a bad argument or a USB error. 3: no array, silent.
- The AGC is the array's: calls and Android Auto use the same processed channel, so their level changes with it too.

### Before: the car's own sound (`-sound`, package sound), until the image moves to `-audio`

    ExecStart=... -sound ... -mic-source ivx_respeaker_speech_ref -mic-channels 2 -mic-speech 0 -mic-ref 1

- `ivx_respeaker_speech_ref`: a 2-channel PipeWire source of the ReSpeaker array, [FL RR] = its channel 0 (processed
  speech) and channel 5 (what it plays, the echo reference), made by the board's configuration package (v4).
- The reference carries all the array plays (music, the phone's sound): it is read in her turn only. Out of her turn
  nothing is shut (the array's canceller takes music out of the speech channel), as on Nina Live.
- With it her microphone, in her turn, is shut only while her sound is in the reference, opens the moment it is gone, and lets the
  person's voice over hers through (carcore/sound/reference.go). Without the flags: the default source, mono, shut by
  times after her voice, as before.
- Her car config's levels are set by her core at each start, whatever the source (carLevels): vad_mode 3, hang 700ms,
  min_level -38, max_utterance 25s; with the reference also barge -1 and barge_level -38. Her voice's level is not
  changed. Nothing to add to the unit for them.

## Nina Qt: her manifest

`share/ivx/components/nina.json` gains `env.NINA_PAGES` = `unix:/run/nina/pages.sock` (CMake `-DNINA_IVX_PAGES`). It must
be the same path as her core's `-pages`.

## The Databroker's rights (ivx `manifests/addresses.yaml`)

| who | provide | read |
|---|---|---|
| nina-car-daynight | Vehicle.Cabin.Infotainment.HMI.DayNightMode | (none) |
| nina-car-core | (none) | Vehicle.Cabin.Infotainment.HMI.DayNightMode |

The exact place (Vehicle.CurrentLocation) is the navigation's alone (ivx `manifests/addresses.yaml`): the provider asks the
Vehicle Observer for the area, 0.1 degree, about 11 km. That moves sunset by less than a minute.

`%d` (the credentials' folder) needs systemd 248 or later. With an older one, give each a plain path that only its user
can read.
