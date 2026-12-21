// button: an action (its act: the plugin's path, its args over the card's values); ghost: a second one beside it.
// A press is seen: her orange turns gray for a moment, a gray one orange (nina-ui.js pressed)
import QtQuick
import QtQuick.Controls.Basic

Button {
    id: b
    property var d
    property var ctx
    property bool inRow
    property string what: ""      // a list item's button: its item's name
    objectName: ctx ? ctx.buttonName(d.text || "button", what) : (d.text || "button")
    text: d.text || ""
    focusPolicy: Qt.StrongFocus
    implicitHeight: Theme.control
    leftPadding: 16; rightPadding: 16; topPadding: 8; bottomPadding: 8
    function go() { if (ctx && d.act) ctx.act(d.act); }
    onClicked: go()
    Keys.onReturnPressed: go()
    contentItem: Label { text: b.text; color: Theme.text; font.pixelSize: Theme.font; horizontalAlignment: Text.AlignHCenter; verticalAlignment: Text.AlignVCenter }
    background: Rectangle {
        radius: height / 2
        color: b.d.ghost ? (b.down ? Theme.accent : Theme.field) : (b.down ? Theme.press : Theme.accent)
        FocusRing { r: parent.radius }
    }
}
