# A person's package for the car

A person who can stand in for Nina (another face, voice and character; her rules underneath stay her own) is a plugin of the car:
`ivx-plugin-persona-NAME`, installed, updated and removed on the marketplace's page as any other. It is **files alone**: nothing in it
runs, shows a view, has a user or a right. One package fits every car. Who is here is the owner's choice, on her settings page.

## Make one

1. **The folder**, `persona-NAME`, as nina-plugins has its `personas/` (NAME: one word, small letters):

   | File | What it is |
   |---|---|
   | `plugin.yaml` | `name: persona-NAME`, `version: 0.1.0`, `kind: persona`, `category: persons`, `provides: {persona: NAME}`; `description`: who it is, the credit and the terms, in 199 bytes at most: the marketplace shows it |
   | `persona.yaml` | `name`, `said`, `stands_in: true`, `names` (what it answers to), `voice: {default, alternative}` (voices of her voice model), `character: persona.md`, `temperament: temperament.yaml`, `face: face`, `wake: wake/wake.yaml`, `credit`; `attires: {weekend: face, work: face-work}` if it has more faces than one |
   | `persona.md` | its character. The car fills `{{premises.intro}}`, `{{premises.caring}}` and `{{premises.practical}}`; any other slot is refused. It never says that it is Nina |
   | `temperament.yaml`, `ontology.yaml` | its moods, and `provides: {persona: [agent]}` |
   | `CREDIT.md` | where the face and the wake word come from, and their terms |
   | `face/` | `neutral.webp` (needed), `talk-a`, `talk-b`, `blink`, `smile`, `depth`: 4:5, the head in the middle |
   | `wake/` | `wake.yaml` (`model: NAME.onnx`, `threshold`) and that model. Without them its name does not wake it, only a hand |
   | `avatar.webp` | its small picture, 128 x 128, 16 KiB at most. Without it the packer makes one of the face (it needs `cwebp`, of the package `webp`) |

2. **A number** from IVX's ledger (ivx `manifests/addresses.yaml`), its `id`, for good.
3. **Pack it**, from `core/` of this repository: `go run ./cmd/nina-car-persona-pack ID SRC DST` writes the car's folder DST (called `persona-NAME`), with the
   id, `targets: [ivx]` and the small picture. `-about TEXT` gives the description if SRC has none.
4. **Check it**: `go run ./cmd/nina-car-persona-pack -check DST`. It refuses what a person's package may not have: a file that can be
   run, a link, a file of another kind, more than 8 MiB, a manifest with a view, system part or process, an unknown slot, no credit. Her core in the car
   makes the same check of what is installed, and leaves out what it refuses.
5. **Publish it**: the folder as an rpm (`noarch`, below `/usr/share/ivx/plugins`), then ivx-hmi's `market/release.py plugin --machine any -o OUT PACKAGE.rpm`,
   signed and listed as every plugin (ivx-hmi `market/README.md`). The listing takes name, description, category and small picture from the package.

A changed package has a higher `version`: the car takes nothing older or equal.

## In the car

Her core finds the persons in the folders of the car's plugins and looks at them each second (`carcore/personas.go`): one that is installed can be chosen about two
seconds later, one that is removed is gone. If that one was here, or its update is broken, Nina is here at once; the choice is kept, so it is here
again when it is installed again. Of two with one name the first is taken: those that `-personas` names, then the image's, then the installed, by the folder's name.
