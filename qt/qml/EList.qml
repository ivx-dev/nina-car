// list: things, each with a time (its column only when one has a time), its name, its words, a mark (chosen: its
// name underlined; over: her warning ground) and a button of its own
import QtQuick
import QtQuick.Controls.Basic
import QtQuick.Layouts

Column {
    id: l
    property var d
    property var ctx
    property bool inRow
    objectName: "list"
    readonly property bool timed: (d.items || []).some(i => !!i.at)
    Repeater {
        model: l.d.items || []
        Rectangle {
            id: item
            required property var modelData
            required property int index
            objectName: "item:" + (modelData.what || index)
            width: l.width
            implicitHeight: row.implicitHeight + 14
            radius: modelData.mark === "over" ? 8 : 0
            color: modelData.mark === "over" ? Theme.over : "transparent"
            Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: 1; color: Theme.line }
            RowLayout {
                id: row
                anchors { left: parent.left; right: parent.right; verticalCenter: parent.verticalCenter }
                spacing: Theme.gap
                Label {
                    visible: l.timed
                    text: item.modelData.at ? Qt.formatTime(new Date(item.modelData.at * 1000), "HH:mm") : ""
                    color: Theme.when
                    font.pixelSize: Theme.font * 0.82
                    Layout.preferredWidth: 46
                }
                ColumnLayout {
                    spacing: 1
                    Layout.fillWidth: true
                    Label {
                        text: item.modelData.what || ""
                        color: Theme.text
                        font.weight: Font.DemiBold
                        font.underline: item.modelData.mark === "chosen"
                        Layout.fillWidth: true
                        wrapMode: Text.Wrap
                    }
                    Label {
                        visible: !!item.modelData.text
                        text: item.modelData.text || ""
                        color: Theme.label
                        font.pixelSize: Theme.font * 0.88
                        Layout.fillWidth: true
                        wrapMode: Text.Wrap
                    }
                }
                Loader {
                    active: !!item.modelData.button
                    Layout.alignment: Qt.AlignVCenter
                    Component.onCompleted: if (active) setSource("EButton.qml", { d: item.modelData.button, ctx: l.ctx, inRow: true, what: item.modelData.what || "" })
                }
            }
        }
    }
}
