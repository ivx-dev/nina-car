// Chat: her conversation in the lower part of her face (the user, 2026-12-21: "we use only lower part to show the
// dialog progress", not the phone's chat climbing over her face): the newest at the bottom, the person's on the right
// and hers on the left, semi-transparent, the older fading out upwards; it scrolls within its part, back to the newest
// with each new line. (Her choice cards join it once her panel types them.)
import QtQuick
import QtQuick.Controls.Basic

ListView {
    id: chat
    objectName: "chat"
    model: Presenter.conversation
    clip: true
    // live: her face card's bubbles as Live has them (nina-card.js .chat, .b, .user, .nina), Theme.carScale times its sizes:
    // 16 px, padding 8 12, corners 20, at most 82% wide, gap 8; hers rgba(60,60,60,.66); faded out over the top 35%
    property bool live: false
    readonly property real s: live ? Theme.carScale : 1
    spacing: live ? 8 * s : 6
    boundsBehavior: Flickable.StopAtBounds
    // short: its lines at the bottom of its part
    topMargin: Math.max(0, height - contentHeight)
    readonly property real fade: height * (live ? 0.35 : 0.5) // older lines fade out over the top of it
    // follow: kept at the newest as lines come and take their size, unless the person scrolled up to read
    property bool follow: true
    onMovementEnded: follow = atYEnd
    onCountChanged: { follow = true; Qt.callLater(positionViewAtEnd); }
    onContentHeightChanged: if (follow) Qt.callLater(positionViewAtEnd)
    onHeightChanged: if (follow) Qt.callLater(positionViewAtEnd)

    delegate: Item {
        id: line
        required property var modelData
        required property int index
        readonly property bool mine: modelData.who === "you"
        objectName: (mine ? "you:" : "nina:") + index
        readonly property string text: modelData.text // the probe's
        width: chat.width
        height: bubble.height
        // under the fade (the top half of its part): fainter the higher
        opacity: chat.live ? Math.max(0, Math.min(1, (y - chat.contentY + height * 0.5) / chat.fade))
                           : Math.max(0.12, Math.min(1, (y - chat.contentY + height * 0.6) / chat.fade))
        Rectangle {
            id: bubble
            x: line.mine ? line.width - width : 0
            readonly property real padX: chat.live ? 12 * chat.s : 13
            readonly property real padY: chat.live ? 8 * chat.s : 7
            readonly property real most: line.width * (chat.live ? 0.82 : 0.84)
            width: Math.min(words.implicitWidth + 2 * padX, most)
            height: words.implicitHeight + 2 * padY
            radius: chat.live ? 20 * chat.s : 16
            color: line.mine ? Qt.rgba(59 / 255, 110 / 255, 165 / 255, 0.62)
                 : chat.live ? Qt.rgba(60 / 255, 60 / 255, 60 / 255, 0.66) : Qt.rgba(30 / 255, 26 / 255, 24 / 255, 0.66)
            Label {
                id: words
                objectName: "text"
                x: bubble.padX; y: bubble.padY
                width: Math.min(implicitWidth, bubble.most - 2 * bubble.padX)
                font.pixelSize: chat.live ? 16 * chat.s : Theme.font
                lineHeight: chat.live ? 1.35 : 1
                text: line.modelData.text
                color: Theme.text
                wrapMode: Text.Wrap
            }
        }
    }
}
