// a plugin's card from its data (the host plugin's, fsttm-live's protojson golden), as nina-plugin-card.js does it
import QtQuick
import QtTest
import Nina

TestCase {
    id: tc
    name: "PluginCard"
    when: windowShown
    visible: true // a TestCase is not drawn by itself: its cards are, to be tapped
    width: 700; height: 1400

    Component { id: cardC; PluginCard { plugin: "host"; width: 680 } }
    property var card: null

    function item(name) { const x = findChild(card, name); verify(x, "no " + name); return x; }
    function lastDo() {
        const cs = fake.calls().filter(c => c.call === "Do");
        return cs[cs.length - 1];
    }
    function bodyOf(c) { return JSON.parse(c.arg).body; }
    function init() {
        fake.refuse = "";
        fake.clearCalls();
        card = createTemporaryObject(cardC, tc);
        tryVerify(() => !!Presenter.cards.host && !!findChild(card, "host.limit"));
        waitForRendering(card); // laid out: a tap lands where its button is
    }

    function test_askedForAndDrawn() {
        const ask = fake.calls().filter(c => c.call === "Do")[0];
        compare(ask.action, "plugin_call");
        compare(JSON.parse(ask.arg).path, "/ui/card");
        compare(JSON.parse(ask.arg).plugin, "host");
        compare(item("title").text, "This machine");
        compare(item("host.limit").text, "75");
        compare(item("host.supervise").checked, true);
        compare(item("host.zone").currentValue, "");
        compare(item("host.zone").currentText, "the warmest");
        verify(findChild(card, "heading:Its sensors"));
    }
    function test_saveSendsTheCardsValues() {
        mouseClick(item("host.button.Save"));
        const c = lastDo();
        compare(JSON.parse(c.arg).path, "/ui/settings");
        const b = bodyOf(c);
        compare(b.supervise, "true");
        compare(b.limit, "75");
        compare(b.stop, "85");
        compare(b.every, "30");
        compare(b.zone, "");
        compare(b.name, "");
    }
    function test_typingKeptThroughARedraw() {
        const f = item("host.limit");
        f.forceActiveFocus();
        f.selectAll();
        keyClick(Qt.Key_7); keyClick(Qt.Key_0);
        compare(f.text, "70");
        // the plugin's reading, 30 s later: its card again, a new subtitle
        const again = JSON.parse(JSON.stringify(fixtures.json("host-card.protojson.json").uiCard.card));
        again.sub = "a new reading";
        fake.push({ uiCard: { plugin: "host", card: again } });
        compare(item("sub").text, "a new reading");
        compare(item("host.limit").text, "70");
        mouseClick(item("host.button.Save"));
        compare(bodyOf(lastDo()).limit, "70");
        // answered: the person's values give way to the plugin's card
        tryCompare(item("host.limit"), "text", "75");
    }
    function test_anActsArgsOverTheValues() {
        mouseClick(item("host.button.Remove.Ana's phone"));
        const c = lastDo();
        compare(JSON.parse(c.arg).path, "/ui/unpair");
        compare(bodyOf(c).name, "Ana's phone");
    }
    function test_aRefusalIsSaid() {
        fake.refuse = "no plugin host";
        mouseClick(item("host.button.Save"));
        tryCompare(item("msg"), "text", "no plugin host");
        fake.refuse = "";
    }
    function test_theCodeFromItsOwnEvent() {
        const box = item("code:host_pairing");
        verify(!box.visible);
        fake.push({ code: { plugin: "host", event: "host_pairing", qr: "data:image/png;base64,UVI=", text: "pair:x" } });
        tryVerify(() => box.visible);
        compare(item("code-text").text, "pair:x");
        fake.push({ code: { plugin: "host", event: "host_pairing" } });
        tryVerify(() => !box.visible);
    }
}
