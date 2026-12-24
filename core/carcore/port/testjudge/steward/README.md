# steward: a stand-in package that judges by the car's world

A package with no plugin and no host of its own. Its `host.yaml` says that it judges the deeds of `heating` on the
zones of the stand-in with things (`testthings/test-air`), and its readings are atoms of her car core's own
vocabulary of the car's world (`core/carcore/carworld`): which thing the deed is on, and where somebody sits. Her car
core loads it as it loads any judging package (`carworld.Load`) and answers its readings itself.

| The deed | The rear seat | What becomes of it |
|---|---|---|
| the driver's zone | anything | goes on to her director |
| the rear's zone | somebody sits there | not done, with its sentence: the rear is theirs to set |
| the rear's zone | empty, not known, or never told of | not done: no rule speaks, its judge "did not answer" |
| no zone said, or one it has no word for | anything | not done: what holds is no answer of its declaration |

**It is blunt on purpose: an empty rear and an unknown one are one to it.** No atom says that a seat is empty (the
contract keeps that difference in the provider, as the audience's reading), so a stand-in of two rules cannot let the
rear's air go on for an empty rear. A run that sees "the rear is empty and its air is refused" sees the stand-in, not
a fault.

Its readings are declared by families (the runtime's second form): of its zones exactly one holds, and somebody in
the rear holds or does not, by itself. Written as sets it would be their product, four sets; with three the driver's
own air was refused whenever somebody sat in the rear.

- `rules/build`: the built package, which is what a test build's `-judge` is given (and `carcore`'s `BenchJudges`).
- `build-rules.sh`: builds it (METISC: metis-lang's compiler; ONTOLOGY: the car personality's `domains/ontology`).
  A test build takes the build's own checksum as the certified one.

The warden beside it (`testjudge/warden`) is the other stand-in: its readings are its own host's words, answered by
the port's tests by hand, for the judging step itself. Her car core refuses to load it: she cannot tell its atoms.
