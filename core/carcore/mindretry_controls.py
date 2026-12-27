#!/usr/bin/env python3
"""Controls of her mind tried again (mindretry.go): each fault below must turn its case red. The source is restored after
each. Run by hand, not by CI:

    cd core && CAR_PERSONALITY=... CGO_CFLAGS=... CGO_LDFLAGS=... python3 carcore/mindretry_controls.py [NAME-PART]

The car's case needs CAR_PERSONALITY (and nina-narratives beside it), or it skips and its faults are MISSED.
"""
import pathlib, subprocess, sys

here = pathlib.Path(__file__).resolve().parent
R, CORE = here / "mindretry.go", here / "carcore.go"
UNIT, CAR, NOKEY = "TestHerMindIsTriedAgainWithBackoff", "TestACarReachesHerMindWhenTheNetworkComesBack", "TestHerMindIsNotTriedWithoutAKey"
M = [
 (CORE, CAR, "the car does not try her mind again", 'connect: c.D.Mind.Connect,', 'connect: func(context.Context) error { return context.Canceled },'),
 (R, UNIT, "the wait does not double", "if wait = 2 * wait; wait > mindMost {", "if wait = 1 * wait; wait > mindMost {"),
 (R, UNIT, "the wait has no most", "\t\t\t\twait = mindMost\n", ""),
 (R, NOKEY, "a missing key is tried too", 'case why == "" || why == noKeyWords:', 'case why == "":'),
 (R, CAR, "her status is not given time to say it", "m.connect(ctx) == nil && cleared(ctx, m)", 'm.connect(ctx) == nil && m.unreachable() == ""'),
 (R, UNIT, "every failed try is logged", "\t\t\tif !failing {", "\t\t\tif !failing || true {"),
 (R, UNIT, "her mind is tried while reached", 'case why == "" || why == noKeyWords: // reached', 'case why == noKeyWords: // reached'),
]

def run(case):
    r = subprocess.run(["go", "test", "-tags", "grpc,nosherpa", "-count=1", "-run", "^" + case + "$", "./carcore/"],
                       cwd=here.parent, capture_output=True, text=True)
    return r.returncode == 0, r.stdout + r.stderr

want = sys.argv[1] if len(sys.argv) > 1 else ""
missed = 0
for path, case, name, old, new in M:
    if want not in name and want not in case:
        continue
    src = path.read_text()
    assert src.count(old) == 1, f"{name}: the place is not found once in {path.name}"
    try:
        path.write_text(src.replace(old, new))
        ok, out = run(case)
    finally:
        path.write_text(src)
    missed += ok
    print(f"{'MISSED' if ok else 'SEEN  '} {case}: {name}", flush=True)
ok, out = run("TestHerMind.*|TestACarReachesHerMind.*|TestACarWithNoKey.*")
print("restored, the cases pass" if ok else "RESTORED SOURCE FAILS:\n" + out)
sys.exit(1 if missed or not ok else 0)
