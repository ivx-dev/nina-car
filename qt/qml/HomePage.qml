// HomePage: her Home on the car's screen: her status (awake, listening, speaking; her panel not reachable), her last
// words and the person's, her microphone and voice, a line to type to her; the card her screen shows open (a tool's,
// the stage) and the glyphs of the others on the edge. A layout that follows the window (1280×400, less when the car's
// shell takes a strip).
import QtQuick
import QtQuick.Controls.Basic
import QtQuick.Layouts

Item {
    id: home
    objectName: "view-home"
    readonly property var screen: Presenter.screen
    readonly property var openGuest: screen.guests.find(g => g.key === screen.openGuest) || null
    readonly property bool stageOpen: !!screen.stage.what && !screen.stage.min
    readonly property string herState: {
        const s = Presenter.status;
        if (!Presenter.up) return "her panel is not reachable";
        if (!s.awake) return s.heeding ? "she heard her name" : "asleep";
        return s.speaking ? "speaking" : s.replying ? "thinking" : s.hearing ? "listening" : "awake";
    }

    RowLayout {
        anchors.fill: parent
        anchors.margins: Theme.gap
        spacing: Theme.gap

        Flickable {
            Layout.preferredWidth: Math.max(320, home.width * 0.42)
            Layout.fillHeight: true
            contentHeight: status.implicitHeight
            clip: true
            boundsBehavior: Flickable.StopAtBounds
            CardFrame {
                id: status
                objectName: "status"
                width: parent.width
                scene: "explain"
                icon: "mdi:account-voice"
                title: "Nina"
                sub: home.herState
                Label {
                    objectName: "heard"
                    visible: Presenter.heard !== ""
                    width: parent ? parent.width : 0
                    text: "“" + Presenter.heard + "”"
                    color: Theme.text2
                    wrapMode: Text.Wrap
                    maximumLineCount: 2
                    elide: Text.ElideRight
                }
                Label {
                    objectName: "said"
                    visible: Presenter.said !== ""
                    width: parent ? parent.width : 0
                    topPadding: 4
                    text: Presenter.said
                    color: Theme.text
                    wrapMode: Text.Wrap
                    maximumLineCount: 4
                    elide: Text.ElideRight
                }
                RowLayout {
                    width: parent ? parent.width : 0
                    spacing: Theme.gap
                    Label { text: "Microphone"; color: Theme.label; font.pixelSize: Theme.font * 0.92 }
                    HerSwitch { objectName: "home-mic"; checked: !!Presenter.prefs.mic; onToggled: Presenter.setPrefs({ mic: checked }) }
                    Label { text: "Voice"; color: Theme.label; font.pixelSize: Theme.font * 0.92; Layout.leftMargin: 8 }
                    HerSwitch { objectName: "home-voice"; checked: !!Presenter.prefs.voice; onToggled: Presenter.setPrefs({ voice: checked }) }
                    Item { Layout.fillWidth: true }
                    Loader {
                        Component.onCompleted: setSource("EButton.qml", { d: { text: "Wake her", ghost: true, act: { path: "wake" } }, ctx: home, inRow: true })
                    }
                }
                RowLayout {
                    width: parent ? parent.width : 0
                    spacing: Theme.gap
                    TextField {
                        id: say
                        objectName: "say"
                        Layout.fillWidth: true
                        placeholderText: "Write to her"
                        placeholderTextColor: Qt.rgba(1, 1, 1, 0.45)
                        color: Theme.text
                        leftPadding: 10; rightPadding: 10
                        background: Rectangle { radius: Theme.radius; color: Theme.field; border.color: say.activeFocus ? Theme.focus : Theme.fieldBorder }
                        onAccepted: home.send()
                    }
                    Loader {
                        Component.onCompleted: setSource("EButton.qml", { d: { text: "Send", act: { path: "type" } }, ctx: home, inRow: true })
                    }
                }
            }
        }

        // what her screen shows open: a tool's card, the stage, or nothing
        Flickable {
            Layout.fillWidth: true
            Layout.fillHeight: true
            contentHeight: shown.implicitHeight
            clip: true
            boundsBehavior: Flickable.StopAtBounds
            Loader {
                id: shown
                width: parent.width
                sourceComponent: home.stageOpen ? stageC : home.openGuest ? guestC : noneC
            }
        }
        Glyphs { Layout.alignment: Qt.AlignTop; Layout.preferredWidth: 48 }
    }

    Component { id: guestC; GuestCard { guest: home.openGuest } }
    Component { id: stageC; StageCard { stage: home.screen.stage } }
    Component {
        id: noneC
        Label {
            objectName: "nothing-open"
            text: home.screen.guests.length ? "" : "Nothing on her screen."
            color: Theme.empty
            padding: 12
        }
    }

    // the acts of Home's own buttons, as a card's are (EButton: ctx.act), and their names
    function buttonName(text, what) { return "home.button." + text; }
    function nameOf(name) { return "home." + name; }
    function act(a) {
        if (a.path === "wake") Presenter.act("wake", "");
        else if (a.path === "type") send();
    }
    function send() {
        const t = say.text.trim();
        if (!t) return;
        Presenter.act("type", t, function (err) { if (!err) say.text = ""; });
    }
}
