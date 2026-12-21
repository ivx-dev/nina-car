// OnYourPhone: what only a web view can show (the video stage, Google's photo picker, the calendar's Google look):
// "on your phone", here
import QtQuick
import QtQuick.Controls.Basic

Label {
    property string what: ""
    objectName: "on-your-phone"
    text: (what ? what + ": " : "") + "on your phone"
    color: Theme.empty
    topPadding: 12; bottomPadding: 12
    wrapMode: Text.Wrap
}
