// CarBar: her bar on her picture in the car (nina-card.js .top, the owner's 370×400 panel): no strip of its own, her
// face under it. Left her orb (her state's colour), the name she is called by and her state; right her microphone and
// her voice (hers: her prefs, as Live's card switches them), Home and "–" (the System UI's: asked of it by
// Presenter.askHost, ivx.persona/2's 'ask home' and 'ask small'; shown only while a host takes them).
import QtQuick
import QtQuick.Controls.Basic
import QtQuick.Layouts

FocusScope {
    id: bar
    objectName: "car-bar"
    implicitHeight: 48
    readonly property string herState: {
        const s = Presenter.status;
        if (!Presenter.up) return "not reachable";
        if (!s.awake) return s.heeding ? "heard her name" : "asleep";
        return s.speaking ? "speaking" : s.replying ? "thinking" : s.hearing ? "listening" : "awake";
    }
    RowLayout {
        anchors { fill: parent; leftMargin: 10; rightMargin: 8 }
        spacing: 6
        Rectangle { // her orb: her state's colour
            objectName: "car-orb"
            implicitWidth: 18; implicitHeight: 18; radius: 9
            color: !Presenter.up ? "#555" : Presenter.status.speaking ? Theme.accent : Presenter.status.hearing ? Theme.focus
                 : Presenter.status.awake ? "#c96f2e" : "#4a3a30"
            border.color: Qt.rgba(1, 1, 1, 0.35)
        }
        ColumnLayout {
            Layout.fillWidth: true
            spacing: -2
            Label { objectName: "car-name"; text: Presenter.standIn.said || "Nina"; color: Theme.text; font.bold: true
                    elide: Text.ElideRight; Layout.fillWidth: true; style: Text.Raised; styleColor: Qt.rgba(0, 0, 0, 0.5) }
            Label { objectName: "car-state"; text: bar.herState; color: Theme.text2; font.pixelSize: Theme.small
                    elide: Text.ElideRight; Layout.fillWidth: true }
        }
        BarButton { objectName: "car-mic"; label: "mic"; on: !!Presenter.prefs.mic; focus: true
                    Accessible.name: "her microphone"; onClicked: Presenter.setPrefs({ mic: !Presenter.prefs.mic }) }
        BarButton { objectName: "car-voice"; label: "voice"; on: !!Presenter.prefs.voice
                    Accessible.name: "her voice"; onClicked: Presenter.setPrefs({ voice: !Presenter.prefs.voice }) }
        BarButton { objectName: "car-home"; glyph: "mdi:home-heart"; Accessible.name: "Home"; visible: Presenter.hostAsks
                    onClicked: Presenter.askHost("home") }
        BarButton { objectName: "car-small"; label: "–"; Accessible.name: "make Nina small"; visible: Presenter.hostAsks
                    onClicked: Presenter.askHost("small") }
    }
}
