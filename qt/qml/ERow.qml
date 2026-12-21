// row: a line of a form: its label (110 px), then its elements
import QtQuick
import QtQuick.Controls.Basic
import QtQuick.Layouts

RowLayout {
    property var d
    property var ctx
    property bool inRow
    spacing: Theme.gap
    Label {
        visible: !!d.label
        text: d.label || ""
        color: Theme.label
        font.pixelSize: Theme.font * 0.92
        Layout.preferredWidth: Theme.labelWidth
        Layout.alignment: Qt.AlignVCenter
        wrapMode: Text.Wrap
    }
    Repeater {
        model: d.items || []
        Element { required property var modelData; e: modelData; ctx: parent ? parent.ctx : null; inRow: true }
    }
}
