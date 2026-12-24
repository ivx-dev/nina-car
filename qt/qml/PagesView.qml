// PagesView: her pages over her face (shell.html upright: side.html?page=… full, "Nina" back to her face): her home page or
// her settings, the panel's whole size under her top bar. Escape, or "Nina", brings her face back.
import QtQuick
import QtQuick.Controls.Basic
import QtQuick.Layouts

Rectangle {
    id: pv
    property string page: ""
    property real topInset: 56
    signal go(string page)
    color: Theme.page
    Keys.onEscapePressed: pv.go("")
    StackLayout {
        anchors { fill: parent; topMargin: pv.topInset; bottomMargin: 64 }
        currentIndex: pv.page === "settings" ? 1 : pv.page === "setup" ? 2 : 0
        Item { // her home page, and a car card opened over it (CarPage)
            HomePage { id: home; anchors.fill: parent }
            Loader {
                id: opened
                anchors.fill: parent
                active: home.opened !== null
                source: active ? Qt.resolvedUrl("CarPage.qml") : ""
                onLoaded: { item.plugin = home.opened.plugin; item.title = home.opened.title; item.forceActiveFocus() }
                Connections { target: opened.item; ignoreUnknownSignals: true; function onClose() { home.opened = null } }
            }
        }
        Item { // her settings: Live's own cards in a web view where her window has one (Presenter.settingsPage), else her Qt cards
            SettingsPage { anchors.fill: parent; visible: !web.active }
            Loader {
                id: web
                anchors.fill: parent
                active: pv.page === "settings" && Presenter.settingsPage.toString() !== ""
                source: active ? Qt.resolvedUrl("SettingsWeb.qml") : ""
            }
        }
        Loader { // her Google setup (a profile's window with Qt NetworkAuth: the desktop's build)
            id: setup
            active: pv.page === "setup"
            source: active ? Qt.resolvedUrl("SetupPage.qml") : ""
            Connections { target: setup.item; ignoreUnknownSignals: true; function onLeave() { pv.go(""); } }
        }
    }
    Button { // her name: back to her face (shell.html #toNina)
        id: back
        objectName: "page-nina"
        anchors { horizontalCenter: parent.horizontalCenter; bottom: parent.bottom; bottomMargin: 12 }
        focusPolicy: Qt.StrongFocus
        Keys.onReturnPressed: pv.go("")
        onClicked: pv.go("")
        leftPadding: 12; rightPadding: 18; topPadding: 10; bottomPadding: 10
        contentItem: Row {
            spacing: 8
            Rectangle { width: 22; height: 22; radius: 11
                gradient: Gradient { GradientStop { position: 0; color: "#ffd9a8" } GradientStop { position: 1; color: "#c96f2e" } } }
            Label { text: "Nina"; color: "white"; font.weight: Font.Medium; anchors.verticalCenter: parent.verticalCenter }
        }
        background: Rectangle { radius: height / 2; color: back.down ? Theme.press : Theme.accent; FocusRing { r: back.height / 2 } }
    }
}
