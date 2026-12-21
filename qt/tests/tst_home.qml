// Her panel (450x800): her face, the open card and the glyphs from what her screens show; a glyph's tap, a dock and a
// close written back; ⌂ and the gear lay her home page and her settings over her face, "Nina" brings it back; her prefs
// drawn and set
import QtQuick
import QtTest
import Nina

TestCase {
    id: tc
    name: "Home"
    when: windowShown
    visible: true // a TestCase is not drawn by itself: its cards are, to be tapped
    width: 450; height: 800

    Component { id: homeC; Panel { width: 450; height: 800 } }
    Component { id: setC; SettingsPage { width: 450; height: 744 } }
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
        waitForRendering(page);
        mouseClick(item("guest-close"));
        const stop = fake.calls().filter(c => c.call === "Do")[0];
        compare(stop.action, "music");
        compare(stop.arg, "stop");
        compare(lastCall("SetScreen").drop[0], "music");
        tryVerify(() => !findChild(page, "glyph-music") && !findChild(page, "guest-open"));
        mouseClick(item("glyph-timers"));
        tryVerify(() => !!findChild(page, "time-left"));
        waitForRendering(page);
        mouseClick(item("guest-dock"));
        compare(lastCall("SetScreen").openGuest, "");
    }
    function test_3_anotherScreensWriteIsDrawn() {
        page = createTemporaryObject(homeC, tc);
        fake.write({ from: "page-b", openGuest: "weather" });
        tryVerify(() => !!findChild(page, "guest-open") && findChild(findChild(page, "guest-open"), "title").text === "Weather");
    }
    function test_4_herPagesOverHerFace() {
        page = createTemporaryObject(homeC, tc);
        waitForRendering(page);
        const face = item("view-nina");
        verify(face.visible, "her face first");
        mouseClick(item("page-home"));
        tryVerify(() => item("view-home").visible && !face.visible);
        verify(item("clock-time").text.length >= 4, "her home page: the clock");
        verify(item("page-home").on, "⌂ lit on her home page");
        mouseClick(item("page-settings"));
        tryVerify(() => item("view-settings").visible && !item("view-home").visible);
        verify(findChild(page, "card-host"), "her settings: the host's card");
        mouseClick(item("page-nina"));
        tryVerify(() => face.visible && !item("view-settings").visible);
        mouseClick(item("page-home"));
        tryVerify(() => item("view-home").visible);
        mouseClick(item("page-home")); // ⌂ again: her face
        tryVerify(() => face.visible);
    }
    Component { id: quickC; Panel { width: 450; height: 800; stay: 1; warn: 2 } }
    function test_6_aPageGoesBackToHerFaceAfterItsTime() {
        page = createTemporaryObject(quickC, tc);
        waitForRendering(page);
        mouseClick(item("page-home"));
        tryVerify(() => item("view-home").visible);
        tryVerify(() => item("soon").visible, 2000, "its time over: the warning");
        compare(item("soon-secs").text, "Back to Nina in 2 s: tap to stay");
        mouseClick(item("soon"));
        verify(!item("soon").visible && item("view-home").visible, "a tap: her page stays");
        tryVerify(() => item("soon").visible, 2000, "its time again");
        tryVerify(() => item("view-nina").visible && !item("view-home").visible, 3500, "no tap: her face again");
        verify(!item("soon").visible);
    }
    function test_7_herPanelWhereItIs() {
        const s = fixtures.json("state.protojson.json"), was = JSON.parse(JSON.stringify(s));
        s.facts.panel = { web: "127.0.0.1:43123", grpc: "unix:///run/user/1000/nina-qt/7-x.sock" };
        fake.setState(s); fake.up();
        page = createTemporaryObject(setC, tc);
        tryCompare(item("panel-web"), "text", "http://127.0.0.1:43123");
        compare(item("panel-grpc").text, "unix:///run/user/1000/nina-qt/7-x.sock");
        fake.setState(was); fake.up();
        tryCompare(item("panel-web"), "text", "");
    }
    function test_5_herPrefsSet() {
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
