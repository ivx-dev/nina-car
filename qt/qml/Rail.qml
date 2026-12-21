// Rail: her pages (nina-pages.js): Home and Settings; a page whose content is web-only is not offered here
import QtQuick
import QtQuick.Controls.Basic

Column {
    id: r
    property int current: 0
    readonly property var pages: [{ name: "home", icon: "mdi:home-heart", title: "Home" }, { name: "settings", icon: "mdi:account-cog", title: "Settings" }]
    spacing: 6
    topPadding: Theme.gap
    Repeater {
        model: r.pages
        Button {
            id: b
            required property var modelData
            required property int index
            objectName: "page-" + modelData.name
            width: 52; height: 52
            padding: 0
            focusPolicy: Qt.StrongFocus
            Accessible.name: modelData.title
            focus: index === 0 // where her focus starts: Tab goes on from here (a rotary binding too)
            onClicked: r.current = index
            Keys.onReturnPressed: r.current = index
            background: Rectangle {
                radius: 26
                color: r.current === b.index ? Theme.accent : b.down ? Qt.rgba(1, 1, 1, 0.15) : Qt.rgba(0, 0, 0, 0.4)
                FocusRing { r: 26 }
            }
            contentItem: Item { Image { anchors.centerIn: parent; source: "image://icon/" + b.modelData.icon; sourceSize: Qt.size(24, 24) } }
        }
    }
}
