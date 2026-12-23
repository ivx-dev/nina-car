// Glyphs: the things her screen shows, on the edge (nina-card.js guestDock, beside her pages: a glyph always stays):
// newest on top, five at most, the open one marked, a timer's time left under its glyph; the stage too. A tap opens its
// card, or docks it when it is the open one (Screen.open: a write).
// car: a port of Live's dock (nina-card.js .dock, .tab; ivx-controller's step3-port), its sizes Live's times
// Theme.carScale: on the edge of her picture toward the cards (in the car its left), from 22% down, a tab of 60 by 68 for
// each docked card (the one up has none), gap 8, ground rgba(20,16,14,.86), a border of 1 but on the edge, corners of 16
// on the inner side, Live's icon of 24 in her accent and a word of 11 (a timer's time left, else "radio", else its
// title). As many as fit in her height (Live shows five; at 1.25 three fit in 400). Until the System UI's record is told
// to her (the cards build, part 5) they are her own panel's record, as in Live.
import QtQuick
import QtQuick.Controls.Basic

Column {
    id: g
    spacing: 8 * s
    property bool car: false
    property bool active: true    // false: none drawn (the other layout's, hidden)
    readonly property real s: car ? Theme.carScale : 1
    property real room: 0         // the car: the height it may take (her picture's, from 22% down)
    readonly property int fits: Math.min(5, Math.floor((room + 8 * s) / (76 * s)))
    property real now: Date.now()
    Timer { interval: 1000; repeat: true; running: true; onTriggered: g.now = Date.now() }
    readonly property var keys: {
        if (!g.active) return [];
        const s = Presenter.screen, open = s.openGuest;
        const gs = s.guests.filter(x => !!x.key).sort((a, b) => (b.at || 0) - (a.at || 0));
        const out = gs.map(x => ({ key: x.key, icon: g.iconOf(x), end: x.end || 0, open: x.key === open,
                                   word: x.key === "music" ? "radio" : String(x.title || x.kind || x.key).toLowerCase() }));
        if (s.stage.what) out.unshift({ key: "stage", icon: s.stage.what === "photos" ? "mdi:image-multiple" : "mdi:youtube", end: 0,
                                        open: !s.stage.min, word: s.stage.what === "photos" ? "photos" : "videos" });
        return g.car ? out.filter(x => !x.open).slice(0, Math.max(0, g.fits)) : out.slice(0, 5);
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
        if (g.car) { const live = { music: "live:music", timers: "live:timers", weather: "live:weather" }; if (live[x.key]) return live[x.key]; }
        const bySc = { weather: "mdi:weather-partly-cloudy", music: "mdi:radio", timers: "mdi:timer-sand", agenda: "mdi:calendar-heart",
            routines: "mdi:playlist-check", explain: "mdi:brain", habits: "mdi:timeline-clock", info: "mdi:lightbulb-outline" };
        return bySc[x.scene] || bySc[x.kind] || "mdi:lightbulb-outline";
    }
    function timeLeft(end) {
        const s = Math.max(0, Math.round((end - now) / 1000));
        return s >= 3600 ? Math.floor(s / 3600) + "h" + String(Math.floor(s / 60) % 60).padStart(2, "0")
                         : Math.floor(s / 60) + ":" + String(s % 60).padStart(2, "0");
    }
    Repeater { // the car's: Live's .tab
        model: g.car ? g.keys : []
        Button {
            id: cb
            required property var modelData
            objectName: "glyph-" + modelData.key
            width: 60 * g.s; height: 68 * g.s
            padding: 0
            focusPolicy: Qt.StrongFocus
            Accessible.name: modelData.word
            onClicked: g.tap(modelData.key, cb.activeFocus)
            Keys.onReturnPressed: g.tap(modelData.key, true)
            Component.onCompleted: if (g.refocus === modelData.key) cb.forceActiveFocus()
            background: Rectangle {
                color: cb.down ? Theme.press : Qt.rgba(20 / 255, 16 / 255, 14 / 255, 0.86)
                topRightRadius: 16 * g.s; bottomRightRadius: 16 * g.s // the inner side; flat on the edge
                border.width: 1; border.color: Qt.rgba(233 / 255, 221 / 255, 211 / 255, 0.18)
                Rectangle { width: 1; height: parent.height; color: parent.color } // no border on the edge
                FocusRing { r: 16 * g.s }
            }
            contentItem: Item {
                Column {
                    anchors.centerIn: parent
                    spacing: 4 * g.s
                    Image { anchors.horizontalCenter: parent.horizontalCenter; source: "image://icon/" + cb.modelData.icon + "?c=d97757"
                            sourceSize: Qt.size(24 * g.s, 24 * g.s) }
                    Label {
                        objectName: "glyph-word"
                        width: cb.width - 6
                        horizontalAlignment: Text.AlignHCenter
                        elide: Text.ElideRight
                        text: cb.modelData.end > 0 ? g.timeLeft(cb.modelData.end) : cb.modelData.word
                        color: Theme.liveText
                        font.pixelSize: 11 * g.s
                    }
                }
            }
        }
    }
    Repeater {
        model: g.car ? [] : g.keys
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
