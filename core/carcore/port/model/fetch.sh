#!/bin/sh
# fetch.sh DIR: the two packages Nina and the plugins import, from their one source, ivx's manifests/ on main:
# system.ivx_plugin, the messages every plugin shares, and system.nina_port, Nina's node. They are not kept in this
# repository. A change of them is made in ivx; CI then finds that msgs/ is not what they generate, and gen.sh is run.
set -eu
for p in ivx_plugin nina_port; do
    mkdir -p "$1/system/$p"
    curl -fsSL --retry 3 -o "$1/system/$p/package.art" "https://raw.githubusercontent.com/ivx-dev/ivx/main/manifests/$p.art"
done
