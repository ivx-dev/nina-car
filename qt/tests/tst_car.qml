// Her car panel (CarPanel, 370x400, the owner's: the right column of a 1280x400 display, her own window): her picture
// over all of it with her bar on it (her name, mic, voice, small), the glyphs of docked cards on its left edge, no
// pages or typing; her face and
// conversation inside it, her reply growing as she says it; hidden (small), her stream and state run on; its controls
// in Tab order
import QtQuick
import QtTest
import Nina

TestCase {
    id: tc
    name: "Car"
    when: windowShown
    visible: true
    width: 370; height: 400

    Component { id: carC; CarPanel { width: 370; height: 400 } }
    property var car: null

    function shown(name) { const x = findChild(car, name); return !!x && x.visible; }
    function inside(x) {
        const p = x.mapToItem(car, 0, 0);
        return p.x >= -0.5 && p.y >= -0.5 && p.x + x.width <= car.width + 0.5 && p.y + x.height <= car.height + 0.5;
    }

    function test_1_noBarTitleGlyphsOrTypingOfItsOwn() {
        car = createTemporaryObject(carC, tc);
        compare(car.implicitWidth, 370); compare(car.implicitHeight, 400);
        verify(!findChild(car, "top"), "not the desktop's top bar");
        verify(!shown("say"), "no typing: her voice the way in");
        verify(!shown("glyph-weather"), "no glyph for the card that is up");
        verify(!shown("guest-open"), "no card over her face: the System UI draws it");
        verify(!shown("setup-open")); verify(!shown("aside"));
        verify(shown("face"), "her face");
        const f = findChild(car, "face");
        compare(f.width, car.width); compare(f.height, car.height); // her picture over the whole of it
        compare(f.fillMode, Image.PreserveAspectCrop); // covered: not stretched, not banded
    }
    // her bar on her picture, inside the panel: her microphone and voice switch her prefs as Live's card does; Home and
    // "–" are asked of the System UI (Presenter.askHost: ivx.persona/2) and shown only while a host takes them; they change
    // nothing of hers. CONTROL: no host, no Home and no "–".
    SignalSpy { id: asked; target: Presenter; signalName: "hostAsk" }
    function test_7_herBarOnHerPicture() {
        car = createTemporaryObject(carC, tc);
        asked.clear();
        tryVerify(() => Presenter.up);
        Presenter.hostAsks = false;
        verify(!shown("car-small"), "CONTROL: no host, no –");
        Presenter.hostAsks = true;
        waitForRendering(car); // her bar laid out anew with the button
        for (const n of ["car-bar", "car-name", "car-orb", "car-mic", "car-voice", "car-small"]) {
            verify(shown(n), n + " shown"); verify(inside(findChild(car, n)), n + " inside the panel");
        }
        // Home and Settings are the car's top bar's (the owner, 24 December 2026): not on her picture, with a host or without
        verify(!findChild(car, "car-home") && !findChild(car, "car-gear"), "no home and no gear on her picture");
        compare(findChild(car, "car-buttons").children.length, 3, "mic, voice and make small only");
        const xs = ["car-mic", "car-voice", "car-small"].map(n => findChild(car, n).mapToItem(car, 0, 0).x);
        verify(xs.every((x, i) => i === 0 || x > xs[i - 1]), "Live's order, then make small last: " + xs);
        compare(findChild(car, "car-bar").y, 0, "on her picture's top: no strip above it");
        // her eyes are at a quarter of her height: her row, wrapped at 370 as Live's narrow card does, ends above them, and
        // her picture is shown from its top
        verify(findChild(car, "car-bar").implicitHeight <= car.height * 0.25, "her row clear of her eyes: " + findChild(car, "car-bar").implicitHeight);
        const nm = findChild(car, "car-name");
        verify(nm.width >= nm.implicitWidth - 0.5 && nm.width > 0, "her name whole: " + nm.width + " of " + nm.implicitWidth);
        const bar = findChild(car, "car-bar"); compare(findChild(car, "view-nina").faceAt, bar.wraps ? 0 : 0.35, "her picture from its top when her row wraps; wraps " + bar.wraps + ", buttons " + findChild(car, "car-buttons").width);
        const mic = !!Presenter.prefs.mic, voice = !!Presenter.prefs.voice;
        mouseClick(findChild(car, "car-mic"));
        tryCompare(Presenter.prefs, "mic", !mic);
        mouseClick(findChild(car, "car-voice"));
        tryCompare(Presenter.prefs, "voice", !voice);
        mouseClick(findChild(car, "car-small"));
        compare(asked.count, 1);
        compare(asked.signalArguments[0][0], "small");
        compare(!!Presenter.prefs.mic, !mic, "small changes nothing of hers");
        mouseClick(findChild(car, "car-mic")); mouseClick(findChild(car, "car-voice")); // as it was, for the next tests
        tryCompare(Presenter.prefs, "voice", voice);
        Presenter.hostAsks = false;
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
    // a card that is up (here her own weather) is drawn in the System UI's cards' area, never over her face: her view
    // shows nothing of it, and Tab reaches her own controls (her glyphs, her bar) inside the panel. CONTROL: the record
    // has a card up.
    function test_4_noCardOverHerFaceAndTabReachesHerControls() {
        car = createTemporaryObject(carC, tc);
        tryCompare(Presenter.screen, "openGuest", "weather"); // CONTROL
        wait(200);
        verify(!shown("guest-open"), "no card over her face");
        verify(!shown("stage-card"), "nor the stage");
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
    // the glyphs of her docked cards on her picture's left edge (IVX-HMI 20.7): one for each card that is not up, none for
    // the one that is, 60x68 with a word, from 22% of her height down, four at most; a tap brings its card up and the
    // one that was up gets a glyph. CONTROL: the card that is up has none.
    function test_8_glyphsOfDockedCardsOnHerLeftEdge() {
        car = createTemporaryObject(carC, tc);
        tryCompare(Presenter.screen, "openGuest", "weather");
        tryVerify(() => shown("glyph-music"));
        verify(!shown("glyph-weather"), "CONTROL: the card that is up has no glyph");
        // Live's .tab times the car's scale, flush on her left edge, from 22% down (under her top row where it wraps), as
        // many as fit in her height, newest on top (the stage, docked, first, as Live has it)
        waitForRendering(car); // the dock laid out
        const s = Theme.carScale, shownG = ["glyph-stage", "glyph-music", "glyph-timers"].filter(n => shown(n));
        verify(shownG.length >= 2, "at least two fit: " + shownG);
        compare(shownG[0], "glyph-stage"); compare(shownG[1], "glyph-music");
        for (const n of shownG) {
            const x = findChild(car, n);
            verify(inside(x), n + " inside the panel");
            compare(x.width, 60 * s); compare(x.height, 68 * s);
            const at = x.mapToItem(car, 0, 0);
            compare(at.x, 0, n + " flush on the left edge");
            verify(at.y >= car.height * 0.22 - 0.5, n + " from 22% down: " + at.y);
        }
        verify(findChild(car, "glyph-stage").mapToItem(car, 0, 0).y < findChild(car, "glyph-music").mapToItem(car, 0, 0).y, "newest on top");
        compare(findChild(car, "glyph-music").Accessible.name, "radio", "Live's word for the radio");
        mouseClick(findChild(car, "glyph-music"));
        tryCompare(Presenter.screen, "openGuest", "music");
        tryVerify(() => shown("glyph-weather"), 2000, "the card that was up is docked: its glyph");
        verify(!shown("glyph-music"), "the card up now has none");
        // her own tool's card (music) has no place in the cards' area yet (the build's part 8): a glyph only, and its tap
        // shows nothing she cannot show: no card over her face
        verify(!shown("guest-open"), "nothing over her face after the tap");
        wait(50); // the glyphs drawn anew with the record: the old ones gone first
        mouseClick(findChild(car, "glyph-weather")); // as it was
        tryCompare(Presenter.screen, "openGuest", "weather");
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
        compare(findChild(car, "nothing-open").text, "Say “Elio”, or tap the mic.");
        fake.push({ personas: { personas: [{ name: "nina", said: "Nina", here: true }, // someone here who does not stand in: she
            { name: "elio", said: "Elio", standsIn: true, face: dir }] } });
        tryVerify(() => String(findChild(car, "face").source) === own, 2000, "her own look again");
        compare(findChild(car, "nothing-open").text, "Say “Nina”, or tap the mic.");
        verify(!Presenter.standIn.said, "nobody stands in");
    }

    // Who stands in, its face her panel's (a desktop's core, Live's: no folder named): its frames asked of her panel's web,
    // /personas/NAME/face/, as Live's card asks; none there: her own look, and the name it is called by still. CONTROL:
    // a folder named is still the folder (test_9)
    function test_9b_whoStandsInWithItsFaceOnHerPanel() {
        const was = fake.stateNow();
        const st = JSON.parse(JSON.stringify(was));
        st.facts = st.facts || {};
        st.facts.panel = { web: "127.0.0.1:9", grpc: "unix:/x.sock" }; // nothing answers there: no face
        fake.setState(st); fake.drop(); fake.up();
        car = createTemporaryObject(carC, tc);
        const f = findChild(car, "face"), own = String(f.source), seen = [];
        f.sourceChanged.connect(() => seen.push(String(f.source)));
        fake.push({ personas: { personas: [{ name: "nina", said: "Nina" },
            { name: "elio", said: "Elio", standsIn: true, here: true, voice: "Enceladus" }] } });
        tryCompare(Presenter.standIn, "said", "Elio");
        tryVerify(() => seen.indexOf("http://127.0.0.1:9/personas/elio/face/neutral.webp") >= 0, 2000, "asked of her panel: " + seen);
        tryVerify(() => String(f.source) === own, 5000, "none there: her own look");
        compare(findChild(car, "nothing-open").text, "Say “Elio”, or tap the mic.");
        fake.push({ personas: { personas: [{ name: "nina", said: "Nina", here: true }, { name: "elio", said: "Elio", standsIn: true }] } });
        tryVerify(() => !Presenter.standIn.said, 2000, "nobody stands in");
        fake.setState(was); fake.drop(); fake.up();
    }

    // ---- Nina Live's own scenarios, run against the car (ivx-controller, 24 December: the first stage is a port, and
    // Live's scenarios catch what the port got wrong). Each is nina-testing's, its steps and judgements as there; the
    // name says which. tests/status.spec.mjs:
    readonly property var liveAsleep: ({ awake: false, mind: false, hearing: false, replying: false, speaking: false, ears: "local" })
    function liveStatus(s) { fake.push({ status: s }); }
    function asleepWith(more) { return Object.assign({}, liveAsleep, more); }
    // "her status line follows her state"
    function test_10_live_statusLineFollowsHerState() {
        car = createTemporaryObject(carC, tc);
        tryVerify(() => Presenter.up);
        const line = findChild(car, "car-state");
        const cases = [
            ["asleep", asleepWith({})],
            ["asleep", asleepWith({ ears: "cloud" })],
            ["asleep", asleepWith({ hearing: true })], // a voice asleep is only a voice: not "listening"
            ["here", asleepWith({ awake: true, mind: true })],
            ["listening", asleepWith({ awake: true, mind: true, hearing: true })],
            ["thinking", asleepWith({ awake: true, mind: true, replying: true })],
            ["speaking", asleepWith({ awake: true, mind: true, speaking: true })],
            ["speaking", asleepWith({ mind: true, speaking: true })], // a note of hers, told asleep
        ];
        for (const [text, s] of cases) {
            // another state first, seen: a case with the line's text already shown would pass before its status arrived
            liveStatus(asleepWith({ awake: true, mind: true, replying: true })); tryCompare(line, "text", "thinking");
            liveStatus(s);
            tryCompare(line, "text", text, 5000, JSON.stringify(s));
        }
    }
    // "her orb: grey asleep, lit awake"
    function test_11_live_orbGreyAsleepLitAwake() {
        car = createTemporaryObject(carC, tc);
        tryVerify(() => Presenter.up);
        const orb = findChild(car, "car-orb");
        liveStatus(liveAsleep);
        tryCompare(orb, "asleep", true);
        liveStatus({ awake: true, mind: true, speaking: true });
        tryCompare(orb, "asleep", false);
        tryCompare(orb, "speaking", true);
    }
    // "asleep through Google: one word and a cloud, on the phone's screen too" (the car's screen here)
    function test_12_live_asleepThroughGoogleOneWordAndACloud() {
        car = createTemporaryObject(carC, tc);
        tryVerify(() => Presenter.up);
        const line = findChild(car, "car-state");
        liveStatus(asleepWith({ ears: "cloud" }));
        tryVerify(() => shown("car-cloud"), 5000, "the status arrived: its cloud drawn");
        compare(line.text, "asleep");
        compare(line.Accessible.description, "listening for her name through Google");
        compare(line.lineCount, 1, "one line");
        verify(inside(findChild(car, "car-cloud")), "its cloud inside the panel");
        liveStatus(asleepWith({ ears: "local" }));
        tryVerify(() => !shown("car-cloud"));
        compare(line.text, "asleep");
        compare(line.Accessible.description, "");
    }

    // the bubbles drawn now in her chat, by whose: a page opened anew in Live; here her Presenter outlives a panel, so the
    // judgement is on the last lines drawn
    function bubbles(who) {
        const chat = findChild(car, "chat"), out = [];
        for (let k = 0; k < chat.count; k++) { const it = chat.itemAtIndex(k); if (it && it.mine === (who === "you")) out.push(it.text); }
        return out;
    }
    // The owner met "Say Nina" in a guest whose image had no key, her microphone and voice shown on, and asked what
    // was broken (24 December 2026). While her mind cannot be reached (her status's unreachable: her words for it) her
    // panel says them in place of its invitation, her line says she cannot answer, and her microphone and voice show
    // off and take no tap, whatever the preferences are. CONTROL before and after: the invitation, the switches as
    // the preferences say; and her words are not shown once her session is open, even if a status still carried them.
    function test_12_withNoKeyHerPanelSaysSoAndInvitesNobody() {
        car = createTemporaryObject(carC, tc);
        tryVerify(() => Presenter.up);
        fake.push({ prefs: { mic: true, voice: true } });
        fake.push({ status: { awake: false, mind: false, unreachable: "" } });
        const mic = findChild(car, "car-mic"), voice = findChild(car, "car-voice"), hint = findChild(car, "nothing-open"),
              line = findChild(car, "car-state");
        const was = clearRecord(); // a card left open by a test before would be in the invitation's place
        tryVerify(() => hint.visible, 5000, "CONTROL: her invitation is not shown with nothing open");
        tryCompare(mic, "on", true); tryCompare(voice, "on", true);
        compare(line.text, "asleep");
        const invitation = hint.text;
        verify(/^Say “.+”, or tap the mic\.$/.test(invitation), "CONTROL, her invitation: " + invitation);
        const words = "I have no key yet, so I can't hear or answer you. It is placed when the car is set up.";
        fake.push({ status: { unreachable: words } });
        tryCompare(hint, "text", words);
        verify(hint.visible, "her words are not shown");
        tryVerify(() => hint.width <= car.width && hint.lineCount > 1, 3000, "her words do not fit her panel: " + hint.width + " of " + car.width + ", lines " + hint.lineCount);
        verify(hint.mapToItem(car, 0, 0).y >= 0 && hint.mapToItem(car, 0, hint.height).y <= car.height, "her words leave her panel: " + hint.mapToItem(car, 0, 0).y + " + " + hint.height + " of " + car.height);
        compare(line.text, "can't answer yet");
        compare(mic.on, false); compare(voice.on, false);
        fake.clearCalls();
        mouseClick(mic); mouseClick(voice);
        wait(200);
        verify(!fake.calls().some(c => c.call === "SetPrefs"), "a tap changed a preference nobody can see: " + JSON.stringify(fake.calls()));
        verify(Presenter.prefs.mic && Presenter.prefs.voice, "her preferences changed");
        fake.push({ status: { mind: true } }); // her session open, the words still in this status: not shown
        tryCompare(hint, "text", invitation);
        tryCompare(mic, "on", true); tryCompare(voice, "on", true);
        verify(line.text !== "can't answer yet", "her line still says she cannot answer: " + line.text);
        fake.push({ status: { mind: false, unreachable: "" } }); // asleep, her session closed, nothing failed
        tryCompare(line, "text", "asleep");
        compare(hint.text, invitation);
        putBack(was);
    }
    // tests/topbar.spec.mjs: "mic and voice switch her preferences"
    function test_13_live_micAndVoiceSwitchHerPreferences() {
        car = createTemporaryObject(carC, tc);
        tryVerify(() => Presenter.up);
        fake.push({ prefs: { mic: false, voice: true } });
        const mic = findChild(car, "car-mic"), voice = findChild(car, "car-voice");
        tryCompare(mic, "on", false); tryCompare(voice, "on", true);
        fake.clearCalls();
        mouseClick(mic);
        tryVerify(() => fake.calls().some(c => c.call === "SetPrefs" && c.mic === true), 5000, "{mic: true} asked");
        tryCompare(mic, "on", true);
        mouseClick(voice);
        tryVerify(() => fake.calls().some(c => c.call === "SetPrefs" && c.voice === false), 5000, "{voice: false} asked");
        tryCompare(voice, "on", false);
    }
    // tests/chat.spec.mjs: "a spoken turn and her reply" (its first step, the person's words as they are heard, cannot be
    // sent: her panel's protocol has no interim)
    function test_14_live_aSpokenTurnAndHerReply() {
        car = createTemporaryObject(carC, tc);
        tryVerify(() => Presenter.up);
        fake.push({ status: { awake: true, mind: true, hearing: true } });
        fake.push({ turn: { text: "what time is it" } });
        fake.push({ status: { hearing: false, replying: true } });
        fake.push({ said: { text: "It's nine " } });
        fake.push({ said: { text: "in the morning." } });
        fake.push({ replyDone: { said: "It's nine in the morning." } });
        tryVerify(() => bubbles("nina").slice(-1)[0] === "It's nine in the morning.", 5000, "her reply: " + bubbles("nina").slice(-2));
        compare(bubbles("you").slice(-1)[0], "what time is it");
        const lines = Presenter.conversation.map(l => l.text);
        compare(lines.filter(x => x === "what time is it").length, 1, "the turn once");
        compare(lines.filter(x => x.indexOf("It's nine") === 0).length, 1, "her reply once, whole: " + lines.slice(-3));
    }
    // tests/chat.spec.mjs: "her explanation joins the conversation"
    function test_15_live_herExplanationJoinsTheConversation() {
        car = createTemporaryObject(carC, tc);
        tryVerify(() => Presenter.up);
        fake.push({ explanation: { text: "The night scene turned the light off." } });
        tryVerify(() => bubbles("nina").slice(-1)[0] === "The night scene turned the light off.");
    }
    // tests/shell.spec.mjs: "her conversation so far is shown on a screen starting now"
    function test_16_live_herConversationSoFarOnAScreenStartingNow() {
        const at = Math.floor(Date.now() / 1000) - 60; // a minute ago
        fake.drop();
        fake.setConversation([{ at: at, turn: { text: "what is the weather tomorrow" } },
                              { at: at + 2, replyDone: { said: "Cloudy, eight degrees." } }]);
        fake.up();
        car = createTemporaryObject(carC, tc);
        tryVerify(() => bubbles("nina").indexOf("Cloudy, eight degrees.") >= 0, 5000, "her reply drawn: " + bubbles("nina"));
        verify(bubbles("you").indexOf("what is the weather tomorrow") >= 0);
        fake.setConversation([]);
    }
    // tests/shell.spec.mjs: "her screen loads" (its part a car has: her card, its state "asleep"; no side page, no
    // address looked for: a car's view has no shell)
    function test_17_live_herScreenLoads() {
        fake.push({ status: liveAsleep });
        car = createTemporaryObject(carC, tc);
        tryVerify(() => Presenter.up);
        tryCompare(findChild(car, "car-state"), "text", "asleep");
        verify(shown("face"));
    }

    // tests/screens-shared.spec.mjs: "a tool's card is her core's: none without it; put by her core, …" (the car's part:
    // her view makes no card of a tool's event by itself; her core's put is what docks; in the car the card that is up is
    // the System UI's to draw, so "open" is the record's, and its glyph is none)
    // the fixtures' record, cleared for a case and put back after it (the next cases read it)
    function clearRecord() {
        const was = fake.screen();
        fake.write({ drop: (was.guests || []).map(g => g.key), openGuest: "" });
        return was;
    }
    function putBack(was) { fake.write({ guests: was.guests, openGuest: was.openGuest || "" }); fake.drop(); fake.up(); }
    function test_18_live_aToolsCardIsHerCores() {
        const was = clearRecord();
        car = createTemporaryObject(carC, tc);
        tryVerify(() => Presenter.up);
        fake.push({ tool: { name: "web_search", args: { query: "news" }, result: { status: "done", text: "Three things happened today." } } });
        wait(800);
        verify(!shown("glyph-info"), "a screen made a tool's card by itself");
        compare((Presenter.screen.guests || []).length, 0);
        fake.write({ put: [{ key: "music", kind: "music", scene: "music", title: "Music", station: "Test FM", at: String(Date.now()) }], openGuest: "music" });
        tryCompare(Presenter.screen, "openGuest", "music");
        verify(!shown("glyph-music"), "the card that is up has no glyph");
        fake.write({ put: [{ key: "info", kind: "info", scene: "info", title: "Info", text: "News.", at: String(Date.now()) }], openGuest: "info" });
        tryVerify(() => shown("glyph-music") && Presenter.screen.openGuest === "info", 5000, "both cards: the radio docked, the info up");
        verify(!shown("glyph-info"));
        compare(Presenter.screen.guests.map(g => g.key).sort(), ["info", "music"]);
        putBack(was);
    }
    // tests/screens-shared.spec.mjs: "a screen starting later shows what the others show"
    function test_19_live_aScreenStartingLaterShowsWhatTheOthersShow() {
        const was = clearRecord();
        fake.write({ put: [{ key: "music", kind: "music", scene: "music", title: "Music", station: "Test FM", at: String(Date.now()) },
                           { key: "info", kind: "info", scene: "info", title: "Info", text: "News.", at: String(Date.now()) }], openGuest: "info" });
        fake.drop(); fake.up();
        car = createTemporaryObject(carC, tc);
        tryVerify(() => shown("glyph-music"), 5000, "the radio docked, as the record has it");
        compare(Presenter.screen.openGuest, "info");
        verify(!shown("glyph-info"));
        putBack(was);
    }

    // ivx-controller (24 December): her turns lie below 55% of her height, where Live's gradient darkens, at Live's sizes
    function test_20_herTurnsBelowHerGradientsLine() {
        car = createTemporaryObject(carC, tc);
        tryVerify(() => Presenter.up);
        for (let k = 0; k < 6; k++) {
            fake.push({ turn: { text: "Question number " + k + " about the road ahead and the weather there?" } });
            fake.push({ replyDone: { said: "Answer " + k + ": dry, eight degrees, light traffic on the ring road." } });
        }
        const chat = findChild(car, "chat");
        tryVerify(() => chat.count >= 12);
        wait(200);
        const top = chat.mapToItem(car, 0, 0).y;
        verify(top >= car.height * 0.55 - 0.5, "her turns from 55% down: " + top);
        verify(inside(chat));
        const b = chat.itemAtIndex(chat.count - 1);
        compare(findChild(b, "text").font.pixelSize, 16, "Live's size");
    }
    // Live's .flag: hidden without surprises; "⚑ N" for the new ones; a quiet "⚑" for those only open; a tap asks her
    function test_21_herFlagAsLives() {
        car = createTemporaryObject(carC, tc);
        tryVerify(() => Presenter.up);
        verify(!shown("car-flag"), "CONTROL: no surprises, no flag");
        const st = JSON.parse(JSON.stringify(fake.stateNow()));
        st.facts = st.facts || {}; st.facts.surprises = { unseen: 2, open: 3 };
        fake.setState(st); fake.drop(); fake.up();
        tryVerify(() => shown("car-flag"));
        const f = findChild(car, "car-flag");
        compare(f.contentItem.text, "⚑ 2");
        verify(inside(f));
        fake.clearCalls();
        waitForRendering(car); // her name's row laid out with the flag
        mouseClick(f);
        tryVerify(() => fake.calls().some(c => c.call === "Do" && c.action === "type" && c.arg === "What surprised you?"), 5000,
                  "asked: " + JSON.stringify(fake.calls()));
        st.facts.surprises = { unseen: 0, open: 3 };
        fake.setState(st); fake.drop(); fake.up();
        tryCompare(f.contentItem, "text", "⚑");
        delete st.facts.surprises;
        fake.setState(st); fake.drop(); fake.up();
        tryVerify(() => !shown("car-flag"));
    }

    // her look of the day turns at LOCAL midnight, as Live's (nina-card.js: names[(day * 7 + year) % 8], its day by the
    // local date): five minutes before and after the 24th of December 2026 began, here
    function test_22_herLookOfTheDayByTheLocalDate() {
        car = createTemporaryObject(carC, tc);
        const v = findChild(car, "view-nina");
        compare(v.lookOn(new Date(2026, 11, 23, 23, 55)), "sketch", "the 23rd, day 357");
        compare(v.lookOn(new Date(2026, 11, 24, 0, 5)), "snapshot", "the 24th, day 358, from local midnight");
        compare(v.lookOn(new Date(2026, 0, 1, 0, 1)), v.personas[(1 * 7 + 2026) % 8], "the first day of a year is day 1");
    }

    // ---- the person's words as Live draws them (nina-kiosk nina-presenter.js, nina-card.js bubble()): her port's
    // hearing events (panel.proto 13-26), each by the hearing's number (seq)
    function yours() { return Presenter.conversation.filter(l => l.who === "you"); }
    function lastYours() { return yours().slice(-1)[0] || {}; }
    function fresh() { // a conversation of its own: what an earlier test left open is not this one's
        fake.drop(); fake.setConversation([]); fake.up();
        car = createTemporaryObject(carC, tc);
        tryVerify(() => Presenter.up && Presenter.conversation.length === 0 && Presenter.listeningTo === -1, 5000, "a fresh conversation");
    }
    function lastLabel() { // the newest bubble of the person's, as drawn
        const chat = findChild(car, "chat");
        for (let k = chat.count - 1; k >= 0; k--) { const it = chat.itemAtIndex(k); if (it && it.mine) return findChild(it, "text"); }
        return null;
    }
    function test_23_thePersonsWordsAsTheyAreHeard() {
        fresh();
        fake.push({ status: { awake: true, mind: true, hearing: true } });
        const dots = findChild(car, "listening");
        fake.push({ vadStart: { seq: 41 } });
        tryVerify(() => Presenter.listeningTo === 41 && dots && dots.visible, 3000, "the dots before any word: " + Presenter.listeningTo + " " + (dots ? dots.visible + " " + dots.parent.on + " " + Presenter.status.awake : "no item"));
        fake.push({ interim: { seq: 41, text: "play some" } });
        tryVerify(() => lastYours().text === "play some", 3000, "the words forming: " + JSON.stringify(lastYours()));
        verify(lastYours().live && !lastYours().parts[0].final && Presenter.listeningTo === -1 && !dots.visible);
        tryVerify(() => lastLabel() && lastLabel().text.indexOf("<i>") >= 0, 3000, "still forming: slanted and fainter");
        fake.push({ heard: { seq: 41, text: "play some jazz" } });
        tryVerify(() => lastYours().parts[0].final && lastYours().text === "play some jazz");
        fake.push({ vadStart: { seq: 42 } });
        fake.push({ interim: { seq: 42, text: "please" } });
        tryVerify(() => lastYours().text === "play some jazz please", 3000, "two utterances, one bubble: " + JSON.stringify(lastYours()));
        compare(lastYours().parts.length, 2);
        tryVerify(() => lastLabel().text.indexOf("\u2502") >= 0, 3000, "a cut between the two");
        fake.push({ turn: { text: "play some jazz please" } });
        tryVerify(() => !lastYours().live, 3000, "the turn closes it");
        compare(yours().filter(l => l.text === "play some jazz please").length, 1, "once, not again for the turn");
        // her own voice heard back: its bubble goes
        fake.push({ vadStart: { seq: 43 } });
        fake.push({ interim: { seq: 43, text: "It's nine" } });
        tryVerify(() => lastYours().text === "It's nine");
        fake.push({ echo: { seq: 43, text: "It's nine" } });
        tryVerify(() => lastYours().text === "play some jazz please", 3000, "the echo's bubble gone: " + JSON.stringify(lastYours()));
        // the dots stay 2.5 s after the voice ends, for the words to come
        fake.push({ vadStart: { seq: 44 } });
        tryVerify(() => Presenter.listeningTo === 44);
        fake.push({ vadEnd: { seq: 44 } });
        wait(1000);
        compare(Presenter.listeningTo, 44, "still listening a second after its end");
        tryVerify(() => Presenter.listeningTo === -1, 4000);
        // asleep: a voice is only a voice, no dots
        fake.push({ status: { awake: false, mind: true } });
        fake.push({ vadStart: { seq: 45 } });
        tryVerify(() => Presenter.listeningTo === 45);
        verify(!dots.visible, "CONTROL: asleep, no dots");
        fake.push({ phantomName: { seq: 45 } });
        tryVerify(() => Presenter.listeningTo === -1);
    }
    function test_24_aVoiceOverHersHerNameAloneAndAnAside() {
        fresh();
        fake.push({ status: { awake: true, mind: true, speaking: true } });
        const before = yours().length;
        // over her voice: held until a barge-in decides
        fake.push({ vadStart: { seq: 51, tentative: true } });
        fake.push({ interim: { seq: 51, text: "stop" } });
        wait(300);
        compare(yours().length, before, "CONTROL: a tentative hearing is not drawn");
        fake.push({ bargeIn: { seq: 51, heard: "stop" } });
        tryVerify(() => lastYours().text === "stop" && lastYours().parts[0].final);
        fake.push({ turn: { text: "stop" } });
        tryVerify(() => !lastYours().live);
        // her name alone: its late transcript corrects the same bubble, not a second one (Live, 2026-12-01)
        fake.push({ bareName: { seq: 52 } });
        fake.push({ turn: { text: "Nina" } });
        tryVerify(() => lastYours().text === "Nina");
        fake.push({ heard: { seq: 52, text: "Hey Nina" } });
        tryVerify(() => lastYours().text === "Hey Nina", 3000, "corrected: " + JSON.stringify(yours().slice(-2)));
        compare(yours().filter(l => l.text === "Nina" || l.text === "Hey Nina").length, 1, "one bubble for her name");
        // a noise written as her name in quotes: no words
        const n = yours().length;
        fake.push({ interim: { seq: 53, text: "'Nina'" } });
        wait(300);
        compare(yours().length, n, "'Nina' in quotes is a noise");
        // words not for her: the open bubble greys and closes
        fake.push({ interim: { seq: 54, text: "not for you" } });
        tryVerify(() => lastYours().text === "not for you");
        fake.push({ aside: { text: "not for you" } });
        tryVerify(() => lastYours().aside === true && !lastYours().live);
        const chat = findChild(car, "chat");
        tryVerify(() => { for (let k = chat.count - 1; k >= 0; k--) { const it = chat.itemAtIndex(k); if (it && it.mine) return it.own === 0.55; } return false; });
    }
    function test_25_aTypedLineOnceAndHerFlagFromItsEvent() {
        fresh();
        fake.push({ typed: { text: "set a timer for tea" } });
        fake.push({ turn: { text: "set a timer for tea" } });
        tryVerify(() => lastYours().text === "set a timer for tea");
        wait(200);
        compare(yours().filter(l => l.text === "set a timer for tea").length, 1, "typed, then its turn: once");
        verify(!shown("car-flag"), "CONTROL: no surprises");
        fake.push({ surprises: { unseen: 4, open: 4 } });
        tryVerify(() => shown("car-flag"));
        compare(findChild(car, "car-flag").contentItem.text, "\u2691 4");
        fake.push({ surprises: { open: 4 } });
        tryCompare(findChild(car, "car-flag").contentItem, "text", "\u2691");
        fake.push({ surprises: {} });
        tryVerify(() => !shown("car-flag"));
    }
    // A note is her core's line to her model, never drawn on her panel, her voice on or off (in a guest a person read
    // 'A timer or an alarm the person set has rung: "tea". Tell them now, in a few words.' in italics when the tea
    // rang: 24 December 2026). CONTROL: what she then says of it is drawn, as any reply of hers.
    function test_26_aNoteToHerModelIsNeverDrawn() {
        fresh();
        const drawn = () => Presenter.conversation.map(l => l.who + ": " + l.text);
        const instruction = 'A timer or an alarm the person set has rung: "tea". Tell them now, in a few words.';
        for (const voice of [true, false]) {
            fake.push({ prefs: { voice: voice } });
            fake.push({ turn: { note: true, text: "NOTE (urgent): " + instruction } });
            fake.push({ said: { text: "Your tea is ready." } });
            fake.push({ replyDone: { said: "Your tea is ready." } });
            tryVerify(() => drawn().slice(-1)[0] === "nina: Your tea is ready.", 5000, "CONTROL, her own words of it, voice " + voice + ": " + drawn().slice(-2));
            verify(!drawn().some(l => l.indexOf("has rung") >= 0 || l.indexOf("Tell them") >= 0 || l.indexOf("note: ") === 0),
                   "her voice " + (voice ? "on" : "off") + ": the line to her model is drawn: " + JSON.stringify(drawn()));
        }
        fake.push({ prefs: { voice: true } });
    }

    // ---- her question as a card (s-6cc9d47a steps/question-card.md; Live's nina-choice.js): her event "card", the six
    // numbered events of a confirm, a press as choice_answer
    function q(state, more) { // a confirm card's view as core.CardView has it
        return Object.assign({ card: "confirm-r-7", generation: "g1", kind: "confirm", question: "Play SomaFM Groove Salad?",
            options: [{ id: "yes", label: "Yes, this once" }, { id: "no", label: "No" }, { id: "always", label: "Always for this" }],
            to: ["owner"], opened: 1000, until: 1120, state: state }, more || {});
    }
    function cards() { return Presenter.conversation.filter(l => l.who === "card"); }
    function drawn(id) { // the card as drawn in her chat, or null
        const chat = findChild(car, "chat");
        for (let k = 0; k < chat.count; k++) { const it = chat.itemAtIndex(k); const c = it && findChild(it, "card:" + id); if (c && c.visible) return c; }
        return null;
    }
    function labels(c) {
        const out = [];
        for (const id of ["yes", "no", "always", "a", "b", "c", "d", "e", "f"]) { const o = findChild(c, "opt:" + id); if (o && o.visible) out.push(findChild(o, "label").text); }
        return out;
    }
    function test_27_herQuestionAsACardThroughItsSixEvents() {
        fresh();
        fake.push({ turn: { text: "I am bored" } });
        fake.push({ card: q("open") });                                          // 1: she asks
        tryVerify(() => drawn("confirm-r-7"), 3000, "event 1: the card drawn");
        let c = drawn("confirm-r-7");
        compare(findChild(c, "question").text, "Play SomaFM Groove Salad?");
        compare(labels(c), ["Yes, this once", "No", "Always for this"], "the options in the card's order, in its words");
        verify(findChild(c, "opt:yes").height >= 48, "a 48 px target");
        verify(!findChild(c, "state").visible, "open: no state line");
        fake.clearCalls();
        mouseClick(findChild(c, "opt:yes"));
        tryVerify(() => fake.calls().some(x => x.call === "Do" && x.action === "choice_answer"), 3000, "a press is choice_answer");
        const d = fake.calls().find(x => x.action === "choice_answer");
        compare(JSON.parse(d.arg), { card: "confirm-r-7", generation: "g1", option: "yes" });
        fake.push({ turn: { text: "and something after it" } });
        fake.push({ card: q("withdrawn") });                                     // 4: the car drives off
        tryVerify(() => !drawn("confirm-r-7"), 3000, "event 4: off her screen");
        compare(cards().length, 0, "not drawn as closed either");
        fake.push({ card: q("open") });                                          // 5: the car stands again
        tryVerify(() => drawn("confirm-r-7"), 3000, "event 5: back");
        const conv = Presenter.conversation, at = conv.findIndex(l => l.who === "card");
        compare(conv[at + 1].text, "and something after it", "back where it was asked, not as a new question at the end");
        compare(cards().length, 1, "the same card, once");
        fake.push({ card: q("answered", { chosen: "yes", by: "tapped" }) });     // 2: answered
        tryVerify(() => drawn("confirm-r-7") && findChild(drawn("confirm-r-7"), "state").visible, 3000);
        c = drawn("confirm-r-7");
        compare(findChild(c, "state").text, "Chosen: Yes, this once (tapped)");
        verify(!findChild(c, "opt:no").enabled, "closed: no more presses");
        compare(findChild(findChild(c, "opt:yes"), "mark").text, "\u2713 Chosen");
        fake.push({ card: q("lapsed", { card: "confirm-r-8" }) });                // 3: nobody answered
        tryVerify(() => drawn("confirm-r-8"));
        compare(findChild(drawn("confirm-r-8"), "state").text, "No longer asked: nobody answered");
        fake.push({ card: q("replaced", { card: "confirm-r-9" }) });              // 6: a newer asking
        tryVerify(() => drawn("confirm-r-9"));
        compare(findChild(drawn("confirm-r-9"), "state").text, "Replaced by a newer question");
        fake.push({ card: q("withdrawn", { card: "confirm-r-10" }) });            // withdrawn before it was ever drawn
        wait(150);
        verify(!drawn("confirm-r-10") && cards().length === 3, "nothing drawn for it");
    }
    // a press she does not take: refused with its words, the card as it was; her conversation again (a reconnect) has
    // the cards with their states; past four options "Show N more"; a card of several ticks, then its Done
    SignalSpy { id: refusals; target: Presenter; signalName: "refused" }
    function test_28_aRefusedPressTheConversationAgainMoreAndSeveral() {
        fresh();
        fake.push({ card: q("open") });
        tryVerify(() => drawn("confirm-r-7"));
        refusals.clear();
        fake.refuse = "another generation of this card";
        mouseClick(findChild(drawn("confirm-r-7"), "opt:no"));
        tryVerify(() => refusals.count === 1, 3000, "refused");
        verify(String(refusals.signalArguments[0][0]).indexOf("another generation of this card") >= 0);
        tryVerify(() => cards()[0].busy === "", 3000, "the press no longer pending");
        compare(cards()[0].card.state, "open", "the card as it was");
        fake.refuse = "";
        fake.drop();
        fake.setConversation([{ turn: { text: "I am bored" } }, { card: q("open") }, { card: q("answered", { chosen: "no", by: "said" }) },
                              { replyDone: { said: "All right, no music." } }]);
        fake.up();
        tryVerify(() => cards().length === 1 && cards()[0].card.state === "answered", 3000, "kept with her conversation, its last state");
        tryVerify(() => drawn("confirm-r-7"));
        compare(findChild(drawn("confirm-r-7"), "state").text, "Chosen: No (said)");
        const many = { card: "which-3", generation: "1", kind: "which", question: "Which station?", state: "open", none: "None of these",
            options: ["a", "b", "c", "d", "e", "f"].map(x => ({ id: x, label: "Station " + x.toUpperCase(), detail: x === "a" ? "ambient, from San Francisco" : "" })) };
        fake.push({ card: many });
        tryVerify(() => drawn("which-3"));
        let w = drawn("which-3");
        compare(labels(w), ["Station A", "Station B", "Station C", "Station D"], "four, then more");
        compare(findChild(w, "more").visible, true); compare(findChild(findChild(w, "more"), "label").text, "Show 2 more");
        compare(findChild(findChild(w, "opt:a"), "detail").text, "ambient, from San Francisco");
        verify(findChild(w, "opt:none").visible, "the option that closes it with none");
        fake.clearCalls();
        const chat = findChild(car, "chat"), more = findChild(w, "more"); // a tall card scrolls in her chat's part, as any line
        chat.follow = false;
        chat.contentY += more.mapToItem(chat, 0, 0).y - 4;
        waitForRendering(chat);
        verify(more.mapToItem(car, 0, 0).y >= 0 && more.mapToItem(car, 0, more.height).y <= car.height, "scrolled to it");
        mouseClick(more);
        tryVerify(() => labels(drawn("which-3")).length === 6, 3000, "all six");
        compare(fake.calls().length, 0, "more asks her nothing");
        chat.follow = true; chat.positionViewAtEnd(); // back to the newest, as a new line does
        const several = { card: "ways-4", generation: "2", kind: "ways", question: "Which rooms?", state: "open", multiple: true, done: "Go",
            options: [{ id: "a", label: "Kitchen" }, { id: "b", label: "Hall", ticked: true }] };
        fake.push({ card: several });
        tryVerify(() => drawn("ways-4"));
        w = drawn("ways-4");
        verify(findChild(w, "opt:done").enabled, "something ticked: its Go");
        compare(findChild(findChild(w, "opt:done"), "label").text, "Go");
        mouseClick(findChild(w, "opt:a"));
        tryVerify(() => fake.calls().some(x => x.action === "choice_tick"), 3000);
        compare(JSON.parse(fake.calls().find(x => x.action === "choice_tick").arg), { card: "ways-4", generation: "2", option: "a", on: true });
        fake.push({ card: Object.assign({}, several, { state: "answered", chosen: "done", chosen_set: ["a", "b"], by: "tapped" }) });
        tryVerify(() => drawn("ways-4") && findChild(drawn("ways-4"), "state").visible, 3000, "answered: " + JSON.stringify(cards().map(l => l.card.card + " " + l.card.state)));
        compare(findChild(drawn("ways-4"), "state").text, "Chosen: Kitchen, Hall (tapped)");
    }
    // an open card is kept past her conversation's last 20; a closed one goes with the rest
    function test_29_anOpenCardIsKeptHoweverOld() {
        fresh();
        fake.push({ card: q("open") });
        fake.push({ card: q("answered", { card: "confirm-r-1", chosen: "no", by: "said" }) });
        for (let k = 0; k < 25; k++) fake.push({ replyDone: { said: "line " + k } });
        tryVerify(() => Presenter.conversation.some(l => l.text === "line 24"));
        verify(cards().some(l => l.card.card === "confirm-r-7"), "the open one still asked");
        verify(!cards().some(l => l.card.card === "confirm-r-1"), "CONTROL: the closed one let go");
        compare(Presenter.conversation.length, 20);
        // withdrawn, then answered in words: no event of it comes again, and it leaves nothing behind
        fake.push({ card: q("open", { card: "confirm-r-2" }) });
        fake.push({ card: q("withdrawn", { card: "confirm-r-2" }) });
        for (let k = 0; k < 25; k++) fake.push({ replyDone: { said: "later " + k } });
        tryVerify(() => Presenter.conversation.some(l => l.text === "later 24"));
        compare(Presenter.conversation.length, 20, "twenty shown: the withdrawn card not kept among them unseen");
        fake.push({ card: q("open", { card: "confirm-r-2" }) }); // were it told again after all: a new line, the newest
        tryVerify(() => Presenter.conversation.slice(-1)[0].who === "card");
    }
    // in the car her chat's part is lower than a confirm card with its three options: the card's top is shown, so the
    // question is read first; an open card is not faded; answered, the newest line is at the bottom again
    function test_30_anOpenCardShowsItsQuestionFirst() {
        fresh();
        fake.push({ turn: { text: "I am bored on this drive." } });
        fake.push({ replyDone: { said: "I can play some music. Shall I put on SomaFM Groove Salad?" } });
        fake.push({ card: q("open") });
        tryVerify(() => drawn("confirm-r-7"));
        const chat = findChild(car, "chat");
        verify(drawn("confirm-r-7").height > chat.height, "taller than her chat's part: " + drawn("confirm-r-7").height + " > " + chat.height);
        const qn = () => findChild(drawn("confirm-r-7"), "question");
        wait(500); // settled: every placing of her chat done
        const qy = qn().mapToItem(chat, 0, 0).y;
        verify(qy >= 0 && qy + qn().height <= chat.height, "the question inside her chat's part: " + qy);
        verify(findChild(drawn("confirm-r-7"), "opt:yes").mapToItem(chat, 0, 0).y < chat.height, "its first option begun under it");
        // her lines after it push it up into the fade: open, it is not faded
        fake.push({ said: { text: "Or something else." } });
        fake.push({ replyDone: { said: "Or something else." } });
        wait(500);
        let it = drawn("confirm-r-7"); while (it && it.parent !== chat.contentItem) it = it.parent;
        verify(it && it.y - chat.contentY < chat.fade, "it is in the fade: " + (it ? it.y - chat.contentY : "not drawn"));
        compare(it.opacity, 1, "an open card is not faded");
        fake.push({ card: q("answered", { chosen: "yes", by: "tapped" }) });
        fake.push({ replyDone: { said: "Groove Salad is starting." } });
        tryVerify(() => chat.atYEnd, 3000, "answered: the newest at the bottom again");
    }
    // her real core with the real radio (s-6cc9d47a): the card comes, then her reply ("All right.") after it; the open
    // card is not the newest line, and its question is still what the person sees first
    function test_32_herReplyAfterAnOpenCardLeavesItsQuestionShown() {
        fresh();
        fake.push({ card: q("open") });
        fake.push({ replyDone: { said: "All right." } });
        tryVerify(() => drawn("confirm-r-7"));
        const chat = findChild(car, "chat");
        const qn = () => findChild(drawn("confirm-r-7"), "question");
        const inside = (what) => { wait(500); const y = qn().mapToItem(chat, 0, 0).y;
                                   verify(y >= 0 && y + qn().height <= chat.height, what + ": the question inside her chat's part: " + y); };
        inside("her reply after it");
        verify(!chat.atYEnd, "her reply under it, scrolled to");
        // the person scrolls down to her reply: left there; a new line: the question again
        chat.positionViewAtEnd(); chat.movementEnded();
        verify(!chat.follow, "scrolled down by the person");
        wait(300);
        verify(chat.atYEnd, "not taken back by itself");
        fake.push({ replyDone: { said: "Shall I?" } });
        inside("a new line");
        // answered: nothing is asked; the newest at the bottom, and how it was answered is seen (it fades by that line)
        fake.push({ card: q("answered", { chosen: "yes", by: "tapped" }) });
        tryVerify(() => chat.atYEnd, 3000, "answered: the newest at the bottom again");
        wait(300);
        const st = findChild(drawn("confirm-r-7"), "state");
        verify(st.visible && st.mapToItem(chat, 0, 0).y + st.height <= chat.height, "its state inside her chat's part");
        let it = drawn("confirm-r-7"); while (it && it.parent !== chat.contentItem) it = it.parent;
        verify(it.y - chat.contentY < 0, "its top above her chat's part: " + (it.y - chat.contentY));
        verify(it.opacity > 0.5, "and it is seen: " + it.opacity); // two of her lines after it: in the fade, as they are
    }
    // a long answer of hers (the news, read out): taller than her chat's part twice over, it is the newest line and
    // is seen, not faded out by its top far above (the rehearsal on the image, 2026-12-24: neither it nor the question
    // before it was on her panel while she read it)
    function test_33_aLongAnswerIsSeen() {
        fresh();
        fake.push({ turn: { text: "what's the news today" } });
        let said = "Here are three headlines.";
        for (let k = 0; k < 9; k++) said += " From The Guardian, a long headline about the day's events, number " + k + ", read out.";
        fake.push({ replyDone: { said: said } });
        tryVerify(() => Presenter.conversation.some(l => l.text === said));
        const chat = findChild(car, "chat");
        wait(500); // settled
        const it = chat.itemAtIndex(chat.count - 1);
        verify(it && it.height > 2 * chat.height, "taller than twice her chat's part: " + (it ? it.height : "not drawn") + " > 2 x " + chat.height);
        verify(chat.atYEnd, "the newest at the bottom");
        verify(it.opacity > 0.9, "the newest line seen: " + it.opacity);
    }
    // her real core's recording of a confirm's events (nina-controller, s-6cc9d47a steps/question-card-events.jsonl):
    // each line as her panel tells it, the view after it
    function test_31_herRealCoresRecordingOfACard() {
        fresh();
        const ev = fixtures.jsonl("question-card-events.jsonl");
        compare(ev.length, 7, "the recording");
        const ids = () => cards().map(l => l.card.card + ":" + l.card.state);
        const step = (k, want, what) => { fake.push({ card: ev[k] }); tryVerify(() => JSON.stringify(ids()) === JSON.stringify(want), 3000, what + ": " + JSON.stringify(ids())); };
        step(0, ["confirm-q-1:open"], "1 she asks");
        tryVerify(() => drawn("confirm-q-1"));
        compare(findChild(drawn("confirm-q-1"), "question").text, "May I play the radio?");
        compare(labels(drawn("confirm-q-1")), ["Yes, this once", "No", "Always for this"]);
        step(1, ["confirm-q-1:answered"], "2 answered");
        tryVerify(() => drawn("confirm-q-1") && findChild(drawn("confirm-q-1"), "state").visible);
        compare(findChild(drawn("confirm-q-1"), "state").text, "Chosen: Yes, this once (tapped)");
        step(2, ["confirm-q-1:answered", "confirm-q-2:open"], "a second question");
        step(3, ["confirm-q-1:answered"], "4 the car drives: off her screen");
        step(4, ["confirm-q-1:answered", "confirm-q-2:open"], "5 it stands: back, the same card in its place");
        step(5, ["confirm-q-1:answered"], "4 again");
        step(6, ["confirm-q-1:answered", "confirm-q-3:open"], "a third question while the second is away");
        fake.push({ card: ev[4] }); // the second back again: in its place, before the third
        tryVerify(() => JSON.stringify(ids()) === JSON.stringify(["confirm-q-1:answered", "confirm-q-2:open", "confirm-q-3:open"]), 3000, JSON.stringify(ids()));
        tryVerify(() => drawn("confirm-q-3"));
        fake.clearCalls();
        mouseClick(findChild(drawn("confirm-q-3"), "opt:no"));
        tryVerify(() => fake.calls().some(x => x.action === "choice_answer"));
        compare(JSON.parse(fake.calls().find(x => x.action === "choice_answer").arg), { card: "confirm-q-3", generation: "q-3", option: "no" });
    }
}
