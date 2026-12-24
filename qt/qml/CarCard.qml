// CarCard: one of her car cards on her Home where her core is the car's (Presenter.pageHost): as the car's Home row
// has it (ivx-hmi Frame): its sign, its title and the line its page gives, over the page itself as a card
// (ivx-card://NAME/index.html?kind=card), as high as the page says. Its head pressed: opened over Home (CarPage).
import QtQuick
import QtQuick.Controls.Basic
import QtQuick.Layouts
import QtWebEngine

Rectangle {
    id: cc
    property string plugin: ""
    property string title: ""
    property string glyph: "mdi:tune-variant"
    signal open()
    objectName: "car-card-" + plugin
    readonly property string text: title // the probe's text
    radius: Theme.cardRadius
    color: Theme.ground
    clip: true
    implicitHeight: head.height + web.height
    WebEngineProfile { id: own; offTheRecord: true } // one link per view (pagehost.h), nothing kept
    property QtObject link: null
    Component.onCompleted: link = Presenter.pageHost.view(own)
    Connections {
        target: cc.link
        function onTell(plugin, js) { if (plugin === cc.plugin) web.runJavaScript(js) }
    }
    AbstractButton {
        id: head
        objectName: "car-card-open-" + cc.plugin
        width: parent.width
        height: 56
        focusPolicy: Qt.StrongFocus
        Accessible.name: cc.title
        onClicked: cc.open()
        Keys.onReturnPressed: cc.open()
        background: Rectangle { color: head.down ? Qt.rgba(1, 1, 1, 0.06) : "transparent"; radius: Theme.cardRadius }
        contentItem: RowLayout {
            anchors { fill: parent; leftMargin: Theme.padX; rightMargin: Theme.padX }
            spacing: Theme.gap
            Rectangle {
                width: Theme.icon; height: Theme.icon; radius: Theme.icon / 2
                color: Theme.glass
                Image { anchors.centerIn: parent; source: "image://icon/" + cc.glyph; sourceSize: Qt.size(24, 24) }
            }
            ColumnLayout {
                spacing: 0
                Layout.fillWidth: true
                Label { objectName: "title"; text: cc.title; color: Theme.text; font.pixelSize: Theme.font * 1.1; font.weight: Font.DemiBold; elide: Text.ElideRight; Layout.fillWidth: true }
                Label { objectName: "line"; text: cc.link ? cc.link.line : ""; visible: text !== ""; color: Theme.text2; font.pixelSize: Theme.small; elide: Text.ElideRight; Layout.fillWidth: true }
            }
            Label { text: "›"; color: Theme.text2; font.pixelSize: 22 }
        }
    }
    WebEngineView {
        id: web
        objectName: "car-card-web-" + cc.plugin
        anchors { top: head.bottom; left: parent.left; right: parent.right }
        // as high as the page says (ivx.look height); nothing while it says nothing
        height: cc.link ? Math.min(cc.link.height, 420) : 0
        profile: own
        backgroundColor: Theme.ground
        url: cc.link && cc.plugin ? "ivx-card://" + cc.plugin + "/index.html?kind=card" : ""
        onNewWindowRequested: req => Qt.openUrlExternally(req.requestedUrl)
    }
}
