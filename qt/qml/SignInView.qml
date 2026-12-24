// SignInView: Google's page in her own window (GoogleSetup.inWindow: a build with Qt WebEngine), the car's way: a car
// has no browser (the user, 2026-12-24). Its sign-in ends on her loopback as in a browser (googlesignin.h). The web
// view keeps nothing: an off-the-record profile, no cookie or Google session left in her profile after it. Its agent
// is the engine's own, unchanged (ivx-controller, 2026-12-24: nobody changes it to get past Google); where Google
// turns the view away, "In the browser" is the way through on a desktop (GoogleSetup.useBrowser).
import QtQuick
import QtQuick.Controls.Basic
import QtQuick.Layouts
import QtWebEngine

Rectangle {
    id: v
    objectName: "setup-web"
    color: Theme.ground
    signal back()
    WebEngineProfile { id: kept; offTheRecord: true }
    ColumnLayout {
        anchors.fill: parent
        spacing: 0
        RowLayout {
            Layout.fillWidth: true
            Layout.margins: Theme.gap
            Label { text: "Google"; color: Theme.text; font.pixelSize: Theme.font; font.weight: Font.Medium; Layout.fillWidth: true }
            Button { // the system's browser instead (a desktop's; a car has none)
                id: out
                objectName: "setup-web-browser"
                visible: GoogleSetup.browserKnown
                text: "In the browser"
                focusPolicy: Qt.StrongFocus
                Keys.onReturnPressed: clicked()
                onClicked: GoogleSetup.useBrowser()
                implicitHeight: Theme.control
                leftPadding: 16; rightPadding: 16
                contentItem: Label { text: out.text; color: Theme.text; font.pixelSize: Theme.font
                                     horizontalAlignment: Text.AlignHCenter; verticalAlignment: Text.AlignVCenter }
                background: Rectangle { radius: height / 2; color: Theme.field; border.color: Theme.fieldBorder }
            }
            Button { // a ghost button, her look (SetupPage's Act)
                id: back
                objectName: "setup-web-back"
                // signing in: Back stops it; a refusal's link (or Google's terms) open: back to the setup's step it was
                // opened from, its Try again there (the owner, 2026-12-24)
                text: GoogleSetup.step === "signin" && GoogleSetup.busy ? "Back" : "Back to setup"
                focusPolicy: Qt.StrongFocus
                Keys.onReturnPressed: clicked()
                onClicked: v.back()
                implicitHeight: Theme.control
                leftPadding: 16; rightPadding: 16
                contentItem: Label { text: back.text; color: Theme.text; font.pixelSize: Theme.font
                                     horizontalAlignment: Text.AlignHCenter; verticalAlignment: Text.AlignVCenter }
                background: Rectangle { radius: height / 2; color: Theme.field; border.color: Theme.fieldBorder }
            }
        }
        ProgressBar { Layout.fillWidth: true; visible: web.loading; from: 0; to: 100; value: web.loadProgress }
        WebEngineView {
            id: web
            objectName: "setup-web-view"
            Layout.fillWidth: true
            Layout.fillHeight: true
            profile: kept
            url: GoogleSetup.shown
            onNewWindowRequested: req => req.openIn(web) // a page's own new window: here as well
        }
    }
}
