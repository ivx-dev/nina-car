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
    spacing: 6
    boundsBehavior: Flickable.StopAtBounds
    // short: its lines at the bottom of its part
    topMargin: Math.max(0, height - contentHeight)
    readonly property real fade: height * 0.5 // the top half: older lines fade out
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
        opacity: Math.max(0.12, Math.min(1, (y - chat.contentY + height * 0.6) / chat.fade))
        Rectangle {
            id: bubble
            x: line.mine ? line.width - width : 0
            width: Math.min(words.implicitWidth + 26, line.width * 0.84)
            height: words.implicitHeight + 14
            radius: 16
            color: line.mine ? Qt.rgba(59 / 255, 110 / 255, 165 / 255, 0.62) : Qt.rgba(30 / 255, 26 / 255, 24 / 255, 0.66)
            Label {
                id: words
                objectName: "text"
                x: 13; y: 7
                width: Math.min(implicitWidth, line.width * 0.84 - 26)
                text: line.modelData.text
                color: Theme.text
                wrapMode: Text.Wrap
            }
        }
    }
}
