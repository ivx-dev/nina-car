// Picker: her profiles, as a browser's (the user, 2026-12-21: "like right now i have few chrome profiles"): one button
// each (its account's name; "Nina — new" until her setup links one), and "Add": a new profile, its folder prepared,
// her core started on it and her setup opened. The one chosen becomes this window's (Profiles.chosen).
import QtQuick
import QtQuick.Controls.Basic
import QtQuick.Layouts

ApplicationWindow {
    id: w
    visible: true
    title: "Nina — profiles"
    color: Theme.ground
    font.family: Theme.family
    font.pixelSize: Theme.font
    palette { window: Theme.ground; windowText: Theme.text; text: Theme.text; buttonText: Theme.text; highlight: Theme.accent }
    ColumnLayout {
        anchors { fill: parent; margins: 24 }
        spacing: 12
        Label { text: "Who is it?"; color: Theme.text; font.pixelSize: 26; font.weight: Font.Light; Layout.bottomMargin: 8 }
        Repeater {
            model: Profiles.list
            Button {
                id: b
                required property var modelData
                required property int index
                objectName: "profile-" + modelData.id
                readonly property string label: modelData.title
                text: label
                Layout.fillWidth: true
                implicitHeight: 52
                focus: index === 0
                focusPolicy: Qt.StrongFocus
                Keys.onReturnPressed: Profiles.choose(modelData.id)
                onClicked: Profiles.choose(modelData.id)
                contentItem: Row {
                    spacing: 12
                    leftPadding: 8
                    Rectangle { width: 30; height: 30; radius: 15; anchors.verticalCenter: parent.verticalCenter
                        gradient: Gradient { GradientStop { position: 0; color: "#ffd9a8" } GradientStop { position: 1; color: "#c96f2e" } } }
                    Label { text: b.label; color: Theme.text; anchors.verticalCenter: parent.verticalCenter; elide: Text.ElideRight }
                }
                background: Rectangle { radius: 14; color: b.down ? Theme.press : Qt.rgba(1, 1, 1, 0.06); border.color: Theme.fieldBorder; FocusRing { r: 14 } }
            }
        }
        Button {
            id: add
            objectName: "add-profile"
            text: "Add a profile"
            enabled: Profiles.busy === ""
            Layout.fillWidth: true
            implicitHeight: 52
            focus: Profiles.list.length === 0
            focusPolicy: Qt.StrongFocus
            Keys.onReturnPressed: Profiles.add()
            onClicked: Profiles.add()
            contentItem: Label { text: "+  " + add.text; color: "white"; horizontalAlignment: Text.AlignHCenter; verticalAlignment: Text.AlignVCenter }
            background: Rectangle { radius: 14; color: add.down ? Theme.press : add.enabled ? Theme.accent : Theme.track; FocusRing { r: 14 } }
        }
        Label { objectName: "picker-busy"; visible: Profiles.busy !== ""; text: Profiles.busy; color: Theme.text2 }
        Label { objectName: "picker-fault"; visible: Profiles.fault !== ""; text: Profiles.fault; color: Theme.err; wrapMode: Text.Wrap; Layout.fillWidth: true }
        Item { Layout.fillHeight: true }
    }
}
