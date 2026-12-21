// Glyphs: the things her screen shows that are not open, on the edge (nina-card.js guestDock): newest on top, five at
// most, a timer's time left under its glyph; the stage docked too. A tap opens its card (Screen.open: a write).
import QtQuick
import QtQuick.Controls.Basic

Column {
    id: g
    spacing: 8
    property real now: Date.now()
    Timer { interval: 1000; repeat: true; running: true; onTriggered: g.now = Date.now() }
    readonly property var keys: {
        const s = Presenter.screen, open = s.openGuest;
        const gs = s.guests.filter(x => x.key && x.key !== open).sort((a, b) => (b.at || 0) - (a.at || 0));
        const out = gs.map(x => ({ key: x.key, icon: g.iconOf(x), end: x.end || 0 }));
        if (s.stage.what && s.stage.min) out.unshift({ key: "stage", icon: s.stage.what === "photos" ? "mdi:image-multiple" : "mdi:youtube", end: 0 });
        return out.slice(0, 5);
    }
    function iconOf(x) {
        const bySc = { weather: "mdi:weather-partly-cloudy", music: "mdi:radio", timers: "mdi:timer-sand", agenda: "mdi:calendar-heart",
            routines: "mdi:playlist-check", explain: "mdi:brain", habits: "mdi:timeline-clock", info: "mdi:lightbulb-outline" };
        return bySc[x.scene] || bySc[x.kind] || "mdi:lightbulb-outline";
    }
    function timeLeft(end) {
        const s = Math.max(0, Math.round((end - now) / 1000));
        return s >= 3600 ? Math.floor(s / 3600) + "h" + String(Math.floor(s / 60) % 60).padStart(2, "0")
                         : Math.floor(s / 60) + ":" + String(s % 60).padStart(2, "0");
    }
    Repeater {
        model: g.keys
        Column {
            required property var modelData
            spacing: 2
            Button {
                id: b
                objectName: "glyph:" + modelData.key
                width: 44; height: 44
                padding: 0
                focusPolicy: Qt.StrongFocus
                onClicked: Presenter.screen.open(modelData.key)
                Keys.onReturnPressed: Presenter.screen.open(modelData.key)
                background: Rectangle { radius: 22; color: b.down ? Theme.accent : Qt.rgba(0, 0, 0, 0.55); border.color: Theme.fieldBorder; FocusRing { r: 22 } }
                contentItem: Item { Image { anchors.centerIn: parent; source: "image://icon/" + modelData.icon; sourceSize: Qt.size(24, 24) } }
            }
            Label {
                visible: modelData.end > 0
                width: 44
                horizontalAlignment: Text.AlignHCenter
                text: modelData.end > 0 ? g.timeLeft(modelData.end) : ""
                color: Theme.text
                font.pixelSize: 11
            }
        }
    }
}
