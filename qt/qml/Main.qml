// Main: her screen as a Qt view: one panel, her face's (the user, 2026-12-21: "the Nina UI Qt application is just one
// panel which occupied the Nina's own face"; Home and Settings replace it, as her upright web view's do). Her face, her
// pages over it when one is asked for, her top bar over both. Every size follows the window (450×800 upright; the car's
// 1280×400 is a later port).
import QtQuick
import QtQuick.Controls.Basic

ApplicationWindow {
    id: w
    visible: true
    title: Presenter.account ? "Nina — " + Presenter.account : Presenter.profile ? "Nina — new" : "Nina"
    color: Theme.ground
    font.family: Theme.family
    font.pixelSize: Theme.font
    palette {
        window: Theme.ground; windowText: Theme.text; text: Theme.text; buttonText: Theme.text
        base: Theme.field; button: Theme.field; highlight: Theme.accent; highlightedText: Theme.text
        placeholderText: Qt.rgba(1, 1, 1, 0.45); dark: Theme.accent; mid: Theme.track
    }
    property int stay: 600              // --stay: seconds a page stays over her face
    Panel { anchors.fill: parent; focus: true; stay: w.stay }
    Label { // an act not done: its words, for a while
        id: refusal
        objectName: "refusal"
        anchors { horizontalCenter: parent.horizontalCenter; bottom: parent.bottom; bottomMargin: 70 }
        visible: text !== ""
        color: Theme.err
        padding: 6
        width: Math.min(implicitWidth, parent.width - 24)
        wrapMode: Text.Wrap
        background: Rectangle { radius: 8; color: Qt.rgba(0, 0, 0, 0.75) }
        Timer { id: clear; interval: 5000; onTriggered: refusal.text = "" }
        Connections { target: Presenter; function onRefused(what) { refusal.text = what; clear.restart(); } }
    }
}
