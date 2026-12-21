// slider: a value on a scale, its number beside it
import QtQuick
import QtQuick.Controls.Basic
import QtQuick.Layouts

RowLayout {
    id: r
    property var d
    property var ctx
    property bool inRow
    spacing: 6
    Slider {
        id: s
        objectName: r.ctx ? r.ctx.nameOf(d.name) : (d.name || "slider")
        Layout.fillWidth: true
        from: d.min || 0
        to: d.max === undefined ? 1 : d.max
        stepSize: d.step || 0
        function cardValue() { return Number(r.ctx ? r.ctx.value(d.name) : (d.value || 0)); }
        value: cardValue()
        focusPolicy: Qt.StrongFocus
        // moved: the card's value at once, and the slider follows the card's again
        function take(v) {
            if (r.ctx) r.ctx.set(d.name, String(Math.round(v * 1e6) / 1e6));
            value = Qt.binding(() => cardValue());
        }
        onMoved: take(value)
        function probeSet(v) { take(Number(v)); }
        palette.dark: Theme.accent
        FocusRing {}
    }
    Label {
        objectName: (r.ctx ? r.ctx.nameOf(d.name) : (d.name || "slider")) + ":val"
        text: String(Math.round(s.value * 1e6) / 1e6)
        color: Theme.text
        horizontalAlignment: Text.AlignRight
        Layout.preferredWidth: 46
        font.features: { "tnum": 1 }
    }
}
