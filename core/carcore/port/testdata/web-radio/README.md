# A plugin for the test of Nina's port

Not a radio: it has the operations and states of the car's web radio, and makes no sound. What a "station" does is
fixed by its name (`node/apps/WebRadioPlugin/impl/WebRadioPlugin_handlers.cc`), so a test can ask for each course of a deed.

| Folder | |
|---|---|
| `plugin.yaml`, `nina/` | what an installed plugin brings for her. `messages.binpb` and `bounds.options` come from `node/gen.sh`, `rules/build` from `build-rules.sh`, its `sha256` from `go run ./cmd/nina-plugin-check -write DIR`, which also says what is wrong with a plugin's folder |
| `node/` | its process: a Theia node, from `theia init --kind plugin`, its view left out |

The tests of `port` need none of it built. The live tests (`go test ./carcore -run PortLive`) need the process and Theia's
supervisor, and are skipped without them:

```sh
# beside each other: this folder's node/ as radio/, Theia as theia/ (main, with Artheia in theia/artheia)
cd radio && THEIA_ROOT=../theia ./gen.sh       # artheia, nanopb 0.4.9.1 and protoc on the path
bazel build //apps/... @pero_theia//platform/supervisor/main:supervisor
export PORT_PLUGIN=$PWD/bazel-bin/apps/WebRadioPlugin/main/web_radio
export PORT_SUPERVISOR=$PWD/bazel-bin/external/pero_theia+/platform/supervisor/main/supervisor
```

`gen.sh` writes `nina/` beside itself: copy its two files here when the messages change.
