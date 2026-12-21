// HerSwitch: her one look for on or off (nina-ui.js button.switch, input[type=checkbox]): a 38×22 track, a white knob
// that slides, her orange when on. A toggle (a value of its card) and a switch (an act at a tap) both.
import QtQuick
import QtQuick.Controls.Basic

Switch {
    id: s
    padding: 0
    spacing: 0
    implicitWidth: 38 // its own size wherever it is (not stretched, not squeezed: nina-ui.js)
    implicitHeight: 22
    focusPolicy: Qt.StrongFocus
    Keys.onReturnPressed: { toggle(); toggled(); }
    indicator: Rectangle {
        implicitWidth: 38
        implicitHeight: 22
        radius: 11
        color: s.checked ? Theme.accent : Theme.track
        opacity: s.enabled ? 1 : 0.5
        Behavior on color { ColorAnimation { duration: 300 } }
        Rectangle {
            width: 15; height: 15; radius: 7.5
            y: 3.5
            x: s.checked ? 38 - 3.5 - 15 : 3.5
            color: "white"
            Behavior on x { NumberAnimation { duration: 300 } }
        }
        FocusRing { r: 11 }
    }
    contentItem: Item {}
}
