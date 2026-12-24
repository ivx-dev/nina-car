// tst_screen: what her screens show, as this view follows it and writes it (nina-presenter.js's rules; the fake is her
// panel's own rules: each write the next rev, a write from an older one refused with the record as it is now)
#include "fakeport.h"
#include "presenter.h"
#include "screen.h"
#include <QFile>
#include <QJsonArray>
#include <QJsonDocument>
#include <QtTest>
#include <QSignalSpy>

static QJsonObject fixture(const QString &name) {
  QFile f(QString(FIXTURES) + "/" + name);
  return f.open(QIODevice::ReadOnly) ? QJsonDocument::fromJson(f.readAll()).object() : QJsonObject{};
}

class TstScreen : public QObject {
  Q_OBJECT
  FakePort *fake = nullptr;
  Screen *screen = nullptr;
  QStringList keys() const {
    QStringList k;
    for (const auto &g : screen->guests()) k << g.toMap().value("key").toString();
    return k;
  }
  QJsonObject lastCall() const { return fake->calls().last().toObject(); }
  // a write of another screen's (page-b), taken by her panel and told to every screen
  void other(QJsonObject w, bool tell = true) { w.insert("from", "page-b"); fake->write(w, tell); }

  // her prefs: the event (her order) and the answer (no order) in either order end on the last write's
  struct Prefs {
    FakePort port;
    Presenter p{&port, QUrl()};
    Prefs() { port.setState(QJsonObject{{"prefs", QJsonObject{{"mic", false}, {"voice", true}}}}); port.start(); port.hold(true); }
    bool mic() const { return p.prefs().value("mic").toBool(); }
  };

private slots:
  void init() {
    fake = new FakePort(this);
    screen = new Screen(fake, "qt-test", this);
    connect(fake, &Port::event, screen, [this](const QJsonObject &e) { if (e.contains("screen")) screen->follow(e.value("screen").toObject()); });
    connect(fake, &Port::state, screen, [this](const QJsonObject &s) { screen->follow(s.value("facts").toObject().value("screen").toObject()); });
    QJsonObject a = fixture("ascreen.protojson.json");
    QVERIFY(!a.isEmpty());
    fake->write(a, false);
    fake->start();
  }
  void cleanup() { delete screen; delete fake; }
  // her setup opened here, then her core's restart (the link lost, her state again): done, once. CONTROL: a link lost
  // and back without her setup opened here is no setup's end
  void setupDoneAfterItsRestart() {
    qputenv("NINA_QT_OPEN_LOG", "1");
    FakePort port;
    Presenter p(&port, QUrl());
    QSignalSpy done(&p, &Presenter::setupDone);
    port.setState(QJsonObject{{"facts", QJsonObject{{"panel", QJsonObject{{"web", "127.0.0.1:41241"}}}}}});
    port.start();
    port.drop(); port.start();
    QCOMPARE(done.count(), 0); // CONTROL: no setup opened here
    p.openSetup();
    QCOMPARE(p.opened(), QString("http://127.0.0.1:41241/nina/setup.html?app=qt"));
    port.start(); // a state while her setup is open (no restart): not done
    QCOMPARE(done.count(), 0);
    port.drop(); port.start(); // her setup's restart
    QCOMPARE(done.count(), 1);
    port.drop(); port.start(); // a later restart: not her setup's
    QCOMPARE(done.count(), 1);
  }
  // her settings page (the owner, 2026-12-24): Live's page from her panel's web in her window's web view, only where
  // the window has one (setWebPages); her Qt cards otherwise. CONTROL: no web view, or her web not known: none
  void settingsPageIsLivesWhereThereIsAWebView() {
    FakePort port;
    Presenter p(&port, QUrl());
    QSignalSpy told(&p, &Presenter::stateChanged);
    p.setWebPages(true);
    QVERIFY(told.count() > 0);
    QCOMPARE(p.settingsPage(), QUrl()); // her web not known yet
    port.setState(QJsonObject{{"facts", QJsonObject{{"panel", QJsonObject{{"web", "127.0.0.1:41241"}}}}}});
    port.start();
    QCOMPARE(p.settingsPage(), QUrl("http://127.0.0.1:41241/nina/side.html?page=settings&app=qt"));
    p.setWebPages(false);
    QCOMPARE(p.settingsPage(), QUrl()); // CONTROL: no web view: her Qt cards
    p.setWebPages(true);
    port.setState(QJsonObject{{"facts", QJsonObject{{"panel", QJsonObject{{"web", "unix:/run/x.sock"}}}}}});
    port.drop(); port.start();
    QCOMPARE(p.settingsPage(), QUrl()); // a socket is no page's address
  }
  // aside (another profile's window in front): told to her core, and again when she starts again (not kept there)
  void asideToldAndToldAgain() {
    FakePort port;
    Presenter p(&port, QUrl());
    port.start();
    auto asides = [&] {
      QStringList out;
      for (const auto &c : port.calls()) if (c.toObject().value("action").toString() == "aside") out << c.toObject().value("arg").toString();
      return out;
    };
    QCOMPARE(asides(), QStringList{});  // no profile: nothing told
    p.setAside(true);
    QCOMPARE(asides(), QStringList{"on"});
    p.setAside(true);                   // the same: not again
    QCOMPARE(asides().size(), 1);
    port.up();                          // her core again: told again
    QCOMPARE(asides(), (QStringList{"on", "on"}));
    p.setAside(false);
    QCOMPARE(asides().last(), QString("off"));
  }
  void prefsTheEventBeforeItsAnswer() {
    Prefs t;
    t.p.setPrefs({{"mic", true}});
    QVERIFY(t.mic());       // her prefs event first
    t.port.release(0);      // then its answer: the same
    QVERIFY(t.mic());
  }
  void prefsTwoQuickTogglesEndOnTheSecond() {
    Prefs t;
    t.p.setPrefs({{"mic", true}});  // A
    t.p.setPrefs({{"mic", false}}); // B: its event before A's answer
    QVERIFY(!t.mic());
    t.port.release(1);              // B's answer first
    t.port.release(0);              // then A's: not drawn over B
    QVERIFY2(!t.mic(), "A's answer, late, drawn over B");
  }
  void prefsTwoQuickTogglesAnswersInOrder() {
    Prefs t;
    t.p.setPrefs({{"mic", true}});
    t.p.setPrefs({{"mic", false}});
    t.port.release(0);
    QVERIFY(!t.mic());
    t.port.release(0);
    QVERIFY(!t.mic());
  }
  void prefsWithoutHerStreamTheAnswersDraw() {
    Prefs t;
    t.port.quiet = true;            // no prefs event: the answers alone
    t.p.setPrefs({{"mic", true}});
    QVERIFY(!t.mic());              // nothing told yet
    t.port.release(0);
    QVERIFY(t.mic());               // its answer drawn
    t.p.setPrefs({{"mic", false}}); // A
    t.p.setPrefs({{"voice", false}, {"mic", true}}); // B
    t.port.release(1);              // B's answer
    t.port.release(0);              // A's, late: not drawn
    QVERIFY(t.mic());
    QVERIFY(!t.p.prefs().value("voice").toBool());
  }


