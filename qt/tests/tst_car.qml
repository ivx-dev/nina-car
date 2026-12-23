// Her car panel (CarPanel, 370x336: ivx's System UI, the right column of a 1280x400 display under its own title bar):
// no top bar, title, glyphs or typing of its own; her face and conversation inside it, her reply growing as she says
// it; hidden (minimized), her stream and state run on; its controls in Tab order
import QtQuick
import QtTest
import Nina

TestCase {
    id: tc
    name: "Car"
    when: windowShown
    visible: true
    width: 370; height: 336

    Component { id: carC; CarPanel { width: 370; height: 336 } }
    property var car: null

    function shown(name) { const x = findChild(car, name); return !!x && x.visible; }
    function inside(x) {
        const p = x.mapToItem(car, 0, 0);
        return p.x >= -0.5 && p.y >= -0.5 && p.x + x.width <= car.width + 0.5 && p.y + x.height <= car.height + 0.5;
    }

    function test_1_noBarTitleGlyphsOrTypingOfItsOwn() {
        car = createTemporaryObject(carC, tc);
        compare(car.implicitWidth, 370); compare(car.implicitHeight, 336);
        verify(!findChild(car, "top"), "the System UI's title bar, not one of its own");
        verify(!shown("say"), "no typing: her voice the way in");
        verify(!findChild(car, "glyph-weather") || !shown("glyph-weather"), "no glyphs");
        verify(!shown("setup-open")); verify(!shown("aside"));
        verify(shown("face"), "her face");
    }
    function test_2_herReplyGrowsInsideIt() {
        car = createTemporaryObject(carC, tc);
        fake.push({ turn: { text: "How long to the office?" } });
        fake.push({ said: { text: "Twenty-four minutes, " } });
        tryVerify(() => shown("chat"));
        fake.push({ said: { text: "with light traffic on the ring road." } });
        tryCompare(Presenter.conversation[Presenter.conversation.length - 1], "text",
                   "Twenty-four minutes, with light traffic on the ring road.");
        const chat = findChild(car, "chat");
        wait(100);
        verify(inside(chat), "the chat inside the panel");
        verify(chat.width <= 370, "by its width");
    }
    function test_3_hiddenItsStreamRunsOn() {
        car = createTemporaryObject(carC, tc);
        const n = Presenter.conversation.length;
        car.visible = false; // minimized
        fake.push({ turn: { text: "Are you there?" } });
        tryCompare(Presenter.conversation, "length", Math.min(20, n + 1));
        verify(Presenter.up, "her link up while hidden");
        car.visible = true;
        tryVerify(() => shown("chat"));
    }
    function test_4_theOpenCardInsideAndReachedByTab() {
        car = createTemporaryObject(carC, tc);
        tryVerify(() => shown("guest-open"));
        tryVerify(() => inside(findChild(car, "guest-open")), 2000, "her open card inside the panel");
        car.forceActiveFocus();
        let reached = false;
        for (let i = 0; i < 12 && !reached; i++) {
            keyClick(Qt.Key_Tab);
            const f = car.Window.activeFocusItem;
            reached = !!f && f !== car && car.contentItem && isAncestor(car, f);
        }
        verify(reached, "Tab reaches a control of hers inside the panel");
    }
    // her core gone: after a moment the panel says so over her face; her panel back, it is gone at once
    function test_5_herCoreGoneIsSaid() {
        car = createTemporaryObject(carC, tc);
        tryVerify(() => Presenter.up);
        verify(!shown("core-gone"), "her core there: nothing said");
        fake.drop();
        verify(!shown("core-gone"), "not at once: a stream reopened is not her core gone");
        tryVerify(() => shown("core-gone"), 3000, "her core gone said");
        fake.up();
        tryVerify(() => !shown("core-gone"), 1000, "back: gone");
    }
    // her conversation as her panel keeps it comes with her state: a view back after a break draws the turns it
    // missed, and none twice (nina-controller's case 6)
    function test_6_herTurnsWhileAwayAreDrawnOnReturn() {
        car = createTemporaryObject(carC, tc);
        tryVerify(() => Presenter.up);
        fake.push({ turn: { text: "Is the boot open?" } });
        fake.push({ replyDone: { said: "No, it is closed." } });
        fake.drop();
        fake.setConversation([
            { turn: { text: "Is the boot open?" } }, { replyDone: { said: "No, it is closed." } },
            { turn: { text: "And the windows?" } }, { replyDone: { said: "All four are shut." } }]);
        fake.up();
        tryVerify(() => Presenter.conversation.length >= 4);
        const c = Presenter.conversation.slice(-4).map(l => l.who + ": " + l.text);
        compare(c, ["you: Is the boot open?", "nina: No, it is closed.", "you: And the windows?", "nina: All four are shut."]);
        compare(Presenter.conversation.filter(l => l.text === "Is the boot open?").length, 1, "none twice");
        fake.setConversation([]); // the next tests start from none
    }
    function isAncestor(a, b) { for (let x = b; x; x = x.parent) if (x === a) return true; return false; }
    // Who stands in for her: its face's frames from the folder her core names, and the name it is called by; she
    // herself again: her own look and name. CONTROL first: her own.
    function test_9_whoStandsInShowsItsFaceAndName() {
        car = createTemporaryObject(carC, tc);
        const own = String(findChild(car, "face").source);
        verify(own.indexOf("/personas/") > 0, "her own look: " + own);
        const dir = String(Presenter.assets).replace(/^file:\/\//, "").replace(/\/?$/, "/") + "personas/contact";
        fake.push({ personas: { personas: [{ name: "nina", said: "Nina" },
            { name: "elio", said: "Elio", standsIn: true, here: true, voice: "Enceladus", face: dir }] } });
        tryCompare(Presenter.standIn, "said", "Elio");
        tryVerify(() => String(findChild(car, "face").source) === "file://" + dir + "/neutral.webp", 2000, "its face from the folder her core names");
        tryCompare(findChild(car, "face"), "status", Image.Ready);
        compare(findChild(car, "nothing-open").text, "Say “Elio”.");
        fake.push({ personas: { personas: [{ name: "nina", said: "Nina", here: true }, // someone here who does not stand in: she
            { name: "elio", said: "Elio", standsIn: true, face: dir }] } });
        tryVerify(() => String(findChild(car, "face").source) === own, 2000, "her own look again");
        compare(findChild(car, "nothing-open").text, "Say “Nina”.");
        verify(!Presenter.standIn.said, "nobody stands in");
    }
}
