#!/bin/sh
# gen.sh [DIR]: msgs/ (or DIR), the Go of the messages Nina shares with every plugin and of her own cards' models
# (system.nina_timers, system.nina_narration, system.nina_routines: in ivx's manifests/ like the shared ones, model/fetch.sh), of what the
# Vehicle Observer answers (system.vehicle_observer), of what IVI Core answers (system.ivi_core), and the check that her own model parses against them. msgs/ is in the repository because the image builds Go with no network; CI runs this and compares.
# Needs artheia (main), protoc, Go and curl.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
out=${1:-$here/msgs}
mkdir -p "$out"; out=$(cd "$out" && pwd)
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
cp -r "$here/model/system" "$tmp/system"
"$here/model/fetch.sh" "$tmp"
cd "$tmp"
artheia parse system/nina_car/component.art >/dev/null
python3 - "$out" <<'P'
import sys
from pathlib import Path
from artheia.generators.go_app import generate_messages
from artheia.generators.proto_package import generate_package_proto
generate_package_proto("system/ivx_plugin/package.art", "proto")
generate_package_proto("system/nina_timers/package.art", "proto")
generate_package_proto("system/nina_narration/package.art", "proto")
generate_package_proto("system/nina_routines/package.art", "proto")
generate_package_proto("system/vehicle_observer/package.art", "proto")
generate_package_proto("system/nina_page/package.art", "proto")
generate_package_proto("system/nina_agenda/package.art", "proto")
generate_package_proto("system/nina_intents/package.art", "proto")
generate_package_proto("system/ivi_core/package.art", "proto")
generate_package_proto("system/notices/package.art", "proto")
generate_messages(Path("proto"), ["system/ivx_plugin/ivx_plugin.proto", "system/nina_timers/nina_timers.proto",
                                  "system/nina_narration/nina_narration.proto",
                                  "system/nina_routines/nina_routines.proto",
                                  "system/vehicle_observer/vehicle_observer.proto",
                                  "system/nina_page/nina_page.proto",
                                  "system/nina_agenda/nina_agenda.proto",
                                  "system/nina_intents/nina_intents.proto",
                                  "system/ivi_core/ivi_core.proto",
                                  "system/notices/notices.proto"], Path(sys.argv[1]),
                  "github.com/nina-ai-dev/nina-car/core/carcore/port/msgs")
P
