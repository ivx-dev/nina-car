// PluginCard: a plugin's card from its data (nina-plugin-card.js; panel.v1 Card): no code of the plugin's. Asked for
// once (Do plugin_call /ui/card); then each Event.uiCard redraws it. Its named values (a field's, a toggle's
// "true"/"false", a choice's) are the card's; what the person changes stays through the redraws until an act is
// answered. A tap on an act calls the plugin's path with the values, the act's args over them; its answer is the
// card again (an event). A Code element shows Event.code's image and text.
import QtQuick
import QtQuick.Controls.Basic

CardFrame {
    id: pc
    property string plugin: ""
    property string fallbackTitle: ""
    readonly property var card: Presenter.cards[plugin] || null
    property var vals: ({})     // the card's named values, as strings
    property var dirty: ({})    // the names the person changed since the last act
    property string msg: ""
    property bool msgErr: false
    property string down: ""    // the plugin not running: its words
    objectName: "card-" + plugin
    readonly property string text: title // the probe's text: its title
    title: card ? (card.title || plugin) : (fallbackTitle || plugin)
    sub: down ? "the " + plugin + " plugin is not running: " + down : (card ? card.sub || "" : "")
    icon: card && card.icon ? card.icon : "mdi:tune-variant"
    scene: card && card.scene ? card.scene : "explain"
    alert: card ? !!card.alert : false

    function nameOf(name) { return plugin + "." + name; }
    function buttonName(text, what) { return plugin + ".button." + text + (what ? "." + what : ""); }
    function value(name) { return vals[name] !== undefined ? vals[name] : ""; }
    function set(name, v) {
        const x = Object.assign({}, vals);
        x[name] = String(v);
        dirty[name] = true;
        vals = x;
    }
    // walk: each named value of the card as its data says it
    function walk(els, out) {
        for (const e of els || []) {
            const k = Object.keys(e)[0], d = e[k] || {};
            if (k === "row") walk(d.items, out);
            else if (k === "field") out[d.name] = d.value || "";
            else if (k === "slider") out[d.name] = String(d.value || 0);
            else if (k === "toggle") out[d.name] = d.on ? "true" : "false";
            else if (k === "choice") {
                const on = (d.options || []).filter(o => o.on).map(o => o.value || "");
                out[d.name] = d.multi ? on.join(",") : (on[0] || "");
            }
        }
    }
    // take: the card's values, but those the person is changing
    function take() {
        const v = {};
        walk(card ? card.content : [], v);
        for (const n in dirty) if (dirty[n] && vals[n] !== undefined) v[n] = vals[n];
        vals = v;
    }
    function act(a) {
        if (!a || !a.path) return;
        msg = "…"; msgErr = false;
        const body = Object.assign({}, vals);
        for (const x of a.args || []) body[x.key] = x.value || "";
        Presenter.pluginCall(plugin, a.path, body, function (err) {
            if (err) { msg = err; msgErr = true; return; }
            msg = ""; dirty = ({}); take(); // the values the person set give way to the plugin's (its card comes after)
        });
    }
    onCardChanged: take()
    Component.onCompleted: {
        take();
        Presenter.pluginCall(plugin, "/ui/card", {}, function (err) { down = err || ""; });
    }

    Repeater {
        model: pc.card ? pc.card.content || [] : []
        Element { required property var modelData; e: modelData; ctx: pc; width: parent ? parent.width : 0 }
    }
    Loader {
        active: !pc.card || !(pc.card.content || []).length
        width: parent ? parent.width : 0
        Component.onCompleted: setSource("EEmpty.qml", { d: { text: pc.card ? "Nothing yet." : "…" } })
    }
    Label {
        objectName: "msg"
        width: parent ? parent.width : 0
        visible: pc.msg !== ""
        text: pc.msg
        color: pc.msgErr ? Theme.err : Theme.note
        font.pixelSize: Theme.small
        wrapMode: Text.Wrap
        topPadding: 6
    }
}
