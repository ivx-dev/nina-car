// pill: a state beside a name ("", open: her orange, ruled and ok: green)
import QtQuick
import QtQuick.Controls.Basic

Label {
    property var d
    property var ctx
    property bool inRow
    objectName: "pill:" + (d.text || "")
    text: d.text || ""
    color: Theme.text
    font.pixelSize: Theme.font * 0.72
    leftPadding: 8; rightPadding: 8; topPadding: 1; bottomPadding: 1
    background: Rectangle {
        radius: height / 2
        color: d.state === "open" ? Theme.accent : (d.state === "ruled" || d.state === "ok") ? Theme.ok : Theme.pill
    }
}
