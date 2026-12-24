#!/bin/sh
# Her four plugins' folders in plugins/ (plugin.yaml and web/, what her core's -plugins and Nina Qt read on a desk) are those of
# ivx-hmi, byte for byte: the car's image still takes these plugins, and their view libraries, from there.
#   ci/her_plugins.sh check IVX-HMI     every difference, and 1 when there is one
#   ci/her_plugins.sh take IVX-HMI      brings them here from that checkout's commit
set -eu
what=${1:?check or take} from=$(cd "${2:?a checkout of ivx-hmi}" && pwd)
cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
trap 'rm -r "$tmp"' EXIT
four="agenda narration settings timers"
for name in $four; do
    parts=plugins/$name/plugin.yaml
    [ -z "$(git -C "$from" ls-tree HEAD "plugins/$name/web")" ] || parts="$parts plugins/$name/web"
    # shellcheck disable=SC2086
    git -C "$from" archive HEAD $parts | tar -x -C "$tmp"
    grep -q '^served_by: *nina' "$tmp/plugins/$name/plugin.yaml" || { echo "$name is not hers in ivx-hmi" >&2; exit 1; }
done
case $what in
check)
    differ=0
    for name in $four; do diff -r "$tmp/plugins/$name" "plugins/$name" || differ=1; done
    [ "$differ" = 0 ] || exit 1
    echo "PASS her four plugins are ivx-hmi's $(git -C "$from" rev-parse --short HEAD)"
    ;;
take)
    mkdir -p plugins
    for name in $four; do   # these alone: another of hers may live here
        rm -rf "plugins/$name"
        cp -r "$tmp/plugins/$name" "plugins/$name"
    done
    ;;
*) echo "check or take" >&2; exit 2 ;;
esac
