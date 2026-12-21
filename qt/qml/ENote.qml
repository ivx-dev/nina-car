// note: a small explanation or a result (error: in her warning colour)
import QtQuick
import QtQuick.Controls.Basic

Label {
    property var d
    property var ctx
    property bool inRow
    objectName: "note"
    text: d.text || ""
    color: d.error ? Theme.err : Theme.note
    font.pixelSize: Theme.small
    wrapMode: Text.Wrap
    topPadding: 6
}
