// toggle: on or off, saved with its card ("true" or "false" among its values), drawn as her switch
import QtQuick

HerSwitch {
    property var d
    property var ctx
    property bool inRow
    objectName: ctx ? ctx.nameOf(d.name) : (d.name || "toggle")
    function cardValue() { return ctx ? ctx.value(d.name) === "true" : !!d.on; }
    checked: cardValue()
    onToggled: { if (ctx) ctx.set(d.name, checked ? "true" : "false"); checked = Qt.binding(() => cardValue()); }
}
