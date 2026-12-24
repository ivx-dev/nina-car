// tst_voicekey: the keyboard's voice key, case by case (ivx's steps/keyboard-cases.md: the owner's rules 3 and 4, K1-K15):
// what is heard while it is on is the field's, never the person's words to her; when it goes off by itself; whose a
// sentence is that straddles the switch.
#include "fakeport.h"
#include "presenter.h"
#include "voicekey.h"
#include <QJsonArray>
#include <QSignalSpy>
#include <QtTest>

static QJsonObject ev(const char *kind, int seq, const QString &text = {}, bool tentative = false) {
  QJsonObject v{{"seq", seq}};
  if (!text.isNull()) v.insert("text", text);
  if (tentative) v.insert("tentative", true);
  return QJsonObject{{kind, v}};
}

class TstVoiceKey : public QObject {
  Q_OBJECT
  FakePort *fake = nullptr;
  Presenter *p = nullptr;
  VoiceKey *k = nullptr;
  QStringList written; // what the field got
  QStringList told() const { // what her core was told (Do dictate)
    QStringList t;
    for (const auto &c : fake->calls()) if (c.toObject().value("action") == "dictate") t << c.toObject().value("arg").toString();
    return t;
  }
  QStringList yours() const { // the person's words to her, as her bubbles show them
    QStringList t;
    for (const auto &l : p->conversation()) if (l.toMap().value("who") == "you") t << l.toMap().value("text").toString();
    return t;
  }
  void hear(int seq, const QString &words, bool tentative = false) {
    fake->push(ev("vadStart", seq, {}, tentative));
    fake->push(ev("interim", seq, words.section(' ', 0, 0)));
    fake->push(ev("heard", seq, words));
  }

private slots:
  void init() {
    fake = new FakePort(this);
    p = new Presenter(fake, QUrl(), this);
    p->start();
    k = p->voiceKey();
    written.clear();
    connect(k, &VoiceKey::words, this, [this](const QString &w) { written << w; });
  }
  void cleanup() { delete p; delete fake; }

  void whatIsHeardWhileOnIsTheFieldsNotHers() {
    QVERIFY(!k->press());                      // K7: no field, no key
    k->focus("station", VoiceKey::kindOf({{"type", "search"}}));
    QVERIFY(k->shown() && k->press() && k->on());
    QCOMPARE(told(), QStringList{"on"});
    fake->push(ev("vadStart", 1));
    fake->push(ev("interim", 1, "radio"));
    QCOMPARE(k->partial(), QString("radio"));
    fake->push(ev("heard", 1, "radio paradise"));
    hear(2, "Nina, stop the radio");           // K2: her name is text here
    QCOMPARE(written, (QStringList{"radio paradise", "Nina, stop the radio"}));
    QCOMPARE(k->partial(), QString());
    QVERIFY(yours().isEmpty());                // never drawn as words to her
    k->press();
    QCOMPARE(told(), (QStringList{"on", "off"}));
    hear(3, "what's the weather");             // the key off: hers again
    QCOMPARE(yours(), QStringList{"what's the weather"});
    QCOMPARE(written.size(), 2);
  }

  void aSecretFieldMeansNobodyHears() {        // 4, K6, K9
    QCOMPARE(VoiceKey::kindOf({{"type", "password"}}), QString("secret"));
    QCOMPARE(VoiceKey::kindOf({{"type", "text"}, {"autocomplete", "one-time-code"}}), QString("secret"));
    QCOMPARE(VoiceKey::kindOf({{"autocomplete", "cc-number"}}), QString("secret"));
    QCOMPARE(VoiceKey::kindOf({{"type", ""}}), QString("text"));   // an input with no type is text
    QCOMPARE(VoiceKey::kindOf({}), QString("unknown"));            // no report: counts as secret
    k->focus("pin", VoiceKey::kindOf({}));
    QVERIFY(k->secret() && !k->shown() && !k->press());
    QCOMPARE(told(), QStringList{"none"});
    hear(1, "one two three four");
    QVERIFY(written.isEmpty() && yours().isEmpty());
    k->focus("station", "text");               // a text field: the key may come on
    QVERIFY(k->press());
    fake->push(ev("vadStart", 2));
    fake->push(ev("interim", 2, "my pass"));
    k->focus("station", "secret");             // K6: the page swapped it to a password
    QVERIFY(!k->on() && k->partial().isEmpty() && k->lastOff() == "secret");
    fake->push(ev("heard", 2, "my password is"));
    QVERIFY(written.isEmpty() && yours().isEmpty());
    QCOMPARE(told(), (QStringList{"none", "off", "on", "none"}));
    // nobody hears only while it is asked for (her dialogue gives the hearing back by itself, so that a view that is
    // gone cannot leave her deaf): said again while the secret field has the focus, and no more once it is left
    k->setAgain(20);
    k->focus("pin", "secret");
    const int before = told().size();
    QTRY_VERIFY_WITH_TIMEOUT(told().size() >= before + 2, 2000);
    QCOMPARE(told().last(), QString("none"));
    k->leave();
    QCOMPARE(told().last(), QString("off"));
    const int after = told().size();
    QTest::qWait(120);
    QCOMPARE(told().size(), after);            // CONTROL: left, nothing is asked again
  }

