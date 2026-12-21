// SettingsPage: her settings: her voice and ears (her prefs), and each plugin's card whose settings are data
// (Plugin.data has "settings"), drawn from its Card. Cards in columns as the window's width allows, scrolling.
import QtQuick
import QtQuick.Controls.Basic

Flickable {
    id: sp
    objectName: "view-settings"
    contentHeight: flow.implicitHeight + 2 * Theme.gap
    clip: true
    boundsBehavior: Flickable.StopAtBounds
    ScrollBar.vertical: ScrollBar { width: 6; contentItem: Rectangle { radius: 3; color: Qt.rgba(1, 1, 1, 0.18) } }
    readonly property int cols: Math.max(1, Math.floor((width - Theme.gap) / 520))
    readonly property real cardWidth: (width - Theme.gap * (cols + 1)) / cols
    readonly property var dataPlugins: Presenter.plugins.filter(p => (p.data || []).indexOf("settings") >= 0)
    Flow {
        id: flow
        x: Theme.gap
        y: Theme.gap
        width: sp.width - 2 * Theme.gap
        spacing: Theme.gap
        PrefsCard { width: sp.cardWidth }
        Repeater {
            model: sp.dataPlugins
            PluginCard {
                required property var modelData
                width: sp.cardWidth
                plugin: modelData.name
                fallbackTitle: modelData.title || modelData.name
            }
        }
        PanelCard { width: sp.cardWidth }
    }
}
