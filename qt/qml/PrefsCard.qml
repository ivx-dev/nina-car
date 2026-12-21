// PrefsCard: her settings as her panel types them (Prefs, Choices), drawn with her catalog's elements as a card of
// data is: her microphone and voice, her wake word and noise filter where this device has them, and each setting
// with its choices. A change is written at once (SetPrefs: the field it sets); her panel tells every screen.
import QtQuick

CardFrame {
    id: pc
    objectName: "prefs"
    scene: "explain"
    icon: "mdi:account-voice"
    title: "Her voice and ears"
    sub: Presenter.up ? "" : "her panel is not reachable"
    readonly property string plugin: ""
    readonly property var bools: ["mic", "voice", "wake_word", "noise_filter", "mic_dump"]
    readonly property var labels: ({ language: "Language", voice_name: "Her voice", narration: "Narration",
        local: "Local voice", rhvoice: "RHVoice", paradee: "Paradee", mic_front: "Microphone front" })
    readonly property var tree: {
        const ch = Presenter.choices, out = [], has = (k) => (ch[k] || []).length > 0; // none (her state's null): not here
        const toggle = (key, label, words) => out.push({ row: { label: label, items: [{ toggle: { name: key } }, { text: { text: words } }] } });
        toggle("mic", "Microphone", "she hears this room");
        toggle("voice", "Her voice", "she speaks aloud");
        if (has("wake_word")) toggle("wake_word", "Wake word", "she sleeps until she hears her name (at her next start)");
        if (has("noise_filter")) toggle("noise_filter", "Noise filter", "taps, clicks and typing never reach her: only a voice does");
        for (const key of ["language", "voice_name", "narration", "local", "rhvoice", "paradee", "mic_front"]) {
            if (!has(key)) continue;
            out.push({ row: { label: labels[key], items: [{ field: { name: key, type: "select",
                options: ch[key].map(v => ({ value: v, text: v === "" ? "none" : v })) } }] } });
        }
        return out;
    }
    property string msg: ""
    function nameOf(name) { return "pref-" + name; }
    function buttonName(text, what) { return "pref.button." + text; }
    function value(name) {
        const v = Presenter.prefs[name];
        if (bools.indexOf(name) >= 0) return v ? "true" : "false";
        return v === undefined ? "" : String(v);
    }
    function set(name, v) {
        const p = {};
        p[name] = bools.indexOf(name) >= 0 ? v === "true" : v;
        msg = "";
        Presenter.setPrefs(p, function (err) { msg = err ? "not saved: " + err : ""; });
    }
    function act(a) {}

    Repeater {
        model: pc.tree
        Element { required property var modelData; e: modelData; ctx: pc; width: parent ? parent.width : 0 }
    }
    Loader {
        active: pc.msg !== ""
        width: parent ? parent.width : 0
        Component.onCompleted: {}
        sourceComponent: Component { ENote { d: ({ text: pc.msg, error: true }) } }
    }
}
