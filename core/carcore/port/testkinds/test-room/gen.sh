#!/bin/sh
# gen.sh PROTO: nina/messages.binpb and nina/bounds.options of the stand-in with things of several kinds. PROTO: a folder that has
# system/ivx_plugin/ivx_plugin.proto and its .options (testdata/web-radio/node/proto after that stand-in's gen.sh).
set -eu
cd "$(dirname "$0")"
protoc -I proto -I "$1" --include_imports --descriptor_set_out=nina/messages.binpb system/test_room/test_room.proto operations.proto
cat proto/system/test_room/test_room.options "$1/system/ivx_plugin/ivx_plugin.options" | grep -v '^#' | grep . | sort > nina/bounds.options
