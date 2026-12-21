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
        currentIndex: pv.page === "settings" ? 1 : 0
        HomePage {}
        SettingsPage {}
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
