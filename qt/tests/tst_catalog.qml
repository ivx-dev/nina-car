// her catalog: every element of panel.v1's Element drawn by its component, with its name
import QtQuick
import QtTest
import Nina

TestCase {
    id: tc
    name: "Catalog"
    when: windowShown
    visible: true // a TestCase is not drawn by itself: its cards are, to be tapped
    width: 700; height: 900

    property var acts: []
    property var vals: ({})
    function init() { vals = { f: "typed", sel: "y", s: "0.5", t: "true", c: "b", m: "a,c" }; acts = []; }
    function value(n) { return vals[n] !== undefined ? vals[n] : ""; }
    function set(n, v) { const x = Object.assign({}, vals); x[n] = v; vals = x; }
    function act(a) { acts = acts.concat([a]); }
    readonly property string plugin: "test"

    readonly property var all: [
        { row: { label: "A row", items: [{ field: { name: "f", type: "text" } }, { text: { text: "its words" } }] } },
        { field: { name: "n", type: "number", value: "3" } },
        { field: { name: "sel", type: "select", value: "y", options: [{ value: "x", text: "ex" }, { value: "y", text: "why" }] } },
        { slider: { name: "s", min: 0, max: 1, step: 0.1 } },
        { toggle: { name: "t" } },
        { choice: { name: "c", options: [{ value: "a", text: "A" }, { value: "b", text: "B" }] } },
        { choice: { name: "m", multi: true, options: [{ value: "a" }, { value: "b" }, { value: "c" }] } },
        { switch: { on: true, label: "Narration", act: { path: "/ui/narr" } } },
        { button: { text: "Save", act: { path: "/ui/save", args: [{ key: "k", value: "v" }] } } },
        { note: { text: "a note", error: true } },
        { warn: { text: "it leaves the device" } },
        { heading: { text: "Its part" } },
        { text: { text: "words" } },
        { list: { items: [{ at: "1797839408", what: "first", text: "its words", mark: "chosen" }, { what: "second", mark: "over", button: { text: "Remove", ghost: true, act: { path: "/ui/rm" } } }] } },
        { pill: { text: "open", state: "open" } },
        { empty: {} },
        { image: { src: "data:image/png;base64,iVBORw0KGgo=", alt: "a picture" } },
        { code: { event: "pairing" } }
    ]

    Column {
        id: col
        width: 680
        Repeater {
            model: tc.all
            Element { required property var modelData; e: modelData; ctx: tc; width: col.width }
        }
    }

    function item(name) { const x = findChild(col, name); verify(x, "no " + name); return x; }

    function test_everyElementWithItsName() {
        for (const n of ["f", "n", "sel", "s", "t", "c:a", "c:b", "m:a", "m:b", "m:c", "Narration", "Save", "note", "warn",
                         "heading:Its part", "text", "list", "item:first", "item:second", "Remove", "pill:open", "empty",
                         "image", "code:pairing"])
            item(n);
    }
    function test_valuesFromTheCard() {
        compare(item("f").text, "typed");
        compare(item("sel").currentValue, "y");
        compare(item("t").checked, true);
        compare(item("c:b").checked, true);
        compare(item("c:a").checked, false);
        compare(item("m:a").checked, true);
        compare(item("m:b").checked, false);
        compare(item("m:c").checked, true);
        compare(item("Narration").checked, true);
        compare(item("empty").text, "Nothing yet.");
        verify(!item("code:pairing").visible, "no code before its event");
    }
    function test_changesAreTheCards() {
        item("t").toggle(); item("t").toggled();
        compare(vals.t, "false");
        item("c:a").toggle(); item("c:a").toggled();
        compare(vals.c, "a");
        item("m:b").toggle(); item("m:b").toggled();
        compare(vals.m, "a,b,c"); // in the options' order
        item("m:a").toggle(); item("m:a").toggled();
        compare(vals.m, "b,c");
        item("sel").probeSet("x");
        compare(vals.sel, "x");
        item("s").probeSet(0.3);
        compare(vals.s, "0.3");
    }
    function test_actsAreTold() {
        acts = [];
        mouseClick(item("Save"));
        compare(acts.length, 1);
        compare(acts[0].path, "/ui/save");
        mouseClick(item("Remove"));
        compare(acts[1].path, "/ui/rm");
    }
}
