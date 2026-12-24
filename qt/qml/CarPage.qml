// CarPage: one of her car cards opened over her Home (the car's card opened over Home: kind=full), as high as Home;
// its head has its title and ✕ (or Escape) back to Home.
import QtQuick
import QtQuick.Controls.Basic
import QtQuick.Layouts
import QtWebEngine

Rectangle {
    id: cp
    property string plugin: ""
    property string title: ""
    signal close()
    objectName: "car-page-" + plugin
    color: Theme.page
    focus: true
    Keys.onEscapePressed: cp.close()
    WebEngineProfile { id: own; offTheRecord: true }
    property QtObject link: null
    Component.onCompleted: link = Presenter.pageHost.view(own)
    Connections {
        target: cp.link
        function onTell(plugin, js) { if (plugin === cp.plugin) web.runJavaScript(js) }
    }
    RowLayout {
        id: head
        anchors { top: parent.top; left: parent.left; right: parent.right; leftMargin: Theme.padX; rightMargin: 6 }
        height: 48
        Label { text: cp.title; color: Theme.text; font.pixelSize: Theme.font * 1.15; font.weight: Font.DemiBold; elide: Text.ElideRight; Layout.fillWidth: true }
        Button {
            id: shut
            objectName: "car-page-close"
            text: "✕"
            Accessible.name: "Back to Home"
            flat: true
            onClicked: cp.close()
            contentItem: Label { text: shut.text; color: Theme.text; font.pixelSize: 18; horizontalAlignment: Text.AlignHCenter }
        }
    }
    WebEngineView {
        id: web
        objectName: "car-page-web"
        anchors { top: head.bottom; left: parent.left; right: parent.right; bottom: parent.bottom; leftMargin: Theme.padX; rightMargin: Theme.padX }
        profile: own
        backgroundColor: Theme.page
        url: cp.link && cp.plugin ? "ivx-card://" + cp.plugin + "/index.html?kind=full" : ""
        onNewWindowRequested: req => Qt.openUrlExternally(req.requestedUrl)
    }
}
