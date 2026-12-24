// What her host is told and asked (a car's System UI, contract ivx.persona: ivxcontrol.h), as her presenter has it for
// any view: her mood for what stands for her elsewhere, from her status and her link; and the two buttons on her
// picture whose doing is her host's, asked only while a host takes them. No view of hers is drawn here.
import QtQuick
import QtTest
import Nina

TestCase {
    name: "Host"

    SignalSpy { id: asked; target: Presenter; signalName: "hostAsk" }

    function test_1_herMoodFromHerStatusHerLinkFirst() {
        fake.push({ status: { awake: false } });
        tryCompare(Presenter, "mood", "asleep");
        fake.push({ status: { awake: true } });
        tryCompare(Presenter, "mood", "awake");
        fake.push({ status: { awake: true, hearing: true } });
        tryCompare(Presenter, "mood", "hearing");
        fake.push({ status: { awake: true, hearing: true, speaking: true } });
        tryCompare(Presenter, "mood", "speaking");
        fake.push({ status: { heeding: true } }); // her name just heard: she attends
        tryCompare(Presenter, "mood", "awake");
        fake.drop();
        tryCompare(Presenter, "mood", "away");
        fake.up();
        tryVerify(() => Presenter.mood !== "away");
    }
    // CONTROL first: no host, nothing asked
    function test_2_herButtonsAskOnlyAHostThatTakesThem() {
        asked.clear();
        verify(!Presenter.hostAsks);
        verify(!Presenter.askHost("small"), "no host: not asked");
        compare(asked.count, 0);
        Presenter.hostAsks = true;
        verify(Presenter.askHost("small"));
        verify(!Presenter.askHost("quit"), "no word of hers");
        // Home and Settings are the car's top bar's now (the owner, 24 December 2026): no longer hers to ask
        verify(!Presenter.askHost("home"), "home: not hers"); verify(!Presenter.askHost("settings"), "settings: not hers");
        compare(asked.count, 1);
        compare(asked.signalArguments[0][0], "small");
        Presenter.hostAsks = false;
    }
}
