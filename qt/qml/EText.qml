// text: words in a row, after its controls
import QtQuick
import QtQuick.Controls.Basic

Label {
    property var d
    property var ctx
    property bool inRow
    objectName: "text"
    text: d.text || ""
    color: Theme.text
    opacity: 0.75
    font.pixelSize: Theme.font * 0.92
    wrapMode: Text.Wrap
}
