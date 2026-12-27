#!/bin/sh
# gen.sh: kuksa/, the Go of KUKSA's val.v2 messages, from proto/ (copied from ivx-hmi vehicle/link/proto, the version
# the image's Databroker speaks; Apache-2.0, Eclipse KUKSA, see NOTICE). kuksa/ is in the repository because the image
# builds Go with no network. Needs protoc and protoc-gen-go (google.golang.org/protobuf/cmd/protoc-gen-go).
set -eu
here=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
pkg=github.com/nina-ai-dev/nina-car/core/carcore/vss/kuksa
cd "$here/proto"
protoc -I . --go_out="$tmp" --go_opt=paths=source_relative \
  --go_opt=Mkuksa/val/v2/val.proto=$pkg --go_opt=Mkuksa/val/v2/types.proto=$pkg \
  --go_opt=Mgoogle/protobuf/timestamp.proto=google.golang.org/protobuf/types/known/timestamppb \
  kuksa/val/v2/types.proto kuksa/val/v2/val.proto
cp "$tmp"/kuksa/val/v2/*.pb.go "$here/kuksa/"
