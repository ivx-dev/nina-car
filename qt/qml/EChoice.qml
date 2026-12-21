// choice: one of a few options (round), or several (multi: boxes), each with its words; the card's value: the one
// chosen, or the chosen ones joined by commas, in their order
import QtQuick
import QtQuick.Controls.Basic

Flow {
    id: c
    property var d
    property var ctx
    property bool inRow
    spacing: 14
    objectName: ctx ? ctx.nameOf(d.name) : (d.name || "choice")
    readonly property var opts: (d.options || []).map(o => ({ text: o.text || o.value || "", value: o.value || "", on: !!o.on }))
    readonly property var chosen: {
        if (!ctx) return opts.filter(o => o.on).map(o => o.value);
        const v = ctx.value(d.name);
        return d.multi ? (v === "" ? [] : v.split(",")) : [v];
    }
    function pick(value, on) {
        if (!ctx) return;
        if (!d.multi) { ctx.set(d.name, value); return; }
        const now = chosen.filter(x => x !== value);
        if (on) now.push(value);
        ctx.set(d.name, opts.map(o => o.value).filter(x => now.indexOf(x) >= 0).join(","));
    }
    Repeater {
        model: c.opts
        AbstractButton {
            id: b
            required property var modelData
            objectName: c.objectName + ":" + modelData.value
            text: modelData.text
            checkable: true
            checked: c.chosen.indexOf(modelData.value) >= 0
            focusPolicy: Qt.StrongFocus
            onToggled: { c.pick(modelData.value, c.d.multi ? checked : true); checked = Qt.binding(() => c.chosen.indexOf(modelData.value) >= 0); }
            Keys.onReturnPressed: { toggle(); toggled(); }
            implicitWidth: row.implicitWidth
            implicitHeight: Math.max(22, row.implicitHeight)
            Row {
                id: row
                spacing: 6
                anchors.verticalCenter: parent.verticalCenter
                Rectangle {
                    width: 16; height: 16
                    radius: c.d.multi ? 3 : 8
                    anchors.verticalCenter: parent.verticalCenter
                    color: b.checked ? Theme.accent : "transparent"
                    border.color: b.checked ? Theme.accent : Theme.label
                    border.width: 1.5
                    Rectangle { visible: b.checked && !c.d.multi; anchors.centerIn: parent; width: 6; height: 6; radius: 3; color: "white" }
                    Label { visible: b.checked && !!c.d.multi; anchors.centerIn: parent; text: "✓"; color: "white"; font.pixelSize: 11 }
                }
                Label { text: b.text; color: Theme.text; font.pixelSize: Theme.font; anchors.verticalCenter: parent.verticalCenter }
            }
            FocusRing { r: 4 }
        }
    }
}
