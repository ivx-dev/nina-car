// Main: her screens as a Qt view: her pages (the rail) and the one shown. The window's size is the car's (1280×400, less
// when its shell takes a strip) or any on a desktop; everything follows it.
import QtQuick
import QtQuick.Controls.Basic
import QtQuick.Layouts

ApplicationWindow {
    id: w
    visible: true
    title: "Nina"
    color: Theme.page
    font.family: Theme.family
    font.pixelSize: Theme.font
    palette {
        window: Theme.ground; windowText: Theme.text; text: Theme.text; buttonText: Theme.text
        base: Theme.field; button: Theme.field; highlight: Theme.accent; highlightedText: Theme.text
        placeholderText: Qt.rgba(1, 1, 1, 0.45); dark: Theme.accent; mid: Theme.track
    }
    RowLayout {
        anchors.fill: parent
        spacing: 0
        Rail { id: rail; focus: true; Layout.fillHeight: true; Layout.preferredWidth: 64; leftPadding: 6 }
        StackLayout {
            Layout.fillWidth: true
            Layout.fillHeight: true
            currentIndex: rail.current
            HomePage {}
            SettingsPage {}
        }
    }
    Label { // an act not done: its words, for a while
        id: refusal
        objectName: "refusal"
        anchors { horizontalCenter: parent.horizontalCenter; bottom: parent.bottom; bottomMargin: 8 }
        visible: text !== ""
        color: Theme.err
        padding: 6
        background: Rectangle { radius: 8; color: Qt.rgba(0, 0, 0, 0.7) }
        Timer { id: clear; interval: 5000; onTriggered: refusal.text = "" }
        Connections { target: Presenter; function onRefused(what) { refusal.text = what; clear.restart(); } }
    }
}
