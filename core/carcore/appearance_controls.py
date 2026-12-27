#!/usr/bin/env python3
"""The controls of appearance_test.go (day and night from her settings page): each entry puts one fault into
appearance.go or settingspage.go and expects its case to fail. The source is restored afterwards. By hand, not in CI;
never two at once in one checkout. Exit 0 when every fault is seen.

    cd core && CAR_PERSONALITY=... CGO_CFLAGS=... CGO_LDFLAGS=... python3 carcore/appearance_controls.py [NAME-PART]

The door's cases need CAR_PERSONALITY (and nina-narratives beside it), or they skip and their faults are MISSED.
"""
import pathlib, subprocess, sys

here = pathlib.Path(__file__).resolve().parent
AP, PAGE, DOOR, CORE = here / "appearance.go", here / "settingspage.go", here / "pagedoor.go", here / "carcore.go"
M = [
 (AP, "TestAppearanceAutoByDefault", "the default is light", 'a := &appearance{path: path, tell: tell, choice: "auto"}', 'a := &appearance{path: path, tell: tell, choice: "light"}'),
 (AP, "TestAppearanceKeptAcrossHerStarts", "the choice is not read back", "if json.Unmarshal(b, &kept) == nil && appearanceChoices[kept.Choice] {", "if json.Unmarshal(b, &kept) == nil && false {"),
 (AP, "TestAppearanceKeptAcrossHerStarts", "the same choice is told again", "\t\tif was != asked.Choice {\n\t\t\ta.told()", "\t\tif _ = was; true {\n\t\t\ta.told()"),
 (AP, "TestAppearanceKeptAcrossHerStarts", "the file is readable by all", "os.WriteFile(tmp, append(b, '\\n'), 0o600)", "os.WriteFile(tmp, append(b, '\\n'), 0o644)"),
 (AP, "TestAppearanceRefusals", "a choice that is none is kept", "\t\tif !appearanceChoices[asked.Choice] {", "\t\tif false {"),
 (AP, "TestAppearanceRefusals", "a kept word that is none is taken", "== nil && appearanceChoices[kept.Choice] {", "== nil {"),
 (AP, "TestAppearanceNotKeptIsSaid", "a failed write is taken as kept", "\t\tif err := keep(a.path, asked.Choice); err != nil {", "\t\tif err := keep(a.path, asked.Choice); false && err != nil {"),
 (AP, "TestAppearanceSensesDayAndNight", "the same day is told again", "\tif word == a.daynight {", "\tif false {"),
 (AP, "TestAppearanceSensesDayAndNight", "another word is taken", '\tif word == "" {\n\t\treturn\n\t}', '\tif word == "" {\n\t\tword = mode\n\t}'),
 (PAGE, "TestAppearanceIsTheCarsOwnPath", "the path is sent to her panel", 'if route == "/api/appearance" && len(body) > 0 && p.look != nil {', "if false {"),
 (PAGE, "TestAppearanceIsTheCarsOwnPath", "the page is not told the event", '"personas": true, "appearance": true}', '"personas": true}'),
 (AP, "TestAppearanceSensesDayAndNight", "the state lacks day and night", 'return pageJSON(map[string]any{"choice": a.choice, "daynight": a.daynight})', 'return pageJSON(map[string]any{"choice": a.choice})'),
 (DOOR, "TestACarsDoorCarriesHerSettingsPageAlone", "a car's door is its owner's alone", "\t\tmode = 0o660", "\t\tmode = 0o600"),
 (DOOR, "TestACarsDoorCarriesHerSettingsPageAlone", "a car's door keeps its maker's group", "if err := os.Chown(made, -1, gid); err != nil {", "if err := os.Chown(made, -1, -1+0*gid); err != nil {"),
 (DOOR, "TestACarsDoorCarriesHerSettingsPageAlone", "a group that is none is let pass", "\t\tg, err := user.LookupGroup(d.group)\n\t\tif err != nil {", "\t\tg, err := user.LookupGroup(d.group)\n\t\tif g == nil {\n\t\t\tg = &user.Group{Gid: \"-1\"}\n\t\t}\n\t\tif false && err != nil {"),
 (CORE, "TestACarsDoorCarriesHerSettingsPageAlone", "a car's door carries every page", "\t\tif o.PagesGroup == \"\" {\n\t\t\tdoor = settingsDoor", "\t\tif true {\n\t\t\tdoor = settingsDoor"),
 (CORE, "TestInACarHerPagesHaveNoDoorButTheia", "a desktop's door is not every page's", "\t\tif o.PagesGroup == \"\" {\n\t\t\tdoor = settingsDoor", "\t\tif false {\n\t\t\tdoor = settingsDoor"),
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
ok, out = run("TestAppearance.*|TestACarsDoor.*|TestInACarHerPages.*")
print("restored, the cases pass" if ok else "RESTORED SOURCE FAILS:\n" + out)
sys.exit(1 if missed or not ok else 0)
