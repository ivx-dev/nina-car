// code: an image to scan and its text, from the plugin's own event its element names (Event.code: a pairing's), never
// in its card; shown while there is one
import QtQuick
import QtQuick.Controls.Basic

Column {
    id: c
    property var d
    property var ctx
    property bool inRow
    objectName: "code:" + (d.event || "")
    readonly property var code: ctx && ctx.plugin ? Presenter.codes[ctx.plugin + "/" + d.event] : undefined
    visible: !!code && (!!code.qr || !!code.text)
    spacing: 6
    topPadding: 6; bottomPadding: 6
    Rectangle {
        visible: !!c.code && !!c.code.qr
        anchors.horizontalCenter: parent.horizontalCenter
        width: 236; height: 236; radius: 8
        color: "white"
        Image {
            objectName: "code-image"
            anchors.centerIn: parent
            width: 220; height: 220
            smooth: false
            source: c.code && c.code.qr ? c.code.qr : ""
        }
    }
    Label {
        objectName: "code-text"
        width: parent.width
        horizontalAlignment: Text.AlignHCenter
        text: c.code ? (c.code.text || "") : ""
        color: Theme.text
        opacity: 0.8
        font.pixelSize: Theme.small
        wrapMode: Text.WrapAnywhere
    }
}
