// HomePage: her home page (nina-pages.js "home", her web's right panel): the clock, and each plugin's card whose home
// card is data (Plugin.data has "home"), drawn from its Card. Her own home cards (her weather, radio, agenda, timers,
// routines, what she did) are web cards still: "on your phone" until they are data. Over her face (TopBar ⌂).
// Where her core is the car's (Presenter.pageHost), her car cards are here as the car's Home has them (CarCard), and
// one pressed is opened over Home (opened: its plugin; PagesView lays CarPage over).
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
    // her car cards that her core serves at her pages' door (pagedoor.go), as the car's Home has them
    readonly property var carCards: Presenter.pageHost ? [{plugin: "agenda", title: "Agenda", glyph: "mdi:calendar-month"}] : []
    property var opened: null // the car card opened over Home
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
        Repeater {
            model: hp.carCards
            Loader {
                required property var modelData
                width: col.width
                source: Qt.resolvedUrl("CarCard.qml")
                onLoaded: {
                    item.plugin = modelData.plugin; item.title = modelData.title; item.glyph = modelData.glyph
                    item.open.connect(() => hp.opened = modelData)
                }
            }
        }
        OnYourPhone { width: col.width; what: hp.carCards.length ? "Her weather, radio, timers and routines" : "Her weather, radio, agenda, timers and routines" }
    }
}
