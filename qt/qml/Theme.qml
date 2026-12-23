// Theme: her look, from her sheet (nina-kiosk ha-ui/www/nina/nina-ui.js CSS): her colours and sizes, one place.
pragma Singleton
import QtQuick

QtObject {
    readonly property color ground: "#14100e"            // ha-card's background
    readonly property color page: "#0b0908"              // behind her cards
    readonly property color accent: "#d97757"            // her orange: a button, a switch on, a slider
    readonly property color focus: "#f0a37f"             // a focus ring
    readonly property color press: "#707070"             // an orange button pressed (nina-ui.js pressed)
    readonly property color text: "#ffffff"
    readonly property color text2: Qt.rgba(1, 1, 1, 0.78) // .sub
    readonly property color label: Qt.rgba(1, 1, 1, 0.8)  // .row label
    readonly property color note: Qt.rgba(1, 1, 1, 0.65)  // .note
    readonly property color when: Qt.rgba(1, 1, 1, 0.6)   // .item .when
    readonly property color empty: Qt.rgba(1, 1, 1, 0.7)  // .empty
    readonly property color field: Qt.rgba(0, 0, 0, 0.4)  // input, select, button.ghost
    readonly property color fieldBorder: Qt.rgba(1, 1, 1, 0.25)
    readonly property color glass: Qt.rgba(0, 0, 0, 0.38) // .icon
    readonly property color track: Qt.rgba(1, 1, 1, 0.25) // a switch off
    readonly property color warn: "#f0b08a"
    readonly property color err: "#f0a08a"
    readonly property color pill: Qt.rgba(1, 1, 1, 0.18)
    readonly property color ok: "#5d8a5b"                 // .pill.ruled, .pill.ok
    readonly property color line: Qt.rgba(1, 1, 1, 0.1)   // between a list's items
    readonly property color over: Qt.rgba(180 / 255, 40 / 255, 30 / 255, 0.45) // .item.over
    readonly property string family: "DejaVu Sans"        // in the car's image (nina-qt: DejaVu, Liberation, Noto Emoji)
    readonly property int font: 15
    readonly property int small: 12                       // .note .8em
    readonly property int padY: 14                        // ha-card padding 14px 16px
    readonly property int padX: 16
    readonly property int gap: 10
    readonly property int labelWidth: 110                 // .row label
    readonly property int radius: 10                      // a field's
    readonly property int cardRadius: 12
    readonly property int icon: 38                        // .head .icon
    readonly property int control: 34                     // a field's, a button's height
    // the car (ivx-controller, step3-port, 24 December: a port of Nina Live): her face card's sizes are Live's times this,
    // for a finger in a car; one number, until the owner has looked
    readonly property real carScale: 1.25
    // her top row in the car at Live's own sizes: at 370 it wraps (Live's narrow rule, nina-card.js .top), and at 1.25 its
    // second line lay across her eyes (ivx-image's picture from the guest, 24 December)
    readonly property real carTopScale: 1.0
    readonly property color liveText: "#e9ddd3"           // shell.html's text
    readonly property color liveText2: "#c9b8aa"          // its second text
}
