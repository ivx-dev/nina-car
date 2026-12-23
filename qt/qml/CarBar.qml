// CarBar: her face card's top row in the car, a port of Nina Live's (nina-card.js .top, .orb, .who, .toggles, button),
// its sizes Live's times Theme.carScale. Her orb (42, a warm radial gradient; asleep grey and dark, hearing a ring of 6,
// speaking the ring breathing out to 10 in 1.2 s), her name (1.25em, 500) and her state (.9em, one line), then her
// buttons: mic and voice as pills (lit in her accent when on, hers: her prefs), and round ones for home, the gear and,
// the car's one more, make her small (her host's: Presenter.askHost, shown while a host takes them). As Live's row
// wraps on a narrow card, her buttons go under her name when they do not fit beside it (row-gap 6).
// Not ported: the flag of her surprises (her panel does not type them yet), the QR and phone buttons (no pairing in a car).
import QtQuick
import QtQuick.Controls.Basic

Item {
    id: bar
    objectName: "car-bar"
    readonly property real s: Theme.carScale
    readonly property real pad: 16 * s                    // ha-card padding 14px 16px
    readonly property real gap: 12 * s                    // .top gap
    implicitHeight: 14 * s + (wraps ? head.height + 6 * s + buttons.height : Math.max(head.height, buttons.height))
    readonly property bool wraps: orb.width + gap + who.implicitWidth + gap + buttons.implicitWidth > width - 2 * pad

    readonly property string herState: {
        const st = Presenter.status;
        if (!Presenter.up) return "not reachable";
        if (!st.awake) return st.heeding ? "heard her name" : "asleep";
        return st.speaking ? "speaking" : st.replying ? "thinking" : st.hearing ? "listening" : "awake";
    }

    Item { // the orb and who she is
        id: head
        x: bar.pad; y: 14 * bar.s
        width: bar.width - 2 * bar.pad - (bar.wraps ? 0 : buttons.implicitWidth + bar.gap)
        height: Math.max(orb.height, who.implicitHeight)
        Item { // the orb: Live's box-shadow ring is drawn under it
            id: orb
            objectName: "car-orb"
            readonly property string mood: Presenter.mood
            width: 42 * bar.s; height: width
            anchors.verticalCenter: parent.verticalCenter
            property real ring: mood === "hearing" ? 6 * bar.s : 0
            property real ringAlpha: 0.35
            Behavior on ring { NumberAnimation { duration: 400 } }
            SequentialAnimation on ring { // .orb.speaking: breathe 1.2s, its middle a ring of 10 at .25
                running: orb.mood === "speaking"; loops: Animation.Infinite
                onRunningChanged: if (!running) { orb.ring = orb.mood === "hearing" ? 6 * bar.s : 0; orb.ringAlpha = 0.35; }
                ParallelAnimation {
                    NumberAnimation { target: orb; property: "ring"; from: 0; to: 10 * bar.s; duration: 600; easing.type: Easing.InOutQuad }
                    NumberAnimation { target: orb; property: "ringAlpha"; from: 1; to: 0.25; duration: 600; easing.type: Easing.InOutQuad }
                }
                ParallelAnimation {
                    NumberAnimation { target: orb; property: "ring"; from: 10 * bar.s; to: 0; duration: 600; easing.type: Easing.InOutQuad }
                    NumberAnimation { target: orb; property: "ringAlpha"; from: 0.25; to: 1; duration: 600; easing.type: Easing.InOutQuad }
                }
            }
            Rectangle {
                objectName: "car-orb-ring"
                anchors.centerIn: parent
                width: parent.width + 2 * orb.ring; height: width; radius: width / 2
                visible: orb.ring > 0.5
                color: Qt.rgba(201 / 255, 111 / 255, 46 / 255, orb.ringAlpha)
            }
            Canvas { // radial-gradient(circle at 35% 35%, #ffd9a8, #c96f2e); asleep: grayscale(.8) brightness(.55)
                id: ball
                anchors.fill: parent
                readonly property bool asleep: orb.mood === "asleep" || orb.mood === "away"
                onAsleepChanged: requestPaint()
                onWidthChanged: requestPaint()
                onPaint: {
                    const c = getContext("2d"), w = width, r = w / 2;
                    c.reset();
                    const g = c.createRadialGradient(w * 0.35, w * 0.35, 0, w * 0.35, w * 0.35, r * 1.3);
                    g.addColorStop(0, asleep ? "#7d7974" : "#ffd9a8");
                    g.addColorStop(1, asleep ? "#4d433c" : "#c96f2e");
                    c.fillStyle = g;
                    c.beginPath(); c.arc(r, r, r, 0, 2 * Math.PI); c.fill();
                }
            }
        }
        Column { // .who
            id: who
            anchors { left: orb.right; leftMargin: bar.gap; right: parent.right; verticalCenter: parent.verticalCenter }
            Label {
                objectName: "car-name"
                width: parent.width
                text: Presenter.standIn.said || "Nina"
                color: "white"
                font.pixelSize: 16 * 1.25 * bar.s; font.weight: Font.Medium
                elide: Text.ElideRight
                style: Text.Raised; styleColor: Qt.rgba(0, 0, 0, 0.6)
            }
            Label {
                objectName: "car-state"
                width: parent.width
                text: bar.herState
                color: "white"
                font.pixelSize: 16 * 0.9 * bar.s
                elide: Text.ElideRight
                style: Text.Raised; styleColor: Qt.rgba(0, 0, 0, 0.6)
            }
        }
    }

    // a button of Live's card: a pill, padding 8 14, round; its ground rgba(255,255,255,.14) and text .72, lit in her accent
    component LiveButton: Button {
        id: lb
        property string glyph: ""
        property bool on: false
        readonly property real s: Theme.carScale
        padding: 0
        implicitHeight: glyph ? 30 * s : 42 * s // the round ones: padding 6 8 around 18; a pill: its line and 8 above and below
        implicitWidth: glyph ? 34 * s : t.implicitWidth + 28 * s
        focusPolicy: Qt.StrongFocus
        Keys.onReturnPressed: clicked()
        background: Item {
            Rectangle { // box-shadow: 0 1px 3px rgba(0,0,0,.35)
                x: -1; y: 0; width: parent.width + 2; height: parent.height + 2.5; radius: height / 2
                color: Qt.rgba(0, 0, 0, 0.3)
            }
            Rectangle {
                anchors.fill: parent
                radius: height / 2
                color: lb.down ? Theme.press : lb.on ? Theme.accent : Qt.rgba(1, 1, 1, 0.14)
                FocusRing { r: lb.height / 2 }
            }
        }
        contentItem: Item {
            Image { visible: !!lb.glyph; anchors.centerIn: parent; source: lb.glyph ? "image://icon/" + lb.glyph + (lb.on ? "" : "?c=b8b8b8") : ""
                    sourceSize: Qt.size(18 * lb.s, 18 * lb.s) }
            Label { id: t; visible: !lb.glyph; anchors.centerIn: parent; text: lb.text; font.pixelSize: 16 * lb.s
                    color: lb.on ? "white" : Qt.rgba(1, 1, 1, 0.72) }
        }
    }
    Row { // .toggles: gap 8, at the right
        id: buttons
        objectName: "car-buttons"
        spacing: 8 * bar.s
        x: bar.width - bar.pad - width
        y: bar.wraps ? head.y + head.height + 6 * bar.s : head.y + (head.height - height) / 2
        LiveButton { objectName: "car-mic"; text: "mic"; on: !!Presenter.prefs.mic; focus: true; anchors.verticalCenter: parent.verticalCenter
                     Accessible.name: "her microphone"; onClicked: Presenter.setPrefs({ mic: !Presenter.prefs.mic }) }
        LiveButton { objectName: "car-voice"; text: "voice"; on: !!Presenter.prefs.voice; anchors.verticalCenter: parent.verticalCenter
                     Accessible.name: "her voice"; onClicked: Presenter.setPrefs({ voice: !Presenter.prefs.voice }) }
        LiveButton { objectName: "car-home"; glyph: "live:home"; visible: Presenter.hostAsks; anchors.verticalCenter: parent.verticalCenter
                     Accessible.name: "Home"; onClicked: Presenter.askHost("home") }
        LiveButton { objectName: "car-gear"; glyph: "live:gear"; visible: Presenter.hostAsks; anchors.verticalCenter: parent.verticalCenter
                     Accessible.name: "settings"; onClicked: Presenter.askHost("settings") }
        LiveButton { objectName: "car-small"; glyph: "live:small"; visible: Presenter.hostAsks; anchors.verticalCenter: parent.verticalCenter
                     Accessible.name: "make Nina small"; onClicked: Presenter.askHost("small") }
    }
}
