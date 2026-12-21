// Panel: the one panel (Main's window, a test's item): her face, her pages over it when one is asked for, her top bar
// over both
import QtQuick

FocusScope {
    id: w
    property string page: ""            // "": her face; "home", "settings": that page over it
    FaceView { anchors.fill: parent; visible: w.page === ""; topInset: bar.height }
    PagesView {
        anchors.fill: parent
        visible: w.page !== ""
        page: w.page
        topInset: bar.height
        onGo: (p) => w.page = p
    }
    TopBar {
        id: bar
        objectName: "top"
        anchors { left: parent.left; right: parent.right; top: parent.top }
        page: w.page
        focus: true
        onGo: (p) => w.page = p
    }
}
