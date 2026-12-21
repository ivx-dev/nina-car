// HeadButton: a card's control in its head (nina-ui.js .head a.open, button.close): a round glass button, a glyph or an icon
import QtQuick
import QtQuick.Controls.Basic

Button {
    id: b
    property string glyph: ""
    property string iconName: ""
    implicitWidth: 32
    implicitHeight: 32
    padding: 0
    focusPolicy: Qt.StrongFocus
    Keys.onReturnPressed: clicked()
    background: Rectangle {
        radius: 16
        color: b.down || b.hovered ? Theme.accent : Qt.rgba(0, 0, 0, 0.4)
        FocusRing { r: 16 }
    }
    contentItem: Item {
        Label {
            anchors.centerIn: parent
            visible: b.glyph !== ""
            text: b.glyph
            color: Theme.text
            font.pixelSize: 15
        }
        Image {
            anchors.centerIn: parent
            visible: b.iconName !== ""
            source: b.iconName ? "image://icon/" + b.iconName : ""
            sourceSize: Qt.size(18, 18)
        }
    }
}
