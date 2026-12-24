// IvxControl under Wayland (nopos): her ready line ends in nopos, and each applied carries "-" for x and y with her
// real size and visibility; off Wayland, numbers and no flag (tst_ivx: the real binary, offscreen). In process, her
// window offscreen, nopos given as the wayland platform gives it (a compositor is nina-car-tests' ivx-wayland.spec).
#include "ivxcontrol.h"
#include <QQuickWindow>
#include <QRegularExpression>
#include <QTest>
#include <cstdio>
#include <unistd.h>

class TstIvxNopos : public QObject {
  Q_OBJECT
  FILE *out_ = nullptr;
  int pipe_[2] = {-1, -1};

  QList<QByteArray> lines() { // everything she said so far
    std::fflush(out_);
    std::rewind(out_);
    QByteArray all;
    char b[512];
    for (size_t n; (n = std::fread(b, 1, sizeof b, out_)) > 0;) all.append(b, qsizetype(n));
    std::fseek(out_, 0, SEEK_END);
    QList<QByteArray> l = all.split('\n');
    if (!l.isEmpty() && l.last().isEmpty()) l.removeLast();
    return l;
  }

private slots:
  void init() {
    out_ = std::tmpfile();
    QVERIFY(out_);
    QVERIFY(::pipe(pipe_) == 0);
  }
  void cleanup() {
    std::fclose(out_);
    ::close(pipe_[0]);
    ::close(pipe_[1]);
  }

  void theWaylandPlatformIsNopos() {
    QVERIFY(IvxControl::nopos("wayland"));
    QVERIFY(IvxControl::nopos("wayland-egl"));
    QVERIFY(!IvxControl::nopos("offscreen"));
    QVERIFY(!IvxControl::nopos("xcb"));
    QVERIFY(!IvxControl::nopos("eglfs"));
  }

  // Contract 2's lines are hers only after the System UI said "speaks 2": before, an ask is refused and no state is
  // said (it would kill her for them); after, the state kept is said at once, each change once, and only the
  // contract's words.
  void contractTwoOnlyWhenTheSystemUiSpeaksIt() {
    QQuickWindow w;
    IvxControl c(&w, pipe_[0], out_, [] {}, true);
    int told = 0;
    connect(&c, &IvxControl::asksChanged, this, [&told] { ++told; });
    c.ready("ivx-nina");
    c.state("asleep");
    QVERIFY(!c.ask("small"));
    QVERIFY(!c.asks());
    QCOMPARE(lines(), QList<QByteArray>{"ivx.persona/1 ready ivx-nina nopos"}); // CONTROL: contract 1, nothing more
    c.state("hearing");
    c.line("speaks 2");
    QVERIFY(c.asks());
    QCOMPARE(told, 1);
    QCOMPARE(lines().last(), QByteArray("state hearing")); // the one kept, not the first
    c.line("speaks 2");
    c.state("hearing");
    QCOMPARE(lines().size(), 2); // said once
    c.state("singing");          // no word of the contract: not said, the state stays
    QCOMPARE(lines().size(), 2);
    c.state("speaking");
    QVERIFY(!c.ask("home"));     // the top bar's now (the owner, 24 December 2026): not said
    QVERIFY(!c.ask("settings"));
    QVERIFY(c.ask("small"));
    QVERIFY(!c.ask("hide"));
    QVERIFY(!c.ask("small now"));
    QCOMPARE(lines().mid(2), (QList<QByteArray>{"state speaking", "ask small"}));
    QCOMPARE(told, 1);
  }

  void noposSaysNoPosition_data() {
    QTest::addColumn<bool>("nopos");
    QTest::newRow("nopos") << true;
    QTest::newRow("CONTROL: positioned") << false;
  }
  void noposSaysNoPosition() {
    QFETCH(bool, nopos);
    QQuickWindow w;
    IvxControl c(&w, pipe_[0], out_, [] {}, nopos);
    c.ready("ivx-nina");
    c.line("place 1 910 64 370 336 1");
    QTRY_COMPARE(lines().size(), 2);
    c.line("place 2 0 0 0 0 0");
    c.line("place 3 0 0 640 200 1");
    QTRY_COMPARE(lines().size(), 4);
    const QList<QByteArray> l = lines();
    if (nopos) {
      QCOMPARE(l, (QList<QByteArray>{"ivx.persona/1 ready ivx-nina nopos", "applied 1 - - 370 336 1", "applied 2 - - 0 0 0",
                                     "applied 3 - - 640 200 1"}));
    } else {
      // off Wayland, her window's own position (a window in this process, not framed as nina-car's: numbers, the
      // place's exactly is tst_ivx's)
      QCOMPARE(l[0], QByteArray("ivx.persona/1 ready ivx-nina"));
      const QRegularExpression shown("^applied (1|3) -?\\d+ -?\\d+ (370 336|640 200) 1$");
      QVERIFY2(shown.match(QString::fromUtf8(l[1])).hasMatch(), l[1].constData());
      QCOMPARE(l[2], QByteArray("applied 2 0 0 0 0 0"));
      QVERIFY2(shown.match(QString::fromUtf8(l[3])).hasMatch(), l[3].constData());
    }
  }
};

QTEST_MAIN(TstIvxNopos)
#include "tst_ivxnopos.moc"