  void startsWithTheRecord() {
    QCOMPARE(keys(), QStringList({"music", "timers", "weather"}));
    QCOMPARE(screen->openGuest(), QString("weather"));
    QCOMPARE(screen->stage().value("what").toString(), QString("videos"));
    QCOMPARE(screen->rev(), Q_INT64_C(1));
  }
  void followsAnotherScreen() {
    other({{"openGuest", "timers"}});
    QCOMPARE(screen->openGuest(), QString("timers"));
    QCOMPARE(screen->rev(), Q_INT64_C(2));
  }
  void anOlderRevisionIsNothing() {
    other({{"openGuest", "timers"}});
    QJsonObject old = fake->screen();
    old.insert("rev", 1);
    old.insert("openGuest", "music");
    emit fake->event(QJsonObject{{"screen", old}});
    QCOMPARE(screen->openGuest(), QString("timers"));
  }
  void anotherRunStartsAnew() { // her panel started again: rev 1 of the new run is after rev 2 of the old
    other({{"openGuest", "timers"}});
    fake->restart(1797900000000);
    other({{"put", QJsonArray{QJsonObject{{"key", "news"}, {"kind", "info"}, {"title", "News"}}}}, {"openGuest", "news"}});
    QCOMPARE(screen->rev(), Q_INT64_C(1));
    QCOMPARE(screen->openGuest(), QString("news"));
    QCOMPARE(keys(), QStringList({"news"}));
  }
  void aGlyphOpensItsCard() {
    screen->open("music");
    QCOMPARE(screen->openGuest(), QString("music"));
    const QJsonObject w = lastCall();
    QCOMPARE(w.value("call").toString(), QString("SetScreen"));
    QCOMPARE(w.value("openGuest").toString(), QString("music"));
    QCOMPARE(w.value("openWas").toString(), QString("weather"));
    QVERIFY(!w.contains("rev"));
    QCOMPARE(w.value("from").toString(), QString("qt-test"));
    QCOMPARE(fake->screen().value("openGuest").toString(), QString("music"));
  }
  void theOpenGlyphDocks() {
    screen->open("weather"); // open already: docked
    QCOMPARE(screen->openGuest(), QString());
    QVERIFY(!fake->screen().contains("openGuest"));
  }
  void itsOwnWriteToldBackIsNothing() {
    int changes = 0;
    connect(screen, &Screen::changed, this, [&changes] { ++changes; });
    screen->dock();
    QCOMPARE(changes, 1); // drawn at once; its event (from: this view) not drawn again
    QCOMPARE(screen->rev(), Q_INT64_C(2));
  }
  void aCloseIsADropByKey() {
    screen->close("music");
    const QJsonObject w = lastCall();
    QCOMPARE(w.value("drop").toArray(), QJsonArray({"music"}));
    QVERIFY(!w.contains("rev")); // applied to the record as it is: nothing her core put meanwhile overwritten
    QVERIFY(!w.contains("guests"));
    QCOMPARE(keys(), QStringList({"timers", "weather"}));
  }
  void theLastCardClosesToo() {
    screen->close("music");
    screen->close("timers");
    screen->close("weather"); // the open one, and the last: dropped, closed with it
    QVERIFY(keys().isEmpty());
    QCOMPARE(screen->openGuest(), QString());
    QVERIFY(!fake->screen().contains("guests"));
    QVERIFY(!fake->screen().contains("openGuest"));
  }
  // a record heard while its own write is out: held, then shown when it came after that write
  void heardWhileWritingShownAfter() {
    fake->hold(true);
    screen->open("music");                        // taken by her panel (rev 2), its answer still on its way
    other({{"openGuest", "timers"}});             // another screen's, after it (rev 3): held
    QCOMPARE(screen->openGuest(), QString("music"));
    fake->hold(false);
    QCOMPARE(screen->openGuest(), QString("timers"));
    QCOMPARE(screen->rev(), Q_INT64_C(3));
  }
  // a dock while her core opens another card: the dock names the card it saw (openWas), her core's stays open
  void aDockNeverClosesWhatHerCoreOpened() {
    fake->hold(true);
    screen->dock(); // the weather's, as this view shows it
    const QJsonObject w = lastCall();
    QCOMPARE(w.value("openWas").toString(), QString("weather"));
    QVERIFY(!w.contains("rev"));
    QJsonObject core{{"put", QJsonArray{QJsonObject{{"key", "news"}, {"kind", "info"}, {"title", "News"}}}}, {"openGuest", "news"}};
    fake->write(core); // her core's (from ""), after the dock: heard while the dock is out, held
    QCOMPARE(screen->openGuest(), QString());
    fake->hold(false);
    QCOMPARE(screen->openGuest(), QString("news"));
    QCOMPARE(fake->screen().value("openGuest").toString(), QString("news"));
    // and the other way: her core's open first, the view's dock of what it saw (weather) after it: news stays open
    other({{"openGuest", "weather"}});
    other({{"openGuest", "timers"}}, false); // in flight
    screen->dock();
    QCOMPARE(fake->screen().value("openGuest").toString(), QString("timers"));
  }
  void theStageDocksAndCloses() {
    screen->open("stage"); // docked in the fixture: over her face now, the open card closed
    QCOMPARE(screen->stage().value("min").toBool(), false);
    QCOMPARE(screen->openGuest(), QString());
    screen->stageDock();
    QCOMPARE(fake->screen().value("stg").toObject().value("min").toBool(), true);
    screen->stageClose();
    QVERIFY(!fake->screen().contains("stg"));
    QVERIFY(screen->stage().isEmpty());
  }
  void aReconnectTakesTheRecordItMissed() {
    fake->drop();
    other({{"openGuest", "music"}}, false); // while the stream was down
    fake->up();
    QCOMPARE(screen->openGuest(), QString("music"));
  }
};

QTEST_GUILESS_MAIN(TstScreen)
#include "tst_screen.moc"
