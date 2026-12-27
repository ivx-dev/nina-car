#!/usr/bin/env python3
"""The controls of software_test.go (the car's software from her settings page): each entry puts one fault into
software.go or settingspage.go and expects its case to fail. The source is restored afterwards. By hand, not in CI;
never two at once in one checkout. Exit 0 when every fault is seen.

    cd core && CGO_CFLAGS=... CGO_LDFLAGS=... python3 carcore/software_controls.py [NAME-PART]
"""
import pathlib, subprocess, sys

here = pathlib.Path(__file__).resolve().parent
SW, PAGE = here / "software.go", here / "settingspage.go"
M = [
 (SW, "TestSoftwareState", "a field of UCM's is not passed on", '"checked_at": s.GetCheckedAt(), ', ""),
 (SW, "TestSoftwareState", "a step is said in another word", '"up_to_date",', '"up-to-date",'),
 (SW, "TestSoftwareParkedPassedAlong", "parked is said without her word", "if yes, known := parked(); known {", "if yes, _ := parked(); true {"),
 (SW, "TestSoftwareParkedPassedAlong", "not parked is said as parked", 'state["parked"] = yes', 'state["parked"] = true'),
 (SW, "TestSoftwareCheck", "a check is sent as an install", "r, err = ucm.check(ctx)", 'r, err = ucm.install(ctx, "")'),
 (SW, "TestSoftwareInstallAccepted", "the release is not passed on", "ucm.install(ctx, asked.Release)", 'ucm.install(ctx, "")'),
 (SW, "TestSoftwareInstallRefused", "UCM's reason is swallowed", '"reason": r.GetReason()}', '"reason": ""}'),
 (SW, "TestSoftwareUcmSilent", "UCM's silence is taken for a state",
  'return refusal(503, "the update service does not answer")\n\t\t}\n\t\tstep', '_ = err\n\t\t}\n\t\tstep'),
 (PAGE, "TestSoftwareIsTheCarsOwnPath", "the path is sent to her panel",
  'if route == "/api/software" && len(body) > 0 && p.ucm != nil {', "if false {"),
]

def run(case):
    r = subprocess.run(["go", "test", "-tags", "grpc,nosherpa", "-count=1", "-run", f"^{case}$", "./carcore/"],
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
    seen = not ok
    missed += not seen
    print(f"{'SEEN  ' if seen else 'MISSED'} {case}: {name}", flush=True)
ok, out = run("TestSoftware.*")
print("restored, the cases pass" if ok else "RESTORED SOURCE FAILS:\n" + out)
sys.exit(1 if missed or not ok else 0)
