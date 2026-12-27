#!/usr/bin/env python3
"""Controls of her microphone by the array's echo reference (reference.go) and the car's levels (carLevels): each fault
below must build and turn its case red. The source is restored after each. Run by hand, not by CI:

    cd core && CGO_CFLAGS=... CGO_LDFLAGS=... python3 carcore/sound/reference_controls.py [NAME-PART]
"""
import pathlib, subprocess, sys

here = pathlib.Path(__file__).resolve().parent
R, S, CORE = here / "reference.go", here / "sound.go", here.parent / "carcore.go"
SPLIT, SHUT, BARGE, CAR = ("TestSplitKeepsTheSpeechAndMeasuresTheReference", "TestTheReferenceShutsHerMicrophoneOnlyWhileHerSoundPlays",
                           "TestAPersonWhoSpeaksOverHerIsHeardFromTheFirstSyllable", "TestTheCarHearsTheArraysTwoChannels")
LEVELS = "TestACarTellsAVoiceAsNinaLiveOnTheArray"
MUSIC, MUSICCAR = "TestMusicOutOfHerTurnShutsNothing", "TestTheCarHearsOverMusicOutOfHerTurn"
M = [
 (R, SPLIT, "the reference's channel is not the one named", "binary.LittleEndian.Uint16(in[at+2*ref:])", "binary.LittleEndian.Uint16(in[at+2*speech:])"),
 (R, SPLIT, "she hears the first channel whatever is named", "copy(mono[2*i:2*i+2], in[at+2*speech:at+2*speech+2])", "copy(mono[2*i:2*i+2], in[at:at+2])"),
 (R, SHUT, "the envelope begins loud", "\t\tr.env, r.begun = -120, true", "\t\tr.env, r.begun = 0, true"),
 (R, SHUT, "the envelope does not fall", "r.env = math.Max(dbfs(rms), r.env-refFall)", "r.env = math.Max(dbfs(rms), r.env-refFall/8)"),
 (R, BARGE, "the person never passes over her", "\tif n < bargeIn {", "\tif n < bargeIn+bargeOf {"),
 (R, BARGE, "the margin is the wrong way", "math.Max(g.env-bargeMargin, bargeFloor)", "math.Max(g.env+bargeMargin, bargeFloor)"),
 (R, BARGE, "her echo before the person passes too", "pass, g.held = g.held[first:], nil", "pass, g.held = g.held, nil"),
 (R, BARGE, "the held frames are dropped", "pass, g.held = g.held[first:], nil", "pass, g.held = g.held[len(g.held)-1:], nil"),
 (S, CAR, "the reference is not asked", "\t\t\tpass, shut = by.frame(buf, refRMS, shut)", "\t\t\tpass, shut = by.frame(buf, refRMS*0, shut)"),
 (S, CAR, "with a reference the times still shut it", "if ref >= 0 && !s.c.Duplex {", "if ref >= 0 && !s.c.Duplex && false {"),
 (R, MUSIC, "music out of her turn shuts her microphone", "\tif !heard || !hers {", "\tif !heard {"),
 (S, MUSICCAR, "her turn is not given to the gate", "pass, shut = by.frame(buf, refRMS, shut)", "pass, shut = by.frame(buf, refRMS, true || shut)"),
 (CORE, LEVELS, "the car's VAD mode is not set", "cfg.Audio.VADMode, cfg.Audio.Hang, cfg.Audio.MinLevel, cfg.Audio.MaxUtt = 3,", "cfg.Audio.VADMode, cfg.Audio.Hang, cfg.Audio.MinLevel, cfg.Audio.MaxUtt = cfg.Audio.VADMode,"),
 (CORE, LEVELS, "the barge by level without the reference", "\tif ref {\n\t\tcfg.Audio.Barge", "\tif ref || true {\n\t\tcfg.Audio.Barge"),
]

def run(case):
    pkg = "./carcore/" if case == LEVELS else "./carcore/sound/"
    r = subprocess.run(["go", "test", "-tags", "grpc,nosherpa", "-count=1", "-run", "^" + case + "$", pkg],
                       cwd=here.parent.parent, capture_output=True, text=True)
    return r.returncode == 0, r.stdout + r.stderr

def builds(case):
    pkg = "./carcore/" if case == LEVELS else "./carcore/sound/"
    return subprocess.run(["go", "test", "-tags", "grpc,nosherpa", "-c", "-o", "/dev/null", pkg],
                          cwd=here.parent.parent, capture_output=True, text=True).returncode == 0

want = sys.argv[1] if len(sys.argv) > 1 else ""
missed = 0
for path, case, name, old, new in M:
    if want not in name and want not in case:
        continue
    src = path.read_text()
    assert src.count(old) == 1, f"{name}: the place is not found once in {path.name}"
    try:
        path.write_text(src.replace(old, new))
        built = builds(case)
        ok, out = run(case) if built else (True, "")
    finally:
        path.write_text(src)
    missed += ok
    print(f"{'NO BUILD' if not built else 'MISSED  ' if ok else 'SEEN    '} {case}: {name}", flush=True)
ok = all(run(c)[0] for c in (SPLIT, SHUT, BARGE, CAR, LEVELS, MUSIC, MUSICCAR))
print("restored, the cases pass" if ok else "RESTORED SOURCE FAILS")
sys.exit(1 if missed or not ok else 0)
