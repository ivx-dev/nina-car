// HomePage: her home page (nina-pages.js "home", her web's right panel): the clock, and each plugin's card whose home
// card is data (Plugin.data has "home"), drawn from its Card. Her own home cards (her weather, radio, agenda, timers,
// routines, what she did) are web cards still: "on your phone" until they are data. Over her face (TopBar ⌂).
import QtQuick
import QtQuick.Controls.Basic

Flickable {
    id: hp
    objectName: "view-home"
    contentHeight: col.implicitHeight + 2 * Theme.gap
    clip: true
    boundsBehavior: Flickable.StopAtBounds
    ScrollBar.vertical: ScrollBar { width: 6; contentItem: Rectangle { radius: 3; color: Qt.rgba(1, 1, 1, 0.18) } }
    readonly property var dataPlugins: Presenter.plugins.filter(p => (p.data || []).indexOf("home") >= 0)
    property date now: new Date()
    Timer { interval: 10000; repeat: true; running: hp.visible; triggeredOnStart: true; onTriggered: hp.now = new Date() }
    Column {
        id: col
        x: Theme.gap; y: Theme.gap
        width: hp.width - 2 * Theme.gap
        spacing: Theme.gap
        Column { // the clock (side.html's)
            objectName: "clock"
            width: parent.width
            topPadding: 8; bottomPadding: 8
            Label { objectName: "clock-time"; text: Qt.formatTime(hp.now, "HH:mm"); color: Theme.text; font.pixelSize: 56; font.weight: Font.Light }
            Label { text: hp.now.toLocaleDateString(Qt.locale(), "dddd d MMMM"); color: Theme.text2 }
        }
        Repeater {
            model: hp.dataPlugins
            PluginCard {
                required property var modelData
                width: col.width
                plugin: modelData.name
                fallbackTitle: modelData.title || modelData.name
            }
        }
        OnYourPhone { width: col.width; what: "Her weather, radio, agenda, timers and routines" }
    }
}
