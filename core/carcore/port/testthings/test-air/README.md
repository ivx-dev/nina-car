# test-air: a stand-in plugin with things

A plugin whose state has several things (three zones of air), each with two settings, for the port's tests of
"which thing a deed is about" and what each thing is (`kind:`, a type of its port) (s-9421bfa0 steps/step5-zone.md, step5-zone-revisor.md). It has no node: the tests
answer its calls. Its model is written as `.proto` by hand, in the form the car's plugins are generated in, and is in
a folder of its own so that `testdata` stays a record with one plugin.

- `gen.sh PROTO`: `nina/messages.binpb` and `nina/bounds.options`. PROTO: a folder with
  `system/ivx_plugin/ivx_plugin.proto` (the radio stand-in's `node/proto` after its `gen.sh`).
- `build-rules.sh`: `nina/rules/build` (METISC, ONTOLOGY as for the radio stand-in), then
  `nina-plugin-check -write`.
