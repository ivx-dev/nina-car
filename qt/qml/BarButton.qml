// BarButton: a round button of her top bar (nina-card.js .toggles button): an icon or a word; on: lit
import QtQuick
import QtQuick.Controls.Basic

Button {
    id: b
    property string glyph: ""
    property string label: ""
    property bool on: false
    implicitHeight: 34
    implicitWidth: label ? Math.max(34, t.implicitWidth + 22) : 34
    padding: 0
    focusPolicy: Qt.StrongFocus
    Keys.onReturnPressed: clicked()
    Keys.onEnterPressed: clicked()
    background: Rectangle {
        radius: 17
        color: b.down ? Theme.press : b.on ? Theme.accent : Qt.rgba(0, 0, 0, 0.35)
        border.color: Qt.rgba(1, 1, 1, 0.22)
        FocusRing { r: 17 }
    }
    contentItem: Item {
        Image { visible: !!b.glyph; anchors.centerIn: parent; source: b.glyph ? "image://icon/" + b.glyph : ""; sourceSize: Qt.size(18, 18) }
        Label { id: t; visible: !!b.label; anchors.centerIn: parent; text: b.label; color: Theme.text; font.pixelSize: Theme.font * 0.9 }
    }
}
