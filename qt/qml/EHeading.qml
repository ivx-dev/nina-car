// heading: a part of a card, its name
import QtQuick
import QtQuick.Controls.Basic

Label {
    property var d
    property var ctx
    property bool inRow
    objectName: "heading:" + (d.text || "")
    text: d.text || ""
    color: Theme.text
    font.pixelSize: Theme.font * 0.95
    font.weight: Font.DemiBold
    topPadding: 10
    bottomPadding: 2
    wrapMode: Text.Wrap
}
