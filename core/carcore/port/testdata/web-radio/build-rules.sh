#!/bin/sh
# nina/rules/build: what of the rules she loads. METISC: metis-lang's compiler; ONTOLOGY: nina-narratives' ontology/;
# GO_CORE: nina-car's core/ (for the digest).
set -eu
cd "$(dirname "$0")/nina/rules"
home=$(mktemp -d); trap 'rm -rf "$home"' EXIT
mkdir -p "$home/plugins/web_radio"
cp -rL "$ONTOLOGY" "$home/ontology"
cp ./*.yaml ./*.llp "$home/plugins/web_radio/"
rm -rf build; mkdir -p build
image=$(cd "$home/plugins" && METIS_HOME=$home "$METISC" --link web_radio 2>&1 | sed -n 's/^wrote \([^ ]*\).*/\1/p' | head -1)
cp -r "$home/plugins/web_radio/build/$image" build/image; rm -f build/image/image.lock
METIS_HOME=$home "$METISC" --rows "$home/plugins/web_radio/port.llp" > build/port.rows
cp host.yaml intent.yaml build/
