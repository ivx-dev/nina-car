# warden: a stand-in package that judges

A package with no plugin of its own that says in its `host.yaml` that it judges the deeds of `heating`
(nina-core `core/judge.go`; s-9421bfa0 `steps/step6-step.md`). The port's tests load it beside the stand-in with
things (`testthings/test-air`) and answer its readings: a deed on the driver's zone goes on, one on the rear is
referred, and with no zone said it may name one.

- `build-rules.sh`: `rules/build` (METISC: metis-lang's compiler; ONTOLOGY: the car personality's `domains/ontology`).
  The test takes the build's own checksum as the certified one.
