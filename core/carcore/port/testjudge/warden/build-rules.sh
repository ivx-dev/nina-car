#!/bin/sh
# nina/rules/build: what of the rules she loads. METISC: metis-lang's compiler; ONTOLOGY: nina-narratives' ontology/.

set -eu
cd "$(dirname "$0")/rules"
home=$(mktemp -d); trap 'rm -rf "$home"' EXIT
mkdir -p "$home/plugins/warden"
cp -rL "$ONTOLOGY" "$home/ontology"
cp ./*.yaml ./*.llp "$home/plugins/warden/"
rm -rf build; mkdir -p build
image=$(cd "$home/plugins" && METIS_HOME=$home "$METISC" --link warden 2>&1 | sed -n 's/^wrote \([^ ]*\).*/\1/p' | head -1)
cp -r "$home/plugins/warden/build/$image" build/image; rm -f build/image/image.lock
METIS_HOME=$home "$METISC" --rows "$home/plugins/warden/port.llp" > build/port.rows
cp host.yaml intent.yaml build/