  void theKeyGoesOffByItself() {               // 3, K4, K10, K13, K14
    const auto again = [this] { if (!k->on()) QVERIFY(k->press()); };
    k->focus("station", "text");
    again(); k->focus("city", "text");   QCOMPARE(k->lastOff(), QString("field"));   QVERIFY(!k->on());
    again(); k->leave();                 QCOMPARE(k->lastOff(), QString("field"));
    k->focus("station", "text");
    again(); k->closed();                QCOMPARE(k->lastOff(), QString("closed"));
    again(); k->call();                  QCOMPARE(k->lastOff(), QString("call"));
    again(); k->typed();                 QCOMPARE(k->lastOff(), QString("typed"));
    again(); k->enter();                 QCOMPARE(k->lastOff(), QString("enter"));
    again(); k->setParked(false);        QCOMPARE(k->lastOff(), QString("moving"));
    QVERIFY(!k->shown() && !k->press()); // 1: not while moving
    k->setParked(true);
    k->setSilence(150);                  // K5, short for the test
    again();
    QTRY_COMPARE_WITH_TIMEOUT(k->lastOff(), QString("silence"), 1000);
    again();                             // a sentence still coming is not cut by the silence
    fake->push(ev("vadStart", 7));
    QTest::qWait(400);
    QVERIFY(k->on());
    fake->push(ev("heard", 7, "jazz"));
    QCOMPARE(written.last(), QString("jazz"));
    QTRY_COMPARE_WITH_TIMEOUT(k->lastOff(), QString("silence"), 1000);
  }

  void herCoresDictationMode() {               // "dictated" and "dictation", as her dialogue gives them
    const auto dictated = [this](int seq, const QString &text, bool final) {
      fake->push(QJsonObject{{"dictated", QJsonObject{{"seq", seq}, {"text", text}, {"final", final}}}});
    };
    k->focus("station", "text");
    QVERIFY(k->press());
    dictated(4, "swiss", false);
    QCOMPARE(k->partial(), QString("swiss"));
    dictated(4, "swiss jazz", false);
    QCOMPARE(k->partial(), QString("swiss jazz"));
    dictated(4, "Swiss Jazz", true);
    QCOMPARE(written, QStringList{"Swiss Jazz"});
    QVERIFY(k->partial().isEmpty() && yours().isEmpty());
    dictated(5, "and", false);
    k->press();                                // off mid-sentence: its rest is nobody's
    QVERIFY(k->press());                       // on again before that sentence ended: still not the field's
    dictated(5, "and stop", true);
    QCOMPARE(written, QStringList{"Swiss Jazz"});
    k->press();
    QVERIFY(k->press());
    fake->push(QJsonObject{{"dictation", QJsonObject{{"on", false}, {"why", "call"}}}}); // her core turned it off
    QVERIFY(!k->on() && k->lastOff() == "call");
    QVERIFY(k->press());
    QCOMPARE(told().last(), QString("on"));    // and told again when pressed again
  }

  void aSentenceIsWhoeverItBeganFor() {        // K15, K1, K11
    k->focus("station", "text");
    fake->push(ev("vadStart", 1));             // begun to her
    QVERIFY(k->press());                       // the key pressed in the middle does not take it
    fake->push(ev("heard", 1, "play some jazz"));
    QCOMPARE(yours(), QStringList{"play some jazz"});
    QVERIFY(written.isEmpty());
    fake->push(ev("vadStart", 2));             // begun for the field
    fake->push(ev("interim", 2, "groove"));
    k->press();                                // off mid-sentence: the partial dropped, its rest never hers
    QVERIFY(k->partial().isEmpty());
    fake->push(ev("interim", 2, "groove salad and turn it off"));
    fake->push(ev("heard", 2, "groove salad and turn it off"));
    QVERIFY(written.isEmpty());
    QCOMPARE(yours(), QStringList{"play some jazz"});
    QVERIFY(k->press());
    hear(3, "over her voice", true);           // K11: a voice over hers while on: nobody's
    QVERIFY(written.isEmpty());
    QCOMPARE(yours(), QStringList{"play some jazz"});
  }
};

QTEST_MAIN(TstVoiceKey)
#include "tst_voicekey.moc"
