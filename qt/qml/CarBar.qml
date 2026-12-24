// CarBar: her face card's top row in the car, a port of Nina Live's (nina-card.js .top, .orb, .who, .toggles, button),
// its sizes Live's times Theme.carScale. Her orb (42, a warm radial gradient; asleep grey and dark, hearing a ring of 6,
// speaking the ring breathing out to 10 in 1.2 s), her name (1.25em, 500) and her state (.9em, one line), then her
// buttons: mic and voice as pills (lit in her accent when on, hers: her prefs), and the car's one more, round, make her
// small (her host's: Presenter.askHost, shown while a host takes it). As Live's row
// wraps on a narrow card, her buttons go under her name when they do not fit beside it (row-gap 6).
// The orb's looks are Live's classes from her status (not Presenter.mood, which is the System UI's one word).
// Not ported: the QR and phone buttons (no pairing in a car); Live's home and gear buttons on her face card: in the car
// Home and Settings are the top bar's (the System UI's), with no room for them on her card (the owner, 24 December 2026;
// ivx-docs HMI 20.3, 20.11 rows 18 and 19).
import QtQuick
import QtQuick.Controls.Basic

Item {
    id: bar
    objectName: "car-bar"
    readonly property real s: Theme.carTopScale
    readonly property real pad: 16 * Theme.carScale                    // ha-card padding 14px 16px
    readonly property real gap: 12 * s                    // .top gap
    implicitHeight: 14 * s + (wraps ? head.height + 6 * s + buttons.height : Math.max(head.height, buttons.height))
    // who she is, at its words' width (its column's own is its parent's: none of its own)
    readonly property real whoWidth: Math.max(nameRow.implicitWidth, stateLine.implicitWidth + (cloud ? cloudMark.width + 6 : 0))
    readonly property bool wraps: orb.width + gap + whoWidth + gap + buttons.implicitWidth > width - 2 * pad

    // Live's own (nina-card.js status()): asleep is just "asleep" (a voice asleep is only a voice), awake is "here"; asleep
    // with her name heard through Google, a small cloud after it says so, its words its description
    readonly property var st: Presenter.status || ({})
    // her mind cannot be reached (no key yet: her status's unreachable, her words for it, shown by her face in place of
    // its invitation): nobody can speak with her, so her line says it and her microphone and voice show off, whatever
    // the preferences are (the owner, 24 December 2026, in a guest with no key: "what is broken?")
    readonly property bool unreachable: !st.mind && !!st.unreachable
    readonly property string herState: unreachable ? "can't answer yet" : !st.mind && !st.awake ? "asleep" : st.speaking ? "speaking" : st.replying ? "thinking"
        : st.hearing && (st.awake || st.heeding) ? "listening" : st.awake ? "here" : "asleep"
    readonly property bool cloud: herState === "asleep" && st.ears === "cloud"

    Item { // the orb and who she is
        id: head
        x: bar.pad; y: 14 * bar.s
        width: bar.width - 2 * bar.pad - (bar.wraps ? 0 : buttons.implicitWidth + bar.gap)
        height: Math.max(orb.height, who.implicitHeight)
        Item { // the orb: Live's box-shadow ring is drawn under it
            id: orb
            objectName: "car-orb"
            // Live's classes, each on its own: asleep (not awake), hearing, speaking
            readonly property bool asleep: !bar.st.awake
            readonly property bool hearing: !!bar.st.hearing
            readonly property bool speaking: !!bar.st.speaking
            width: 42 * bar.s; height: width
            anchors.verticalCenter: parent.verticalCenter
            property real ring: hearing ? 6 * bar.s : 0
            property real ringAlpha: 0.35
            Behavior on ring { NumberAnimation { duration: 400 } }
            SequentialAnimation on ring { // .orb.speaking: breathe 1.2s, its middle a ring of 10 at .25
                running: orb.speaking; loops: Animation.Infinite
                onRunningChanged: if (!running) { orb.ring = Qt.binding(() => orb.hearing ? 6 * bar.s : 0); orb.ringAlpha = 0.35; }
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
                readonly property bool asleep: orb.asleep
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
            Row {
                id: nameRow
                width: parent.width
                spacing: 6 * bar.s
                Label {
                    id: nameLine
                    objectName: "car-name"
                    width: Math.min(implicitWidth, parent.width - (flag.visible ? flag.width + parent.spacing : 0))
                    text: Presenter.standIn.said || "Nina"
                    color: "white"
                    font.pixelSize: 16 * 1.25 * bar.s; font.weight: Font.Medium
                    elide: Text.ElideRight
                    style: Text.Raised; styleColor: Qt.rgba(0, 0, 0, 0.6)
                }
                // Live's .flag (nina-card.js): what surprised her, not yet told. Shown while she is up and has any: "⚑ N" in
                // her accent for the new ones, a quiet "⚑" for those only open; a tap asks her, as if typed
                Button {
                    id: flag
                    objectName: "car-flag"
                    readonly property var su: Presenter.surprises || ({})
                    readonly property int unseen: su.unseen || 0
                    visible: Presenter.up && (unseen > 0 || (su.open || 0) > 0)
                    anchors.verticalCenter: nameLine.verticalCenter
                    padding: 0
                    implicitWidth: ft.implicitWidth + 16 * bar.s; implicitHeight: ft.implicitHeight + 2 * bar.s
                    Accessible.name: unseen + " new surprise" + (unseen === 1 ? "" : "s") + ", " + (su.open || 0) + " open: tap to hear them"
                    onClicked: Presenter.act("type", "What surprised you?")
                    background: Rectangle { radius: height / 2; color: flag.unseen > 0 ? Theme.accent : Qt.rgba(1, 1, 1, 0.18) }
                    contentItem: Label { id: ft; text: flag.unseen > 0 ? "⚑ " + flag.unseen : "⚑"; color: "white"
                                         horizontalAlignment: Text.AlignHCenter; verticalAlignment: Text.AlignVCenter
                                         font.pixelSize: nameLine.font.pixelSize * 0.7; font.weight: flag.unseen > 0 ? Font.DemiBold : Font.Normal }
                }
            }
            Row {
                width: parent.width
                spacing: 0.4 * 16 * 0.9 * bar.s
                Label {
                    id: stateLine
                    objectName: "car-state"
                    width: Math.min(implicitWidth, parent.width - (bar.cloud ? cloudMark.width + parent.spacing : 0))
                    text: bar.herState
                    color: "white"
                    font.pixelSize: 16 * 0.9 * bar.s
                    elide: Text.ElideRight
                    maximumLineCount: 1
                    style: Text.Raised; styleColor: Qt.rgba(0, 0, 0, 0.6)
                    Accessible.description: bar.cloud ? "listening for her name through Google" : ""
                }
                Canvas { // .state.cloud::after: 1.05em by .75em, her text's colour at .8
                    id: cloudMark
                    objectName: "car-cloud"
                    visible: bar.cloud
                    width: stateLine.font.pixelSize * 1.05; height: stateLine.font.pixelSize * 0.75
                    anchors.verticalCenter: stateLine.verticalCenter
                    opacity: 0.8
                    onWidthChanged: requestPaint()
                    onPaint: {
                        const c = getContext("2d");
                        c.reset(); c.scale(width / 24, height / 18); c.translate(0, -3);
                        c.path = "M19.35 10.04A7.49 7.49 0 0 0 12 4C9.11 4 6.6 5.64 5.35 8.04A5.994 5.994 0 0 0 0 14a6 6 0 0 0 6 6h13a5 5 0 0 0 5-5c0-2.64-2.05-4.78-4.65-4.96Z";
                        c.fillStyle = "white"; c.fill();
                    }
                }
            }
        }
    }

    // a button of Live's card: a pill, padding 8 14, round; its ground rgba(255,255,255,.14) and text .72, lit in her accent
    component LiveButton: Button {
        id: lb
        property string glyph: ""
        property bool on: false
        readonly property real s: Theme.carTopScale
        padding: 0
        implicitHeight: glyph ? 30 * s : t.implicitHeight + 16 * s // the round ones: padding 6 8 around 18; a pill: its line and 8 above and below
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
        LiveButton { objectName: "car-mic"; text: "mic"; on: !!Presenter.prefs.mic && !bar.unreachable; enabled: !bar.unreachable; focus: true; anchors.verticalCenter: parent.verticalCenter
                     Accessible.name: "her microphone"; onClicked: Presenter.setPrefs({ mic: !Presenter.prefs.mic }) }
        LiveButton { objectName: "car-voice"; text: "voice"; on: !!Presenter.prefs.voice && !bar.unreachable; enabled: !bar.unreachable; anchors.verticalCenter: parent.verticalCenter
                     Accessible.name: "her voice"; onClicked: Presenter.setPrefs({ voice: !Presenter.prefs.voice }) }
        LiveButton { objectName: "car-small"; glyph: "live:small"; visible: Presenter.hostAsks; anchors.verticalCenter: parent.verticalCenter
                     Accessible.name: "make Nina small"; onClicked: Presenter.askHost("small") }
    }
}
