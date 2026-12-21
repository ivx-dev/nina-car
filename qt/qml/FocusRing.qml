// FocusRing: a control's focus, seen (a rotary binding moves through her cards and controls: nina-qt, IVX)
import QtQuick

Rectangle {
    property real r: Theme.radius
    anchors.fill: parent
    anchors.margins: -3
    radius: r + 3
    color: "transparent"
    border.width: 2
    border.color: Theme.focus
    visible: parent.activeFocus
}
