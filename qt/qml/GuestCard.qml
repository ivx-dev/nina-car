// GuestCard: the thing her screen shows open (nina-card.js guestOver): its scene, its head, its words; a timer's time
// left, the radio's station, a tool's words. ↘ docks it to its glyph, × closes it (the radio stops with it; a timer
// can't be cancelled here: docked). Each a write of what her screens show (Screen), seen on every screen.
import QtQuick
import QtQuick.Controls.Basic

CardFrame {
    id: card_
    required property var guest
    objectName: "guest-open"
    readonly property string text: title // the probe's text: its title
    scene: guest.scene || ""
    icon: guest.kind === "music" ? "mdi:radio" : guest.kind === "timers" ? "mdi:timer-sand" : "mdi:lightbulb-outline"
    title: guest.title || ""
    sub: guest.sub || ""
    property real now: Date.now()
    Timer { interval: 1000; repeat: true; running: card_.guest.kind === "timers"; onTriggered: card_.now = Date.now() }
    controls: [
        HeadButton { objectName: "guest-dock"; glyph: "↘"; Accessible.name: "to the edge"; onClicked: Presenter.screen.dock() },
        HeadButton {
            objectName: "guest-close"; glyph: "×"; Accessible.name: "close"
            onClicked: {
                const k = card_.guest.key;
                if (card_.guest.kind === "music") { Presenter.act("music", "stop"); Presenter.screen.close(k); }
                else if (card_.guest.kind === "timers") Presenter.screen.dock();
                else Presenter.screen.close(k);
            }
        }
    ]
    Label {
        visible: card_.guest.kind === "timers"
        width: parent ? parent.width : 0
        text: card_.guest.alarm ? "rings at " + Qt.formatTime(new Date(card_.guest.end || 0), "HH:mm") : "time left"
        color: Theme.note
        font.pixelSize: Theme.small
    }
    Label {
        objectName: "time-left"
        visible: card_.guest.kind === "timers"
        text: {
            const s = Math.max(0, Math.round(((card_.guest.end || 0) - card_.now) / 1000));
            return s >= 3600 ? Math.floor(s / 3600) + "h" + String(Math.floor(s / 60) % 60).padStart(2, "0")
                             : Math.floor(s / 60) + ":" + String(s % 60).padStart(2, "0");
        }
        color: Theme.text
        font.pixelSize: 40
        font.weight: Font.Light
    }
    Label {
        objectName: "station"
        visible: card_.guest.kind === "music"
        width: parent ? parent.width : 0
        text: card_.guest.station || ""
        color: Theme.text
        font.pixelSize: Theme.font * 1.2
        wrapMode: Text.Wrap
    }
    Label {
        objectName: "words"
        visible: card_.guest.kind !== "timers" && card_.guest.kind !== "music" && !!card_.guest.text
        width: parent ? parent.width : 0
        text: card_.guest.text || ""
        color: Theme.text
        wrapMode: Text.Wrap
    }
    OnYourPhone { visible: !!card_.guest.graph; what: "the forecast graph"; width: parent ? parent.width : 0 }
}
