#!/usr/bin/env python3
"""The controls of vss_test.go (the Databroker client): each entry puts one fault into vss.go and expects its case to
fail. The source is restored afterwards. By hand, not in CI; never two at once in one checkout. Exit 0 when every
fault is seen.

    cd core && python3 carcore/vss/vss_controls.py [NAME-PART]
"""
import pathlib, subprocess, sys

here = pathlib.Path(__file__).resolve().parent
V = here / "vss.go"
M = [
 (V, "TestPublishGoesToItsPathWithTheToken", "the token is not sent", 'return metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+l.token)', 'return metadata.AppendToOutgoingContext(ctx, "x-unused", "")'),
 (V, "TestPublishGoesToItsPathWithTheToken", "the value is published at another path", "Signal: &kuksa.SignalID_Path{Path: path}", "Signal: &kuksa.SignalID_Path{Path: value}"),
 (V, "TestNoTokenSendsNone", "an empty token is sent", 'if l.token == "" {\n\t\treturn ctx', 'if false {\n\t\treturn ctx'),
 (V, "TestHeardWhileFreshThenGone", "a value is kept past Fresh", " || l.now().Sub(h.at) > Fresh", ""),
 (V, "TestHeardWhileFreshThenGone", "a path with no value is handed on", "if v == nil || v.GetTypedValue() == nil {", "if false {"),
 (V, "TestFromEnv", "no broker is taken for one", 'return to, to.Address != ""', "return to, true"),
 (V, "TestEveryReadingOfAPathAValueOrWhyThereIsNone", "the datapoint's own time is not taken", "taken = ts.AsTime()", "_ = ts"),
 (V, "TestEveryReadingOfAPathAValueOrWhyThereIsNone", "a path with no value is not told", "tell(path, Reading{Heard: at, Taken: at, Absent: NoValue})", "_ = at"),
 (V, "TestEveryReadingOfAPathAValueOrWhyThereIsNone", "a stale path is told again and again", 'if r.Absent != "" && last[path] == r.Absent {', "if false {"),
 (V, "TestEveryReadingOfAPathAValueOrWhyThereIsNone", "a denied path is told disconnected", "case codes.PermissionDenied, codes.Unauthenticated:", "case codes.Unauthenticated:"),
 (V, "TestEveryReadingOfAPathAValueOrWhyThereIsNone", "Listen hands on an absence", 'if r.Absent == "" && each != nil {', "if each != nil {"),
]

def run(case):
    r = subprocess.run(["go", "test", "-count=1", "-run", f"^{case}$", "./carcore/vss/"],
                       cwd=here.parent.parent, capture_output=True, text=True)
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
    seen = not ok
    missed += not seen
    print(f"{'SEEN  ' if seen else 'MISSED'} {case}: {name}", flush=True)
ok, out = run("Test.*")
print("restored, the cases pass" if ok else "RESTORED SOURCE FAILS:\n" + out)
sys.exit(1 if missed or not ok else 0)
