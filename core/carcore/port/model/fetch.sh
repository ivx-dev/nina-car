#!/bin/sh
# fetch.sh DIR: the packages Nina, the plugins and her cards' views share, from their one source, ivx's manifests/
# on main: system.ivx_plugin, the messages every plugin shares; system.nina_port, Nina's node; and the models of her
# own cards, system.nina_timers, system.nina_routines and system.nina_narration (their text is hers to decide: a change is proposed to ivx,
# s-c79583d8); and system.vehicle_observer, what the Vehicle Observer answers (she asks it who sits where:
# carcore/cabin); and system.nina_page, the two messages of a card that she serves as a page of Nina Live's (her
# settings: carcore/settingspage.go); and system.nina_agenda, what is coming (carcore/agendacard.go); and
# system.nina_intents, what a plugin asks of her for the person (carcore/intents.go); and
# system.ivi_core, what IVI Core answers (she asks it which plugins are switched off: carcore/port/switched.go). They are not kept in this repository. A change of them is made in ivx; CI then finds that msgs/ is not
# what they generate, and gen.sh is run.
set -eu
for p in ivx_plugin nina_port nina_timers nina_routines nina_narration vehicle_observer nina_page nina_agenda nina_intents ivi_core; do
    mkdir -p "$1/system/$p"
    curl -fsSL --retry 3 -o "$1/system/$p/package.art" "https://raw.githubusercontent.com/ivx-dev/ivx/main/manifests/$p.art"
done
# system.notices, the car's notices (what she had to tell and her voice did not say goes there: carcore/notices): its
# one source is the notices plugin's own model in ivx-hmi on main; a change of it is made there.
mkdir -p "$1/system/notices"
curl -fsSL --retry 3 -o "$1/system/notices/package.art" "https://raw.githubusercontent.com/ivx-dev/ivx-hmi/main/plugins/notices/system/notices/package.art"
