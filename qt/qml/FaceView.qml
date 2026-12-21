// FaceView: her face, the whole panel (nina-card.js upright): her persona's face (its frames: neutral, talking while she
// speaks, a blink now and then; her dark ground and her orb where the frames can't be read), what the person said and
// her answer at the bottom with a line to write to her; the card her screen shows open over her lower half (a tool's,
// the stage) and the glyphs of the others on the edge (Glyphs).
import QtQuick
import QtQuick.Controls.Basic
import QtQuick.Layouts

Item {
    id: face
    objectName: "view-nina"
    property real topInset: 56                 // her top bar, over her face
    readonly property var screen: Presenter.screen
    readonly property var openGuest: screen.guests.find(g => g.key === screen.openGuest) || null
    readonly property bool stageOpen: !!screen.stage.what && !screen.stage.min

    // her look: one of her personas' faces (nina-card.js: the day's, until her panel tells her mood's)
    readonly property var personas: ["graphite", "contact", "inkblue", "booth", "snapshot", "sketch", "tinted", "porcelain"]
    readonly property string persona: {
        const d = new Date(), day = Math.floor((d - new Date(d.getFullYear(), 0, 0)) / 864e5);
        return personas[(day * 7 + d.getFullYear()) % personas.length];
    }
    function frame(name) { return Presenter.assets.toString().replace(/\/?$/, "/") + "personas/" + persona + "/" + name + ".webp"; }

    Rectangle { anchors.fill: parent; color: Theme.ground }
    Rectangle { // her orb, large, where her face can't be shown (no WebP reader)
        visible: base.status !== Image.Ready
        anchors.centerIn: parent
        anchors.verticalCenterOffset: -parent.height * 0.12
        width: Math.min(parent.width, parent.height) * 0.42; height: width; radius: width / 2
        gradient: Gradient {
            GradientStop { position: 0; color: "#ffd9a8" }
            GradientStop { position: 1; color: "#c96f2e" }
        }
        opacity: Presenter.status.awake ? 0.9 : 0.45
    }
    Image {
        id: base
        objectName: "face"
        anchors.fill: parent
        fillMode: Image.PreserveAspectCrop
        verticalAlignment: Image.AlignTop
        asynchronous: true
        source: face.frame("neutral")
    }
    Image { // her mouth while she speaks, her eyes now and then
        id: over
        anchors.fill: parent
        fillMode: Image.PreserveAspectCrop
        verticalAlignment: Image.AlignTop
        visible: base.status === Image.Ready && source != ""
        property int n: 0
        source: Presenter.status.speaking ? face.frame(n % 2 ? "talk-b" : "talk-a") : n % 30 === 29 ? face.frame("blink") : ""
        Timer { interval: Presenter.status.speaking ? 160 : 140; repeat: true; running: base.status === Image.Ready; onTriggered: over.n++ }
    }
    Rectangle { // her lower part darker, her words read on it
        anchors { left: parent.left; right: parent.right; bottom: parent.bottom }
        height: parent.height * 0.55
        gradient: Gradient {
            GradientStop { position: 0; color: "transparent" }
            GradientStop { position: 1; color: Qt.rgba(20 / 255, 16 / 255, 14 / 255, 0.92) }
        }
    }

    ColumnLayout {
        anchors { left: parent.left; right: parent.right; bottom: parent.bottom; margins: 12 }
        spacing: 8
        // what her screen shows open: over her lower half
        Flickable {
            Layout.fillWidth: true
            Layout.rightMargin: 52 // her glyphs
            Layout.preferredHeight: Math.min(shown.implicitHeight, face.height * 0.5)
            visible: !!shown.item && shown.implicitHeight > 0
            contentHeight: shown.implicitHeight
            clip: true
            boundsBehavior: Flickable.StopAtBounds
            Loader {
                id: shown
                width: parent.width
                sourceComponent: face.stageOpen ? stageC : face.openGuest ? guestC : null
            }
        }
        Label {
            objectName: "heard"
            visible: Presenter.heard !== ""
            Layout.fillWidth: true
            text: "“" + Presenter.heard + "”"
            color: Theme.text2
            wrapMode: Text.Wrap
            maximumLineCount: 2
            elide: Text.ElideRight
        }
        Label {
            objectName: "said"
            visible: Presenter.said !== ""
            Layout.fillWidth: true
            text: Presenter.said
            color: Theme.text
            style: Text.Raised; styleColor: Qt.rgba(0, 0, 0, 0.8)
            wrapMode: Text.Wrap
            maximumLineCount: 5
            elide: Text.ElideRight
        }
        Button { // a new profile: her setup (a Google account linked names it)
            id: setup
            objectName: "setup-open"
            visible: Presenter.profile !== "" && Presenter.account === "" && !!Presenter.panel.web
            text: "Set her up"
            Layout.alignment: Qt.AlignHCenter
            focusPolicy: Qt.StrongFocus
            Keys.onReturnPressed: Presenter.openSetup()
            onClicked: Presenter.openSetup()
            leftPadding: 18; rightPadding: 18; topPadding: 9; bottomPadding: 9
            contentItem: Label { text: setup.text; color: "white"; font.weight: Font.Medium }
            background: Rectangle { radius: height / 2; color: setup.down ? Theme.press : Theme.accent; FocusRing { r: setup.height / 2 } }
        }
        Label { // another profile's window in front: it hears and speaks (the user: "one profile at a time from topmost window")
            objectName: "aside"
            visible: !!Presenter.status.aside
            Layout.alignment: Qt.AlignHCenter
            text: "Another Nina window has the microphone"
            color: Theme.note
            font.pixelSize: Theme.small
        }
        Label {
            objectName: "nothing-open"
            visible: !face.openGuest && !face.stageOpen && Presenter.said === "" && Presenter.heard === ""
            text: "Say “Nina”, or write to her."
            color: Theme.empty
        }
        RowLayout {
            Layout.fillWidth: true
            spacing: 8
            TextField {
                id: say
                objectName: "say"
                Layout.fillWidth: true
                placeholderText: "Write to Nina"
                placeholderTextColor: Qt.rgba(1, 1, 1, 0.45)
                color: Theme.text
                leftPadding: 14; rightPadding: 14
                background: Rectangle { radius: height / 2; color: Qt.rgba(0, 0, 0, 0.45); border.color: say.activeFocus ? Theme.focus : Theme.fieldBorder }
                onAccepted: face.send()
            }
            Loader { Component.onCompleted: setSource("EButton.qml", { d: { text: "Send", act: { path: "type" } }, ctx: face, inRow: true }) }
        }
    }

    // the glyphs on her right edge, under her top bar (after her words in Tab's order: the open card, her line, then these)
    Glyphs { anchors { right: parent.right; rightMargin: 8; top: parent.top; topMargin: face.topInset + 8 } }

    Component { id: guestC; GuestCard { guest: face.openGuest } }
    Component { id: stageC; StageCard { stage: face.screen.stage } }

    // the acts of her face's own buttons, as a card's are (EButton: ctx.act), and their names
    function buttonName(text, what) { return "nina.button." + text; }
    function nameOf(name) { return "nina." + name; }
    function act(a) { if (a.path === "type") send(); }
    function send() {
        const t = say.text.trim();
        if (!t) return;
        Presenter.act("type", t, function (err) { if (!err) say.text = ""; });
    }
}
