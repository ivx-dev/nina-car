// empty: nothing to show yet
import QtQuick
import QtQuick.Controls.Basic

Label {
    property var d
    property var ctx
    property bool inRow
    objectName: "empty"
    text: d.text || "Nothing yet."
    color: Theme.empty
    topPadding: 12; bottomPadding: 12
    wrapMode: Text.Wrap
}
