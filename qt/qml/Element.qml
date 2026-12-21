// Element: one element of her catalog (nina-ui.js CATALOG; panel.v1 Element, a oneof: its one key), drawn by the
// component of its kind (E<Kind>.qml). ctx: the card's values and acts (PluginCard, PrefsCard): value(name),
// set(name, text), act(Act), plugin, and the names its controls go by (nameOf(name), buttonName(text, what): the
// suite's, nina-testing tests/qt/qt.mjs). In a row (inRow) a field, a slider and words take the room left.
import QtQuick
import QtQuick.Layouts

Loader {
    id: el
    required property var e
    property var ctx: null
    property bool inRow: false
    readonly property var kinds: ["row", "field", "slider", "toggle", "choice", "switch", "button", "note", "warn",
        "heading", "text", "list", "pill", "empty", "image", "code"]
    readonly property string kind: {
        if (!e) return "";
        for (const k in e) if (kinds.indexOf(k) >= 0) return k;
        return "";
    }
    readonly property var d: kind ? (e[kind] || {}) : null
    Layout.fillWidth: inRow && (kind === "slider" || kind === "text" || (kind === "field" && d.type !== "number"))
    Layout.alignment: Qt.AlignVCenter
    Component.onCompleted: {
        if (!kind) { console.warn("not an element of her catalog:", e ? Object.keys(e)[0] : e); return; }
        setSource("E" + kind[0].toUpperCase() + kind.slice(1) + ".qml", { d: d, ctx: ctx, inRow: inRow });
    }
}
