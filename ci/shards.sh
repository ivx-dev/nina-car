#!/usr/bin/env bash
# ci/shards.sh PKG N OUT [FLAG...]: the tests of ONE package in N processes at once, as `go test -json` would say them;
# each FLAG is given to the build of its test binary (CI: -race for core, so that it stays free of data races).
#
# nina-core's ci/shards.sh. carcore's tests run one after another in one process, and since 2 January 2027 they take longer
# than the ten minutes go gives a package, most of it waiting for a beat of her rules or for a silence. Here the package's
# test binary is built once, its tests are dealt out to N processes by their order (every test is in exactly one:
# `-test.list` is the whole list), and what each says is written as test2json's lines to OUT (ci/skips.py reads them as it
# reads go test's). Every test still runs on every push; only the waiting is side by side. Exit 1 when a process failed.
set -euo pipefail
pkg=$1 n=$2 out=$3
shift 3
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
go test -c "$@" -o "$tmp/pkg.test" "$pkg"
dir=$(go list -f '{{.Dir}}' "$pkg")
path=$(go list "$pkg")
(cd "$dir" && "$tmp/pkg.test" -test.list '^Test') | grep '^Test' > "$tmp/names"
[ -s "$tmp/names" ] || { echo "$pkg has no test" >&2; exit 1; }
pids=()
for i in $(seq 0 $((n - 1))); do
  pat=$(awk -v n="$n" -v i="$i" 'NR % n == i' "$tmp/names" | paste -sd'|')
  [ -n "$pat" ] || continue
  (cd "$dir" && go tool test2json -t -p "$path" "$tmp/pkg.test" -test.v=test2json -test.count=1 -test.timeout=15m \
    -test.run "^($pat)\$" > "$tmp/out.$i") &
  pids+=($!)
done
rc=0
for p in "${pids[@]}"; do wait "$p" || rc=1; done
cat "$tmp"/out.* > "$out"
exit $rc
