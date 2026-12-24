// TopBar: her top bar (nina-card.js .top), over her face and over her pages alike: her orb (awake, listening, speaking),
// her name and her state; her microphone and voice; ⌂ her home page and the gear her settings, each over her face (the
// user, 2026-12-21: the Qt app is one panel, her face's; Home and Settings take her space, as her upright web view's do).
// A page's button again, or her name: her face again.
import QtQuick
import QtQuick.Controls.Basic
import QtQuick.Layouts

FocusScope { // her focus starts on ⌂ (a rotary binding moves as Tab does)
    id: bar
    property string page: ""          // the page over her face ("": her face)
    signal go(string page)
    implicitHeight: 56
    Rectangle {
        anchors.fill: parent
        gradient: Gradient {
            GradientStop { position: 0; color: Qt.rgba(20 / 255, 16 / 255, 14 / 255, 0.85) }
            GradientStop { position: 1; color: Qt.rgba(20 / 255, 16 / 255, 14 / 255, bar.page ? 0.85 : 0) }
        }
    }
    readonly property string herState: {
        const s = Presenter.status;
        if (!Presenter.up) return "her panel is not reachable";
        if (!s.awake) return s.heeding ? "she heard her name" : "asleep";
        return s.speaking ? "speaking" : s.replying ? "thinking" : s.hearing ? "listening" : "awake";
    }
    RowLayout {
        anchors.fill: parent
        anchors.leftMargin: 12; anchors.rightMargin: 10
        spacing: 8
        Rectangle { // her orb: her state's colour
            objectName: "orb"
            implicitWidth: 26; implicitHeight: 26; radius: 13
            color: !Presenter.up ? "#555" : Presenter.status.speaking ? Theme.accent : Presenter.status.hearing ? Theme.focus
                 : Presenter.status.awake ? "#c96f2e" : "#4a3a30"
            border.color: Qt.rgba(1, 1, 1, 0.3)
        }
        ColumnLayout {
            Layout.fillWidth: true
            spacing: 0
            Label { objectName: "name"; text: Presenter.standIn.said || "Nina"; color: Theme.text; font.bold: true; elide: Text.ElideRight; Layout.fillWidth: true }
            Label { objectName: "state"; text: bar.herState; color: Theme.text2; font.pixelSize: Theme.small; elide: Text.ElideRight; Layout.fillWidth: true }
        }
        BarButton { objectName: "page-home"; glyph: "mdi:home-heart"; on: bar.page === "home"; Accessible.name: "Home"; focus: true
                    onClicked: bar.go(bar.page === "home" ? "" : "home") }
        BarButton { objectName: "page-settings"; glyph: "mdi:account-cog"; on: bar.page === "settings"; Accessible.name: "Her settings"
                    onClicked: bar.go(bar.page === "settings" ? "" : "settings") }
        BarButton { objectName: "face-mic"; label: "mic"; on: !!Presenter.prefs.mic; checkable: true; checked: on
                    Accessible.name: "her microphone"; onClicked: Presenter.setPrefs({ mic: !Presenter.prefs.mic }) }
        BarButton { objectName: "face-voice"; label: "voice"; on: !!Presenter.prefs.voice; checkable: true; checked: on
                    Accessible.name: "her voice"; onClicked: Presenter.setPrefs({ voice: !Presenter.prefs.voice }) }
    }
}
