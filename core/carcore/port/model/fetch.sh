#!/bin/sh
# fetch.sh DIR: the package every plugin, IVI Core and Nina import, system.ivx_plugin, from its one source: ivx's
# manifests/ivx_plugin.art at this commit. It is not kept in this repository. A change of it is made in ivx, then the
# two lines here move and gen.sh is run.
set -eu
IVX_REF=de5f510cf58a79a6d435eeb8661fce05b2f5df5d
IVX_SHA256=b3d8b4b0ea5738f68a565b6b2e7d21caa0fcfe7506c25973d3fb8ce06616caee
to="$1/system/ivx_plugin/package.art"
mkdir -p "$(dirname "$to")"
curl -fsSL --retry 3 -o "$to.new" "https://raw.githubusercontent.com/ivx-dev/ivx/$IVX_REF/manifests/ivx_plugin.art"
echo "$IVX_SHA256  $to.new" | sha256sum -c --quiet - || { rm -f "$to.new"; exit 1; }
mv "$to.new" "$to"
