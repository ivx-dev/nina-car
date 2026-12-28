#!/usr/bin/env python3
"""Controls of her services tried again (mindretry.go, netwatch.go, the calendar's loop in agendacard.go): each fault below must turn its case red. The source is restored after
each. Run by hand, not by CI:

    cd core && CAR_PERSONALITY=... CGO_CFLAGS=... CGO_LDFLAGS=... python3 carcore/mindretry_controls.py [NAME-PART]

The car's case needs CAR_PERSONALITY (and nina-narratives beside it), or it skips and its faults are MISSED.
"""
import pathlib, subprocess, sys

here = pathlib.Path(__file__).resolve().parent
R, CORE, W, AG, CAL = here / "mindretry.go", here / "carcore.go", here / "netwatch.go", here / "agendacard.go", here / "calendar.go"
UNIT, CAR, NOKEY = "TestHerMindIsTriedAgainWithBackoff", "TestACarReachesHerMindWhenTheNetworkComesBack", "TestHerMindIsNotTriedWithoutAKey"
WAIT, CHANGE, KERNEL = "TestTheWaitAfterFailuresDoublesToAMinuteWithJitter", "TestAChangeOfTheNetworkTriesHerMindAtOnce", "TestTheKernelTellsOfANetworkChange"
CARCHANGE = "TestTheCarTriesHerMindWhenItsNetworkChanges"
CALCHANGE, CALWAIT = "TestAChangeOfTheNetworkReadsACalendarNotReachedAtOnce", "TestTheCalendarIsReadAgainSoonerAfterGoogleWasNotReached"
M = [
 (CORE, CAR, "the car does not try her mind again", 'connect: c.D.Mind.Connect,', 'connect: func(context.Context) error { return context.Canceled },'),
 (W, WAIT, "the wait does not double", "\t\td *= 2\n", "\t\td *= 1\n"),
 (W, WAIT, "the wait has no most", "min(d, retryMost)", "d"),
 (W, WAIT, "no jitter", "float64(min(d, retryMost)) * retryJitter()", "float64(min(d, retryMost))"),
 (R, UNIT, "her mind is not tried again after a failure", "\t\t\twait = retryWait(failures)\n", "\t\t\twait = time.Hour\n"),
 (R, NOKEY, "a missing key is tried too", 'case why == "" || why == noKeyWords:', 'case why == "":'),
 (R, CAR, "her status is not given time to say it", "m.connect(ctx) == nil && cleared(ctx, m)", 'm.connect(ctx) == nil && m.unreachable() == ""'),
 (R, UNIT, "every failed try is logged", "\t\t\tif failures == 0 {", "\t\t\tif true {"),
 (R, UNIT, "her mind is tried while reached", 'case why == "" || why == noKeyWords: // reached', 'case why == noKeyWords: // reached'),
 (R, CHANGE, "a change of the network is not heard", "\t\tcase <-m.changed:", "\t\tcase <-make(chan struct{}):"),
 (CORE, CARCHANGE, "the car gives her mind no watch", "}, changed: c.net.Changed()})", "}})"),
 (W, KERNEL, "the kernel's changes are not told", "\t\t\tw.tell()\n\t\t}\n\t}()", "\t\t}\n\t}()"),
 (W, KERNEL, "no group of the kernel's is joined", "Groups: netGroups}", "Groups: 0}"),
 (AG, CALCHANGE, "the calendar does not hear a change", "\t\t\t\tcase <-cal.changed:", "\t\t\t\tcase <-make(chan struct{}):"),
 (AG, CALCHANGE, "a change reads a calendar that was reached", "\t\t\t\t\tif failures > 0 {", "\t\t\t\t\tif true {"),
 (CAL, CALWAIT, "the calendar keeps its old waits", "\treturn retryWait(failures)\n", "\treturn 15 * time.Second << min(failures-1, 4)\n"),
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
ok, out = run("TestHerMind.*|TestACarReachesHerMind.*|TestACarWithNoKey.*|TestTheWaitAfter.*|TestAChangeOfTheNetwork.*|TestTheKernelTells.*|TestTheCarTriesHerMind.*|TestAChangeOfTheNetworkReads.*|TestTheCalendarIsReadAgain.*")
print("restored, the cases pass" if ok else "RESTORED SOURCE FAILS:\n" + out)
sys.exit(1 if missed or not ok else 0)
