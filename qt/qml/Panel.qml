// Panel: the one panel (Main's window, a test's item): her face, her pages over it when one is asked for, her top bar
// over both
import QtQuick
import QtQuick.Controls.Basic

FocusScope {
    id: w
    property string page: ""            // "": her face; "home", "settings", "setup": that page over it
    // stay: seconds a page of hers stays over her face (shell.html STAY, 10 minutes), then ten seconds' warning ("soon"):
    // a tap there keeps it; else her face again. Each page asked for starts it anew.
    property int stay: 600
    property int warn: 10               // the warning's seconds (shell.html WARN)
    property int secs: 0                // the warning's seconds left (0: none)
    // her setup stays until it is done or left (a sign-in in the browser takes its time)
    onPageChanged: { secs = 0; if (page !== "" && page !== "setup") back.restart(); else back.stop(); }
    Connections { target: Presenter; function onSetupWanted() { if (typeof GoogleSetup !== "undefined") GoogleSetup.open(); w.page = "setup"; } }
    Timer { id: back; interval: w.stay * 1000; onTriggered: { w.secs = w.warn; tick.start(); } }
    Timer { id: tick; interval: 1000; repeat: true; running: w.secs > 0
            onTriggered: { if (--w.secs <= 0) { stop(); w.page = ""; } } }
    FaceView { anchors.fill: parent; visible: w.page === ""; topInset: bar.height }
    PagesView {
        anchors.fill: parent
        visible: w.page !== ""
        page: w.page
        topInset: bar.height
        onGo: (p) => w.page = p
    }
    Rectangle { // ten seconds' warning: a tap keeps her page
        objectName: "soon"
        anchors.fill: parent
        z: 20
        visible: w.secs > 0
        color: Qt.rgba(0, 0, 0, 0.25)
        MouseArea { anchors.fill: parent; onClicked: { w.secs = 0; back.restart(); } }
        Label {
            objectName: "soon-secs"
            anchors { horizontalCenter: parent.horizontalCenter; bottom: parent.bottom; bottomMargin: 70 }
            text: "Back to Nina in " + w.secs + " s: tap to stay"
            color: Theme.text
            padding: 14
            background: Rectangle { radius: 14; color: Qt.rgba(20 / 255, 16 / 255, 14 / 255, 0.9) }
        }
    }
    Rectangle { // her core (started by this app) stopped: its last words, instead of a panel that waits
        objectName: "core-fault"
        readonly property string text: Presenter.fault // the probe's text
        anchors { left: parent.left; right: parent.right; bottom: parent.bottom; margins: 12 }
        z: 30
        visible: Presenter.fault !== ""
        height: fault.implicitHeight
        radius: 10
        color: Qt.rgba(0, 0, 0, 0.88)
        border.color: Theme.err
        Label { id: fault; width: parent.width; padding: 12; text: Presenter.fault; color: Theme.err; wrapMode: Text.Wrap; font.pixelSize: Theme.small }
    }
    Item { objectName: "opened"; readonly property string text: Presenter.opened } // the probe's: the address her setup was opened at
    Item { objectName: "raised"; readonly property string text: String(Presenter.raised) } // the probe's: times a second launch raised it
    TopBar {
        id: bar
        objectName: "top"
        anchors { left: parent.left; right: parent.right; top: parent.top }
        page: w.page
        focus: true
        onGo: (p) => w.page = p
    }
}
