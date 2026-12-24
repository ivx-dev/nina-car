// SetupPage: her Google setup in her own window (GoogleSetup: the steps, each checked before the next): the person's
// services, Google's sign-in (in her window with Qt WebEngine, else in the browser), what Google allowed, her projects and keys made in the person's account
// on their yes, each key checked, and her core started again with them. Over her face like her other pages.
import QtQuick
import QtQuick.Controls.Basic
import QtQuick.Layouts

Flickable {
    id: sp
    objectName: "view-setup"
    contentHeight: col.implicitHeight + 2 * Theme.padY
    clip: true
    boundsBehavior: Flickable.StopAtBounds
    ScrollBar.vertical: ScrollBar { width: 6; contentItem: Rectangle { radius: 3; color: Qt.rgba(1, 1, 1, 0.18) } }
    readonly property string step: GoogleSetup.step
    signal leave() // done: back to her face (her core starting again with her keys)
    Item { objectName: "setup-step"; readonly property string text: sp.step } // the probe's: the step it is at
    interactive: !web.active
    // Google's page in her window (GoogleSetup.inWindow), over this page while it is shown
    Loader {
        id: web
        z: 10
        x: 0; y: sp.contentY; width: sp.width; height: sp.height
        active: GoogleSetup.inWindow && GoogleSetup.shown !== ""
        source: active ? Qt.resolvedUrl("SignInView.qml") : ""
        Connections { target: web.item; ignoreUnknownSignals: true
                      function onBack() { if (GoogleSetup.step === "signin" && GoogleSetup.busy) GoogleSetup.cancel(); else GoogleSetup.closePage(); } }
    }

    component Act: Button { // her orange button (EButton's look), or a ghost one
        id: b
        property bool ghost: false
        focusPolicy: Qt.StrongFocus
        Keys.onReturnPressed: clicked()
        implicitHeight: Theme.control
        leftPadding: 16; rightPadding: 16
        contentItem: Label { text: b.text; color: "white"; font.pixelSize: Theme.font; horizontalAlignment: Text.AlignHCenter; verticalAlignment: Text.AlignVCenter }
        background: Rectangle {
            radius: height / 2
            color: b.ghost ? Theme.field : (b.down ? Theme.press : Theme.accent)
            border.color: b.ghost ? Theme.fieldBorder : "transparent"
            opacity: b.enabled ? 1 : 0.5
            FocusRing { r: b.height / 2 }
        }
    }
    component Note: Label {
        Layout.fillWidth: true
        wrapMode: Text.Wrap
        color: Theme.note
        font.pixelSize: Theme.small
    }

    ColumnLayout {
        id: col
        x: Theme.padX
        y: Theme.padY
        width: sp.width - 2 * Theme.padX
        spacing: Theme.gap

        Label { text: "Her Google"; color: Theme.text; font.pixelSize: Theme.font + 4; font.weight: Font.Medium }
        Note {
            objectName: "setup-unavailable"
            visible: !GoogleSetup.available
            text: GoogleSetup.why
            color: Theme.warn
        }
        Label {
            objectName: "setup-account"
            visible: GoogleSetup.account !== ""
            text: "Google account: " + GoogleSetup.account
            color: Theme.text2
            font.pixelSize: Theme.small
        }

        // choose: the person's services
        ColumnLayout {
            visible: sp.step === "choose" && GoogleSetup.available
            Layout.fillWidth: true
            spacing: Theme.gap
            Note { text: "Choose what Nina may use. You sign in at Google" + (GoogleSetup.inWindow ? ", on its own page here" : " in your browser") + ": Nina never sees your password. She then makes her own projects and keys in your account, so their use counts on your free quota, not anyone else's."; color: Theme.text2; font.pixelSize: Theme.font - 1 }
            Repeater {
                model: GoogleSetup.services
                RowLayout {
                    required property var modelData
                    Layout.fillWidth: true
                    spacing: Theme.gap
                    HerSwitch {
                        objectName: "setup-service-" + modelData.id
                        checked: modelData.chosen
                        onToggled: GoogleSetup.choose(modelData.id, checked)
                    }
                    ColumnLayout {
                        Layout.fillWidth: true
                        spacing: 0
                        Label { text: modelData.title; color: Theme.text; font.pixelSize: Theme.font }
                        Note { text: modelData.why + (modelData.warn ? " (Google warns that Nina's app is not verified yet)" : "") }
                    }
                }
            }
            Note { text: "Her tasks' Gemini key is always made: it is what she thinks with." }
            Act { objectName: "setup-signin"; text: "Sign in with Google"; onClicked: GoogleSetup.signIn() }
        }

        // signin: Google's page is open in the browser
        ColumnLayout {
            visible: sp.step === "signin"
            Layout.fillWidth: true
            spacing: Theme.gap
            Label { objectName: "setup-waiting"; visible: GoogleSetup.busy; Layout.fillWidth: true; wrapMode: Text.Wrap
                    text: GoogleSetup.inWindow ? "Google's sign-in: choose your account and allow what Nina asks."
                                               : "Google's sign-in is open in your browser. Choose your account there and allow what Nina asks."
                    color: Theme.text; font.pixelSize: Theme.font }
            RowLayout {
                spacing: Theme.gap
                Act { objectName: "setup-open-again"; visible: GoogleSetup.busy; ghost: true; text: "Open it again"; onClicked: GoogleSetup.openPage() }
                Act { objectName: "setup-cancel"; visible: GoogleSetup.busy; ghost: true; text: "Stop"; onClicked: GoogleSetup.cancel() }
                Act { objectName: "setup-signin-again"; visible: !GoogleSetup.busy; text: "Sign in"; onClicked: GoogleSetup.signIn() }
            }
        }

        // check: what Google allowed
        ColumnLayout {
            visible: sp.step === "check"
            Layout.fillWidth: true
            spacing: Theme.gap
            Label { objectName: "setup-missing"; visible: GoogleSetup.missing.length > 0; Layout.fillWidth: true; wrapMode: Text.Wrap
                    text: "Google did not allow: " + GoogleSetup.missing.join(", ") + ". Nina can go on without them, or you sign in again and allow them."
                    color: Theme.warn; font.pixelSize: Theme.font }
            RowLayout {
                spacing: Theme.gap
                Act { objectName: "setup-signin-retry"; text: "Sign in again"; onClicked: GoogleSetup.signIn() }
                Act { objectName: "setup-go-on"; visible: GoogleSetup.missing.length > 0 && GoogleSetup.problem === ""; ghost: true; text: "Go on without them"; onClicked: GoogleSetup.goOn() }
            }
        }

        // projects: what will be made, made on the person's yes
        ColumnLayout {
            visible: sp.step === "projects"
            Layout.fillWidth: true
            spacing: Theme.gap
            Label { objectName: "setup-plan"; Layout.fillWidth: true; wrapMode: Text.Wrap; text: GoogleSetup.plan; color: Theme.text; font.pixelSize: Theme.font - 1 }
            RowLayout {
                spacing: Theme.gap
                Act { objectName: "setup-make"; visible: !GoogleSetup.busy; text: GoogleSetup.problem === "" ? "Make them" : "Try again"; onClicked: GoogleSetup.make() }
                Act { objectName: "setup-terms"; visible: GoogleSetup.terms; ghost: true; text: "Open Google Cloud"; onClicked: GoogleSetup.openTerms() }
                Act { objectName: "setup-stop"; visible: GoogleSetup.busy; ghost: true; text: "Stop"; onClicked: GoogleSetup.cancel() }
            }
        }

        // keys checked; done
        ColumnLayout {
            visible: sp.step === "keys" || sp.step === "done"
            Layout.fillWidth: true
            spacing: Theme.gap
            Label { objectName: "setup-done"; visible: sp.step === "done"; Layout.fillWidth: true; wrapMode: Text.Wrap
                    text: "Her Google is set up. Nina starts again to take her keys."; color: Theme.text; font.pixelSize: Theme.font }
            Act { objectName: "setup-restart"; visible: sp.step === "done"; text: "Start Nina again"; onClicked: { GoogleSetup.restartHer(); sp.leave(); } }
            Act { objectName: "setup-keys-again"; visible: sp.step === "keys" && !GoogleSetup.busy; text: "Try again"; onClicked: GoogleSetup.make() }
        }

        // what was done, a line each; the last refusal and what to do
        BusyIndicator { objectName: "setup-busy"; visible: GoogleSetup.busy; running: visible; implicitWidth: 28; implicitHeight: 28 }
        Repeater {
            model: GoogleSetup.lines
            Label { required property string modelData; text: "✓ " + modelData; color: Theme.text2; font.pixelSize: Theme.small; Layout.fillWidth: true; wrapMode: Text.Wrap }
        }
        // a refusal's link (Google's "Enable it by visiting https://…"): pressed, opened where her setup opens Google's
        // pages (her window, else the browser); then Try again (the owner, 2026-12-24: "we need this URI clickable")
        Label { objectName: "setup-problem"; visible: GoogleSetup.problem !== ""; color: Theme.err
                text: GoogleSetup.problem.replace(/&/g, "&amp;").replace(/</g, "&lt;")
                          .replace(/https:\/\/[^\s"'<>]+[^\s"'<>.,;:)]/g, u => "<a href=\"" + u + "\" style=\"color:#ffffff\">" + u + "</a>")
                textFormat: Text.StyledText; linkColor: Theme.text
                onLinkActivated: link => GoogleSetup.openLink(link)
                font.pixelSize: Theme.small; Layout.fillWidth: true; wrapMode: Text.WrapAnywhere
                HoverHandler { cursorShape: parent.hoveredLink !== "" ? Qt.PointingHandCursor : Qt.ArrowCursor } }
        Note { objectName: "setup-hint"; visible: GoogleSetup.hint !== ""; text: GoogleSetup.hint; color: Theme.text2 }
        Act { objectName: "setup-from-start"; visible: sp.step !== "choose" && !GoogleSetup.busy && sp.step !== "done"; ghost: true; text: "Start over"; onClicked: GoogleSetup.open(true) }
    }
}
