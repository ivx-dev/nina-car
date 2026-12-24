// Chat: her conversation in the lower part of her face (the user, 2026-12-21: "we use only lower part to show the
// dialog progress", not the phone's chat climbing over her face): the newest at the bottom, the person's on the right
// and hers on the left, semi-transparent, the older fading out upwards; it scrolls within its part, back to the newest
// with each new line. Her cards that ask are in it too, where they were asked (ChoiceCard, Live's nina-choice.js).
import QtQuick
import QtQuick.Controls.Basic

ListView {
    id: chat
    objectName: "chat"
    model: Presenter.conversation
    clip: true
    // live: her face card's bubbles as Live has them (nina-card.js .chat, .b, .user, .nina), at Live's own sizes:
    // 16 px, padding 8 12, corners 20, at most 82% wide, gap 8; hers rgba(60,60,60,.66); faded out over the top 35%
    property bool live: false
    readonly property real s: 1
    spacing: live ? 8 * s : 6
    boundsBehavior: Flickable.StopAtBounds
    // short: its lines at the bottom of its part
    topMargin: Math.max(0, height - contentHeight)
    readonly property real fade: height * (live ? 0.35 : 0.5) // older lines fade out over the top of it
    // follow: kept at the newest as lines come and take their size, unless the person scrolled up to read
    property bool follow: true
    // asking: the newest line is an open card of hers taller than this part (the car's 164 px hold no question with
    // three 48 px options): its top is shown, the question first, its options scrolled to from there
    readonly property bool asking: count > 0 && model[count - 1] && model[count - 1].who === "card" && model[count - 1].card.state === "open"
    function newest() {
        if (!follow) return; // the person scrolled meanwhile: a call queued before it does not take them back
        const it = asking ? itemAtIndex(count - 1) : null;
        if (it && it.height > height) positionViewAtIndex(count - 1, ListView.Beginning);
        else positionViewAtEnd();
    }
    onMovementEnded: follow = atYEnd || (asking && itemAtIndex(count - 1) && contentY >= itemAtIndex(count - 1).y - 1)
    onCountChanged: { follow = true; Qt.callLater(newest); }
    onContentHeightChanged: if (follow) Qt.callLater(newest)
    onHeightChanged: if (follow) Qt.callLater(newest)

    // styled: the person's words as Live draws them (nina-card.js bubble()): the utterances as the endpointer split
    // them, a thin cut between two; words still forming fainter and slanted (.seg.live: opacity .62, italic)
    function esc(x) { return String(x).replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;"); }
    function styled(parts) {
        return parts.map(p => p.final ? esc(p.text) : "<i><font color=\"#9e" + String(Theme.text).slice(1) + "\">" + esc(p.text) + "</font></i>")
                    .join("&nbsp;<font color=\"#73" + String(Theme.text).slice(1) + "\">\u2502</font>&nbsp;");
    }
    // the dots: a hearing open and no word of it yet, while she is not asleep (Live: hub.listening, status.awake !== false)
    footer: Item {
        width: chat.width
        readonly property bool on: Presenter.listeningTo >= 0 && Presenter.status.awake !== false
        height: on ? dots.height + chat.spacing : 0
        visible: on
        Rectangle {
            id: dots
            objectName: "listening"
            anchors.right: parent.right
            y: chat.spacing
            width: dotsText.implicitWidth + 24 * chat.s
            height: dotsText.implicitHeight + 12 * chat.s
            radius: chat.live ? 20 * chat.s : 16
            color: Qt.rgba(59 / 255, 110 / 255, 165 / 255, 0.45)
            Label {
                id: dotsText
                anchors.centerIn: parent
                text: "\u2022\u2022\u2022"
                font.pixelSize: chat.live ? 16 * chat.s : Theme.font
                font.letterSpacing: 3
                color: "white"
                // Live's ninadots: the dots come one by one, 1.2 s, in four steps
                property int step: 3
                width: implicitWidth
                clip: true
                Timer { interval: 300; repeat: true; running: dots.visible; onTriggered: dotsText.step = (dotsText.step + 1) % 4 }
                Rectangle { anchors.right: parent.right; width: parent.implicitWidth * (3 - parent.step) / 3; height: parent.height; color: dots.color }
            }
        }
    }

    delegate: Item {
        id: line
        required property var modelData
        required property int index
        readonly property bool mine: modelData.who === "you"
        readonly property bool note: modelData.who === "note" // her note, shown when her voice is off: centred, no bubble
        readonly property bool isCard: modelData.who === "card" // a card of hers that asks: the whole width
        objectName: (mine ? "you:" : note ? "note:" : isCard ? "choice:" : "nina:") + index
        readonly property string text: modelData.text // the probe's
        width: chat.width
        height: isCard ? (choice.item ? choice.item.height : 0) : bubble.height
        Loader {
            id: choice
            active: line.isCard
            width: line.width
            sourceComponent: ChoiceCard {
                width: line.width
                view: line.modelData.card
                more: !!line.modelData.more
                busy: line.modelData.busy || ""
                closedText: line.modelData.closed || ""
                s: chat.live ? chat.s : 1
                fontSize: chat.live ? 16 * chat.s : Theme.font
            }
        }
        // under the fade (the top half of its part): fainter the higher
        // Live: an open bubble .92, an aside's .55 (.b.live, .user.aside)
        readonly property real own: modelData.aside ? 0.55 : modelData.live ? 0.92 : 1
        // an open card is not faded: it is still asked
        opacity: isCard && modelData.card.state === "open" ? 1 : own * (chat.live ? Math.max(0, Math.min(1, (y - chat.contentY + height * 0.5) / chat.fade))
                                  : Math.max(0.12, Math.min(1, (y - chat.contentY + height * 0.6) / chat.fade)))
        Rectangle {
            id: bubble
            visible: !line.isCard
            x: line.mine ? line.width - width : line.note ? (line.width - width) / 2 : 0
            readonly property real padX: chat.live ? 12 * chat.s : 13
            readonly property real padY: chat.live ? 8 * chat.s : 7
            readonly property real most: line.width * (chat.live ? 0.82 : 0.84)
            width: Math.min(words.implicitWidth + 2 * padX, most)
            height: words.implicitHeight + 2 * padY
            radius: chat.live ? 20 * chat.s : 16
            color: line.note ? "transparent" : line.mine ? Qt.rgba(59 / 255, 110 / 255, 165 / 255, 0.62)
                 : chat.live ? Qt.rgba(60 / 255, 60 / 255, 60 / 255, 0.66) : Qt.rgba(30 / 255, 26 / 255, 24 / 255, 0.66)
            Label {
                id: words
                objectName: "text"
                x: bubble.padX; y: bubble.padY
                width: Math.min(implicitWidth, bubble.most - 2 * bubble.padX)
                font.pixelSize: (chat.live ? 16 * chat.s : Theme.font) * (line.note ? 0.9 : 1)
                font.italic: line.note || !!line.modelData.aside
                lineHeight: chat.live ? 1.35 : 1
                readonly property var parts: line.modelData.parts || []
                textFormat: parts.length ? Text.StyledText : Text.PlainText
                text: parts.length ? chat.styled(parts) : line.modelData.text
                color: line.note ? Theme.note : Theme.text
                wrapMode: Text.Wrap
            }
        }
    }
}
