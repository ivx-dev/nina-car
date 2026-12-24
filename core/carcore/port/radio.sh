#!/bin/sh
# radio.sh DIR: the car's real web radio as Nina reads it, DIR/web-radio, from ivx-hmi's main: its plugin.yaml and its
# nina/, with the two files its build adds (messages.binpb, bounds.options). The descriptor set is made as its build
# makes it (plugins/plugin.cmake): its messages and config/operations.proto, the services that say which operations
# only read. testdata/web-radio is a stand-in with stations of its own; this is what she meets in the car. Needs git
# and protoc.
set -eu
mkdir -p "$1"; out=$(cd "$1" && pwd)/web-radio
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
git clone -q --depth 1 --filter=blob:none --sparse https://github.com/ivx-dev/ivx-hmi "$tmp/hmi"
git -C "$tmp/hmi" sparse-checkout set plugins/web_radio plugins/common
radio=$tmp/hmi/plugins/web_radio
mkdir "$out"
cp -r "$radio/plugin.yaml" "$radio/nina" "$out/"
mkdir "$tmp/p"; cp -r "$tmp/hmi/plugins/common/proto/." "$tmp/p/"; cp -r "$radio/proto/." "$tmp/p/"
cp "$radio/config/operations.proto" "$tmp/p/"
protoc -I "$tmp/p" --include_imports --descriptor_set_out="$out/nina/messages.binpb" system/web_radio/web_radio.proto operations.proto
cat "$tmp/p/system/web_radio/web_radio.options" "$tmp/p/system/ivx_plugin/ivx_plugin.options" | grep -v '^#' | grep . | sort > "$out/nina/bounds.options"
echo "ivx-hmi $(git -C "$tmp/hmi" rev-parse --short HEAD)"
