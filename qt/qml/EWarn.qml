// warn: a caution in her words: what leaves the device, what may cost
import QtQuick
import QtQuick.Controls.Basic

Label {
    property var d
    property var ctx
    property bool inRow
    objectName: "warn"
    text: d.text || ""
    color: Theme.warn
    font.pixelSize: Theme.small
    wrapMode: Text.Wrap
    topPadding: 6
}
