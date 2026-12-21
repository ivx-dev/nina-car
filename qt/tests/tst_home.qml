// Home and Settings: her status, the open card and the glyphs from what her screens show; a glyph's tap, a dock and a
// close written back; her prefs drawn and set
import QtQuick
import QtTest
import Nina

TestCase {
    id: tc
    name: "Home"
    when: windowShown
    visible: true // a TestCase is not drawn by itself: its cards are, to be tapped
    width: 1280; height: 400

    Component { id: homeC; HomePage { width: 1216; height: 400 } }
    Component { id: setC; SettingsPage { width: 1216; height: 400 } }
    property var page: null

    function item(name) { const x = findChild(page, name); verify(x, "no " + name); return x; }
    function lastCall(kind) { const cs = fake.calls().filter(c => c.call === kind); return cs[cs.length - 1]; }

    function test_1_theOpenCardAndTheGlyphs() {
        page = createTemporaryObject(homeC, tc);
        tryVerify(() => !!findChild(page, "guest-open"));
        compare(findChild(item("guest-open"), "title").text, "Weather");
        compare(item("words").text, "Sunny.");
        item("glyph-music"); item("glyph-timers"); item("glyph-stage");
        verify(findChild(page, "glyph-weather"), "the open one's glyph stays: a tap on it docks it");
    }
    function test_2_aGlyphOpensADockDocksACloseDrops() {
        page = createTemporaryObject(homeC, tc);
        tryVerify(() => !!findChild(page, "glyph-music"));
        fake.clearCalls();
        mouseClick(item("glyph-music"));
        compare(lastCall("SetScreen").openGuest, "music");
        tryCompare(findChild(item("guest-open"), "title"), "text", "Music");
        compare(item("station").text, "Test FM");
        mouseClick(item("guest-close"));
        const stop = fake.calls().filter(c => c.call === "Do")[0];
        compare(stop.action, "music");
        compare(stop.arg, "stop");
        compare(lastCall("SetScreen").drop[0], "music");
        tryVerify(() => !findChild(page, "glyph-music") && !findChild(page, "guest-open"));
        mouseClick(item("glyph-timers"));
        tryVerify(() => !!findChild(page, "time-left"));
        mouseClick(item("guest-dock"));
        compare(lastCall("SetScreen").openGuest, "");
    }
    function test_3_anotherScreensWriteIsDrawn() {
        page = createTemporaryObject(homeC, tc);
        fake.write({ from: "page-b", openGuest: "weather" });
        tryVerify(() => !!findChild(page, "guest-open") && findChild(findChild(page, "guest-open"), "title").text === "Weather");
    }
    function test_4_herPrefsSet() {
        page = createTemporaryObject(setC, tc);
        tryVerify(() => !!findChild(page, "pref-narration"));
        fake.clearCalls();
        item("pref-narration").probeSet("all");
        const p = lastCall("SetPrefs");
        compare(p.narration, "all");
        item("pref-mic").toggle(); item("pref-mic").toggled();
        compare(typeof lastCall("SetPrefs").mic, "boolean");
        verify(findChild(page, "card-host"), "the host plugin's card: its settings are data");
        verify(!findChild(page, "card-tuya"), "tuya's are not");
    }
}
