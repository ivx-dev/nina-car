// field: a text, number, URL or secret field, or a choice from a list (select, or options): its value is the card's
// (ctx.value), what the person types the card's at once (ctx.set), kept through the card's redraws
import QtQuick
import QtQuick.Controls.Basic

Item {
    id: f
    property var d
    property var ctx
    property bool inRow
    readonly property bool select: d.type === "select" || (d.options || []).length > 0
    readonly property var opts: (d.options || []).map(o => ({ text: o.text || o.value || "", value: o.value || "" }))
    implicitWidth: select ? Math.max(160, combo.implicitWidth) : d.type === "number" ? 110 : 200
    implicitHeight: Theme.control

    TextField {
        id: input
        visible: !f.select
        enabled: !f.select
        objectName: f.select ? "" : (f.ctx ? f.ctx.nameOf(d.name) : d.name || "field")
        anchors.fill: parent
        text: f.ctx ? f.ctx.value(d.name) : (d.value || "")
        placeholderText: d.placeholder || ""
        placeholderTextColor: Qt.rgba(1, 1, 1, 0.45)
        echoMode: d.type === "secret" ? TextInput.Password : TextInput.Normal
        maximumLength: d.max_length > 0 ? d.max_length : 32767
        inputMethodHints: d.type === "number" ? Qt.ImhFormattedNumbersOnly : d.type === "url" ? Qt.ImhUrlCharactersOnly : Qt.ImhNone
        color: Theme.text
        font.pixelSize: Theme.font
        leftPadding: 10; rightPadding: 10; topPadding: 7; bottomPadding: 7
        selectByMouse: true
        onTextEdited: if (f.ctx) f.ctx.set(d.name, text)
        background: Rectangle {
            radius: Theme.radius
            color: Theme.field
            border.color: input.activeFocus ? Theme.focus : Theme.fieldBorder
        }
    }

    ComboBox {
        id: combo
        visible: f.select
        enabled: f.select
        objectName: f.select ? (f.ctx ? f.ctx.nameOf(d.name) : d.name || "field") : ""
        anchors.fill: parent
        model: f.opts
        textRole: "text"
        valueRole: "value"
        function idx() {
            const v = f.ctx ? f.ctx.value(d.name) : (d.value || "");
            const i = f.opts.findIndex(o => o.value === v);
            return i < 0 ? 0 : i;
        }
        // the card's value, always: a choice made is the card's at once, and the index follows it again
        currentIndex: idx()
        function choose(i) {
            if (f.ctx && i >= 0) f.ctx.set(d.name, f.opts[i].value);
            currentIndex = Qt.binding(() => idx());
        }
        font.pixelSize: Theme.font
        focusPolicy: Qt.StrongFocus
        onActivated: (i) => choose(i)
        function probeSet(v) { choose(f.opts.findIndex(o => o.value === String(v))); }
        contentItem: Label {
            leftPadding: 10
            rightPadding: 30
            text: combo.displayText
            color: Theme.text
            verticalAlignment: Text.AlignVCenter
            elide: Text.ElideRight
        }
        indicator: Label { x: combo.width - width - 11; anchors.verticalCenter: parent.verticalCenter; text: "⌄"; color: Theme.label }
        background: Rectangle {
            radius: Theme.radius
            color: Theme.field
            border.color: combo.activeFocus ? Theme.focus : Theme.fieldBorder
        }
    }
}
