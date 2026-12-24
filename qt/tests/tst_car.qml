// Her car panel (CarPanel, 370x400, the owner's: the right column of a 1280x400 display, her own window): her picture
// over all of it with her bar on it (her name, mic, voice, Home, small), the glyphs of docked cards on its left edge, no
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
        verify(!shown("car-home") && !shown("car-gear") && !shown("car-small"), "CONTROL: no host, no Home, gear or –");
        Presenter.hostAsks = true;
        waitForRendering(car); // her bar laid out anew with the two buttons
        for (const n of ["car-bar", "car-name", "car-orb", "car-mic", "car-voice", "car-home", "car-gear", "car-small"]) {
            verify(shown(n), n + " shown"); verify(inside(findChild(car, n)), n + " inside the panel");
        }
        const xs = ["car-mic", "car-voice", "car-home", "car-gear", "car-small"].map(n => findChild(car, n).mapToItem(car, 0, 0).x);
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
        mouseClick(findChild(car, "car-home"));
        mouseClick(findChild(car, "car-gear"));
        mouseClick(findChild(car, "car-small"));
        compare(asked.count, 3);
        compare(asked.signalArguments[0][0], "home"); compare(asked.signalArguments[1][0], "settings");
        compare(asked.signalArguments[2][0], "small");
        compare(!!Presenter.prefs.mic, !mic, "Home and small change nothing of hers");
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
}
