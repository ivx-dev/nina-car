// CarPanel: her panel in a car's System UI (ivx; the owner, 2026-12-23: "370 x 400 is the right proportion for Nina"): the
// right column of its 1280×400 display, 370×400, her own window from the top of the display to its bottom. Her picture
// over the whole of it, her face whole and not stretched (FaceView car: covered, from its top); on her picture what Nina
// Live's card has (nina-card.js .top): her orb, her name and state, her microphone and her voice, and for the car Home
// and the button that makes her small (asked of the System UI: wants("home"), wants("small")). Her conversation, compact,
// under her face; her tools' cards over her lower half. No pages (her Home cards are the System UI's), no glyphs, no
// typing. Small (hidden) her core, her stream and her state run on (Presenter is the module's, not this item's).
// Its controls in Tab order (Tab, Backtab, Return: a dial): her open card, her bar. Her panel: the Presenter made by
// the host, or from the environment (NINA_GRPC, NINA_TOKEN, NINA_ASSETS) at its first use.
import QtQuick
import QtQuick.Controls.Basic

Control {
    id: car
    objectName: "car-panel"
    implicitWidth: 370
    implicitHeight: 400
    // the person asked the System UI for something her panel does not do itself: "home" (its Home), "small" (her panel
    // made small, the cards wider)
    signal wants(string what)
    padding: 0
    focusPolicy: Qt.NoFocus
    clip: true
    font.family: Theme.family
    font.pixelSize: Theme.font
    palette {
        window: Theme.ground; windowText: Theme.text; text: Theme.text; buttonText: Theme.text
        base: Theme.field; button: Theme.field; highlight: Theme.accent; highlightedText: Theme.text
        placeholderText: Qt.rgba(1, 1, 1, 0.45); dark: Theme.accent; mid: Theme.track
    }
    background: Rectangle { color: Theme.ground }
    contentItem: FocusScope {
        focus: true
        FaceView { anchors.fill: parent; car: true; topInset: 0; focus: true }
        Label { // her core gone (stopped, restarting): the driver told, over her face, until her panel is back
            objectName: "core-gone"
            anchors.centerIn: parent
            visible: gone.down
            text: qsTr("Her core is not there")
            color: Theme.text
            padding: 10
            background: Rectangle { radius: 8; color: Qt.rgba(0, 0, 0, 0.75) }
            // a link down for a moment (her stream reopened) is not her core gone: down 1.5 s first
            Timer { id: gone; property bool down: false; interval: 1500; running: !Presenter.up; onTriggered: down = true }
            Connections { target: Presenter; function onLinkChanged() { if (Presenter.up) gone.down = false; } }
        }
        Label { // an act not done: its words, for a while
            id: refusal
            objectName: "refusal"
            anchors { horizontalCenter: parent.horizontalCenter; top: bar.bottom; topMargin: 4 }
            visible: text !== ""
            color: Theme.err
            padding: 6
            width: Math.min(implicitWidth, parent.width - 24)
            wrapMode: Text.Wrap
            background: Rectangle { radius: 8; color: Qt.rgba(0, 0, 0, 0.75) }
            Timer { id: clear; interval: 5000; onTriggered: refusal.text = "" }
            Connections { target: Presenter; function onRefused(what) { refusal.text = what; clear.restart(); } }
        }
        CarBar {
            id: bar
            anchors { left: parent.left; right: parent.right; top: parent.top }
            onWants: (what) => car.wants(what)
        }
    }
}
