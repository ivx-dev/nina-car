#!/bin/sh
# Her core's tests on a machine, as CI runs them (.github/workflows/ci.yml, job core): vet, go test -json, every
# failed test's output, then every skip held against ci/skips.txt, with the counts of passed and skipped said last.
#
#     ci/test.sh DEPS        DEPS holds CI's four checkouts at its pins: nina-car-personality-plugin,
#                            nina-narratives (beside it: the plugin's ontology is a link to ../../nina-narratives),
#                            nina-personality-plugin, nina-plugins
#
# It refuses to run without them, or with one at another commit than ci.yml pins: a test that needs one skips itself
# when its variable is empty, and a run that prints only "ok" hides that (the car's tests skipped so on a maintainer's
# machine, unseen, until 29 Dec 2026). CGO_CFLAGS and CGO_LDFLAGS name metis-lang's runtime, as for any build of
# her core. Extra arguments after DEPS go to go test (e.g. -p=4; -run NAME). TESTS_JSON names where go test's JSON goes
# (default: a new temporary folder). CI runs this same script (ci.yml, job core).
set -u
here=$(cd "$(dirname "$0")/.." && pwd)
deps=${1:?"usage: ci/test.sh DEPS [go test flags]: DEPS holds CI's checkouts at its pins (see ci.yml)"}
shift
deps=$(cd "$deps" && pwd) || exit 2
pin() { sed -n "s/^ *$1: *\([0-9a-f]\{40\}\).*/\1/p" "$here/.github/workflows/ci.yml" | head -1; }
bad=0
for pair in nina-car-personality-plugin:PIN_CAR_PERSONALITY nina-narratives:PIN_NARRATIVES \
            nina-personality-plugin:PIN_LIVE_PERSONALITY nina-plugins:PIN_NINA_PLUGINS; do
  dir=${pair%%:*}; want=$(pin "${pair#*:}")
  have=$(git -C "$deps/$dir" rev-parse HEAD 2>/dev/null) || { echo "FAIL $deps/$dir: no checkout (ci.yml: ${pair#*:} $want)"; bad=1; continue; }
  [ "$have" = "$want" ] || { echo "FAIL $deps/$dir is at $have; ci.yml pins ${pair#*:} $want"; bad=1; }
done
[ -f "$deps/nina-car-personality-plugin/domains/ontology/port/her.rows" ] || {
  echo "FAIL the car personality's ontology link does not reach $deps/nina-narratives"; bad=1; }
[ "$bad" = 0 ] || exit 2
export CAR_PERSONALITY="$deps/nina-car-personality-plugin" LIVE_PERSONALITY="$deps/nina-personality-plugin" \
       NINA_PLUGINS="$deps/nina-plugins" GOWORK=off
json=${TESTS_JSON:-$(mktemp -d)/tests.json}
cd "$here/core" || exit 2
go vet -tags grpc ./... || { echo "FAIL go vet"; exit 1; }
rc=0
case " $*" in
*" -run"*|*" -test.run"*)   # some tests by name: as go runs them
  go test -json -count=1 -tags grpc "$@" ./... > "$json" || rc=$? ;;
*)   # carcore takes longer than the ten minutes of a package: its tests are dealt out to four processes (ci/shards.sh)
  go test -json -count=1 -tags grpc "$@" $(go list -tags grpc ./... | grep -v '/carcore$') > "$json" || rc=$?
  ../ci/shards.sh ./carcore "${SHARDS:-4}" "$json.carcore" -tags grpc || rc=$?
  cat "$json.carcore" >> "$json"; rm -f "$json.carcore" ;;
esac
python3 "$here/ci/skips.py" show "$json"
# outside CI (GitHub sets CI) a test the list skips for the runner's want may run here: said, not failed
where=; [ -n "${CI:-}" ] || where=--here
python3 "$here/ci/skips.py" check $where "$here/ci/skips.txt" "$json"; skips=$?
echo "go test: exit $rc; skips against ci/skips.txt: exit $skips; the run's JSON: $json"
[ "$rc" = 0 ] && [ "$skips" = 0 ]
