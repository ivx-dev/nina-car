// switch: on or off at once, at a tap: its act (the plugin answers with its card, which says what it is now)
import QtQuick

HerSwitch {
    property var d
    property var ctx
    property bool inRow
    objectName: ctx ? ctx.buttonName(d.label || "switch", "") : (d.label || "switch")
    checked: !!d.on
    Accessible.name: d.label || "on or off"
    onToggled: { if (ctx) ctx.act(d.act); checked = Qt.binding(() => !!d.on); }
}
