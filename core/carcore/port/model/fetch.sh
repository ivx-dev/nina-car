#!/bin/sh
# fetch.sh DIR: the package every plugin, IVI Core and Nina import, system.ivx_plugin, from its one source: ivx's
# manifests/ivx_plugin.art on main. It is not kept in this repository. A change of it is made in ivx; CI then finds
# that msgs/ is not what it generates, and gen.sh is run.
set -eu
to="$1/system/ivx_plugin/package.art"
mkdir -p "$(dirname "$to")"
curl -fsSL --retry 3 -o "$to" https://raw.githubusercontent.com/ivx-dev/ivx/main/manifests/ivx_plugin.art
