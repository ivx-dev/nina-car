// PanelCard: where her panel is reached, as bound (Facts.panel): her web (a random port when the app started her core:
// open it in a browser on this machine) and her gRPC (this app's own socket). Selectable, to be copied.
import QtQuick
import QtQuick.Controls.Basic
import QtQuick.Layouts

CardFrame {
    id: pc
    objectName: "panel"
    scene: "explain"
    icon: "mdi:account-cog"
    title: "Her panel"
    sub: "where her screens reach her"
    readonly property string web: Presenter.panel.web || ""
    readonly property string grpc: Presenter.panel.grpc || ""
    // url: "host:port" as http://host:port; a socket (unix:///…) as it is
    function url(a) { return !a ? "" : /^[a-z-]+:\/\//.test(a) ? a : "http://" + a; }
    GridLayout {
        width: parent ? parent.width : 0
        columns: 2
        columnSpacing: Theme.gap
        rowSpacing: 6
        Label { text: "Web"; color: Theme.label; Layout.preferredWidth: Theme.labelWidth * 0.6 }
        TextEdit {
            objectName: "panel-web"
            Layout.fillWidth: true
            text: pc.url(pc.web)
            readOnly: true; selectByMouse: true; activeFocusOnTab: true
            color: Theme.text; selectionColor: Theme.accent
            font.pixelSize: Theme.font; wrapMode: TextEdit.WrapAnywhere
        }
        Label { text: "gRPC"; color: Theme.label; Layout.preferredWidth: Theme.labelWidth * 0.6 }
        TextEdit {
            objectName: "panel-grpc"
            Layout.fillWidth: true
            text: pc.grpc
            readOnly: true; selectByMouse: true; activeFocusOnTab: true
            color: Theme.text2; selectionColor: Theme.accent
            font.pixelSize: Theme.small; wrapMode: TextEdit.WrapAnywhere
        }
    }
    Label {
        objectName: "panel-account"
        visible: Presenter.profile !== ""
        text: Presenter.account ? "Her profile: " + Presenter.account : "Her profile is new: her setup links a Google account to it"
        color: Theme.text2
        font.pixelSize: Theme.small
        wrapMode: Text.Wrap
        width: parent ? parent.width : 0
    }
    Loader { // her guided setup, in the browser on her web
        active: !!pc.web && !pc.web.startsWith("unix:")
        sourceComponent: Component { EButton { d: ({ text: Presenter.account ? "Set her up again" : "Set her up", ghost: true, act: { path: "setup" } }); ctx: pc; inRow: false } }
    }
    function buttonName(text, what) { return "panel-setup"; }
    function nameOf(name) { return "panel." + name; }
    function act(a) { Presenter.openSetup(); }
    Label {
        visible: !pc.web && !pc.grpc
        text: "Her panel has not said where it is."
        color: Theme.empty
        font.pixelSize: Theme.small
    }
}
