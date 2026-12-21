// CardFrame: her card's frame (nina-ui.js Base.frame): her dark ground, a scene's frames behind (the first, then the
// next after 4 s), darkened at the top; a head (its icon in a glass circle, title, subtitle, controls on the right);
// its content. A scene not drawn (a Qt without its WebP plugin): her ground alone.
import QtQuick
import QtQuick.Controls.Basic
import QtQuick.Layouts

FocusScope {
    id: card
    property string scene: ""
    property int frames: 2
    property string icon: "mdi:tune-variant"
    property string title: ""
    property string sub: ""
    property bool alert: false
    default property alias content: body.data
    property alias controls: ctl.data
    implicitHeight: col.implicitHeight + 2 * Theme.padY
    activeFocusOnTab: false

    Rectangle {
        id: ground
        anchors.fill: parent
        radius: Theme.cardRadius
        color: Theme.ground
        clip: true
        property int shown: 1
        Timer { interval: 4000; running: card.frames > 1 && card.scene !== ""; onTriggered: ground.shown = 2; }
        Repeater {
            model: card.scene ? card.frames : 0
            Image {
                required property int index
                anchors.fill: parent
                fillMode: Image.PreserveAspectCrop
                verticalAlignment: Image.AlignTop
                asynchronous: true
                source: Presenter.scene(card.scene, index + 1)
                sourceSize.width: 600
                opacity: status === Image.Ready && ground.shown === index + 1 ? 1 : 0
                scale: opacity === 1 ? 1 : 1.06
                Behavior on opacity { NumberAnimation { duration: 1600 } }
                Behavior on scale { NumberAnimation { duration: 9000; easing.type: Easing.OutQuad } }
            }
        }
        Rectangle { // .bg::after: darker at the top, where the head is
            anchors.fill: parent
            gradient: Gradient {
                GradientStop { position: 0.0; color: Qt.rgba(10 / 255, 8 / 255, 7 / 255, 0.86) }
                GradientStop { position: 0.45; color: Qt.rgba(10 / 255, 8 / 255, 7 / 255, 0.55) }
                GradientStop { position: 1.0; color: Qt.rgba(10 / 255, 8 / 255, 7 / 255, 0.35) }
            }
        }
    }

    ColumnLayout {
        id: col
        anchors { left: parent.left; right: parent.right; top: parent.top }
        anchors.leftMargin: Theme.padX
        anchors.rightMargin: Theme.padX
        anchors.topMargin: Theme.padY
        spacing: Theme.gap
        RowLayout {
            spacing: Theme.gap
            Layout.fillWidth: true
            Rectangle {
                width: Theme.icon; height: Theme.icon; radius: Theme.icon / 2
                color: Theme.glass
                Image { anchors.centerIn: parent; source: "image://icon/" + card.icon; sourceSize: Qt.size(24, 24) }
            }
            ColumnLayout {
                spacing: 0
                Layout.fillWidth: true
                Label {
                    objectName: "title"
                    text: card.title
                    color: card.alert ? Theme.err : Theme.text
                    font.pixelSize: Theme.font * 1.1
                    font.weight: Font.DemiBold
                    elide: Text.ElideRight
                    Layout.fillWidth: true
                }
                Label {
                    objectName: "sub"
                    text: card.sub
                    visible: text !== ""
                    color: Theme.text2
                    font.pixelSize: Theme.font * 0.85
                    wrapMode: Text.Wrap
                    Layout.fillWidth: true
                }
            }
            Row { id: ctl; spacing: 6 }
        }
        Column {
            id: body
            Layout.fillWidth: true
            spacing: 4 // a form's rows apart (nina-ui.js .row: margin 8px 0, with the controls' own height)
        }
    }
}
