#!/usr/bin/env python3
"""The controls of daynight_test.go (DayNightMode from the sun): each entry puts one fault into daynight.go and expects
its case to fail. The source is restored afterwards. By hand, not in CI; never two at once in one checkout. Exit 0 when
every fault is seen.

    cd core && python3 carcore/daynight/daynight_controls.py [NAME-PART]
"""
import pathlib, subprocess, sys

here = pathlib.Path(__file__).resolve().parent
DN, PR = here / "daynight.go", here / "provider.go"
M = [
 (DN, "TestWinterDay", "the hour angle's sign is flipped", "ha := (solar/4 - 180)", "ha := (180 - solar/4 + 90)"),
 (DN, "TestSummerDay", "the declination's sign is flipped", "decl := 0.006918 - 0.399912*math.Cos(g)", "decl := -0.006918 + 0.399912*math.Cos(g)"),
 (DN, "TestNorthMidsummerAndMidwinter", "the horizon is the geometric one, far below", "const Horizon = -0.833", "const Horizon = -6"),
 (DN, "TestWinterDay", "the longitude is taken west-positive", "eqtime + 4*lon", "eqtime - 4*lon"),
 (DN, "TestDayLine", "the longitude is clipped short of the day line", "eqtime + 4*lon", "eqtime + 4*math.Max(-170, math.Min(170, lon))"),
 (DN, "TestHysteresisNearSunset", "the hysteresis is removed", "if t.Sub(j.since) < hold {", "if false {"),
 (DN, "TestHysteresisNearSunset", "a wobble back does not start the hold anew", "\tif sun == j.mode {\n\t\tj.pending = \"\"", "\tif sun == j.mode {\n\t\t_ = 0"),
 (DN, "TestNoFix", "the observer's area is not a fallback", "\tcase area.Valid():\n\t\tat = area\n", ""),
 (DN, "TestNoFix", "before any value it is day", "\t\treturn Night\n\t}\n\treturn j.mode", "\t\treturn Day\n\t}\n\treturn j.mode"),
 (DN, "TestNoFix", "neither source clears the mode", "\t\tj.pending = \"\"\n\t\treturn j.Now(), false", "\t\tj.mode = \"\"\n\t\treturn j.Now(), false"),
 (PR, "TestProviderPublishesEveryTickNightFirst", "it publishes only at a change", "if err := s.Publish(ctx, m); err != nil {", "if err := error(nil); m != last && err != nil {"),
 (PR, "TestProviderSaysAChangeOnce", "a change is said at every tick", "if m != last {", "if m != last || true {"),
 (PR, "TestProviderAsksTheAreaOnlyWithoutAFix", "the area is asked at every tick", "(asked.IsZero() || now.Sub(asked) >= AreaEvery)", "(asked.IsZero() || now.Sub(asked) >= 0)"),
 (PR, "TestProviderAsksTheAreaOnlyWithoutAFix", "the area is asked with a fix too", "if !fix.Valid() && (", "if ("),
 (PR, "TestProviderTriesAgainAfterAFailure", "a failed publish is not said", "s.Failed(err)", "_ = err"),
]

def run(case):
    r = subprocess.run(["go", "test", "-count=1", "-run", f"^{case}$", "./carcore/daynight/"],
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
