// image: a picture of the plugin's (a data URL)
import QtQuick

Image {
    property var d
    property var ctx
    property bool inRow
    objectName: "image"
    source: (d.src || "").startsWith("data:") ? d.src : ""
    fillMode: Image.PreserveAspectFit
    Accessible.name: d.alt || ""
}
