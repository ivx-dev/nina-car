// Glyphs: the things her screen shows, on the edge (nina-card.js guestDock, beside her pages: a glyph always stays):
// newest on top, five at most, the open one marked, a timer's time left under its glyph; the stage too. A tap opens its
// card, or docks it when it is the open one (Screen.open: a write).
import QtQuick
import QtQuick.Controls.Basic

Column {
    id: g
    spacing: 8
    property real now: Date.now()
    Timer { interval: 1000; repeat: true; running: true; onTriggered: g.now = Date.now() }
    readonly property var keys: {
        const s = Presenter.screen, open = s.openGuest;
        const gs = s.guests.filter(x => !!x.key).sort((a, b) => (b.at || 0) - (a.at || 0));
        const out = gs.map(x => ({ key: x.key, icon: g.iconOf(x), end: x.end || 0, open: x.key === open }));
        if (s.stage.what) out.unshift({ key: "stage", icon: s.stage.what === "photos" ? "mdi:image-multiple" : "mdi:youtube", end: 0, open: !s.stage.min });
        return out.slice(0, 5);
    }
    // tap: the stage's glyph: docked when open, else opened; a card's: Screen.open (the open one's: docked). Its glyph is
    // drawn anew with the record: it keeps her focus (refocus) when it had it, so Tab goes on from it
    property string refocus: ""
    Timer { id: forget; interval: 2000; onTriggered: g.refocus = "" }
    function tap(key, focused) {
        if (focused) { g.refocus = key; forget.restart(); }
        if (key === "stage") { if (Presenter.screen.stage.min) Presenter.screen.open("stage"); else Presenter.screen.stageDock(); return; }
        Presenter.screen.open(key);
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
                objectName: "glyph-" + modelData.key
                width: 44; height: 44
                padding: 0
                focusPolicy: Qt.StrongFocus
                onClicked: g.tap(modelData.key, b.activeFocus)
                Keys.onReturnPressed: g.tap(modelData.key, true)
                Component.onCompleted: if (g.refocus === modelData.key) b.forceActiveFocus()
                background: Rectangle { radius: 22; color: b.down || modelData.open ? Theme.accent : Qt.rgba(0, 0, 0, 0.55); border.color: Theme.fieldBorder; FocusRing { r: 22 } }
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
