# A persona package for the car: the marketplace's first data package

**Status: a proposal for s-95a9fc30** (the car's marketplace), from s-8e88dea6 step 2. Made by
`nina-car-persona-pack ID SRC DST` (ID: its number in IVX's ledger, written into the manifest) from a persona plugin of nina-plugins (`personas/persona-NAME`). Read by nina-car-core
(`-personas DIRS`, `carcore/personas.go`).

**Since 26 December 2026 the car hears the name itself** (`carcore/wake.go`), so a package without `wake/` is a persona
that only a hand can wake; the reasons below for leaving it out are of before that. The other road needs no package and
no number for each: the car takes nina-plugins' folder `personas/` as it is, at the commit `PIN_NINA_PLUGINS` of
`.github/workflows/ci.yml`, wake words with it, and names it with `-personas` (`carcore/personas.go`). Which of the two an
image takes is not decided here.

## What it is

A persona stands in for Nina for a while: another face, voice and character. Her rules underneath stay her default
personality's (s-3e1e6e3d), whoever stands in. Which persona is here is the owner's setting, a panel action
(`persona NAME`) that any other standing is refused.

A persona package is **data only**: no module, no view, no system part, no executable, no model.

## Its files

| Path | What it is | Read by |
|---|---|---|
| `plugin.yaml` | the manifest: `name: persona-NAME`, `kind: persona`, `version`, `targets: [ivx]`, `provides: {persona: NAME}` | the marketplace, the core's registry |
| `persona.yaml` | the persona: `name`, `said`, `stands_in: true`, `names`, `voice: {default, alternative}`, `character`, `temperament`, `face`, `attires`, `credit` | nina-core `personas.Load` |
| `persona.md` | its character, with the slots `{{premises.intro}}`, `{{premises.caring}}`, `{{premises.practical}}` the car fills; any other slot refuses the persona by name | the core: her system prompt, with the car's rules under it |
| `temperament.yaml` | its moods | the core (her temperament) |
| `ontology.yaml` | its tie to her ontology: `provides: {persona: [agent]}` | the catalog's checks |
| `CREDIT.md` | where its face comes from, and its terms | people; shown in her settings |
| `<face>/{neutral,talk-a,talk-b,blink,smile,depth}.webp` | one folder per attire (`face`, `face-work`…): the frames her face view draws. `neutral` is required | the Qt view (`FaceView.qml`), the same six frames as Nina's own faces |

The packer refuses everything else: any other file or folder, a symlink, a face without `neutral.webp`, a manifest with
a module, view, system or process part, and a package past 8 MiB (a persona of three attires is 1.4 MB today).

**Left out by design:**
- `wake/` (a 0.4 MB onnx classifier, and `persona.yaml`'s `wake:` key). The car spots no wake word locally, and a model
  is not data. If IVX grants local capture, a persona's wake word would come back as a model package of its own,
  reviewed as code, never inside a data package.

## The five listed today, packed

Measured on nina-plugins b90d57d, each package loading again as the same persona:

| Package | Version | Bytes | Faces |
|---|---|---|---|
| persona-elio | 0.2.2 | 1,359,243 | face, face-formal, face-work |
| persona-juliette | 0.1.1 | 539,361 | face |
| persona-silas | 0.1.1 | 653,817 | face |
| persona-solenne | 0.1.1 | 698,661 | face |
| persona-teodor | 0.1.1 | 695,637 | face |

## For s-95a9fc30 to decide

1. **Where installed packages live** (one read-only folder per package). The core takes any list of folders; the image
   passes it with `-personas`.
2. **Whether `targets` names `ivx` alone.** That's what the packer writes today. Or should one package serve Live and
   the car, with the car ignoring the `wake` folder? A shared package would carry a model the car never runs, so I
   propose a package per target.
3. **Signing and review.** A data package has no code, so its review is its content: the faces' terms (`CREDIT.md`)
   and the character text. The packer's refusals are the mechanical part.
4. **Nina's face styles** (graphite, contact, inkblue…, nina-car `assets/personas`) stay hers, in the image. They are
   not persona packages: they don't stand in, they're her looks.
