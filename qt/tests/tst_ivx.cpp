// nina-car --ivx-control as the IVX System UI drives it (contract ivx.persona/1, ivx-hmi system-ui/PersonaComponent):
// the real binary, her panel faked from the fixtures, offscreen. Her ready line with her app id; a place shown is
// applied after a frame, at the region's place and size; minimized, applied at once; lines not the contract's
// ignored; stdin closed, she ends within 1 s.
#include <QElapsedTimer>
#include <QProcess>
#include <QTest>

class TestIvx : public QObject {
  Q_OBJECT
  QProcess her;

  QByteArray next(int ms = 5000) { // her next line on stdout
    QElapsedTimer t;
    t.start();
    while (!her.canReadLine() && t.elapsed() < ms) her.waitForReadyRead(50);
    return her.canReadLine() ? her.readLine().trimmed() : QByteArray();
  }
  void send(const QByteArray &line) { her.write(line + "\n"); }

private slots:
  void init() {
    her.setProgram(NINA_CAR);
    her.setArguments({"--ivx-control", "--fake", FIXTURES, "--talk"});
    her.setProcessChannelMode(QProcess::SeparateChannels);
    her.start();
    QVERIFY(her.waitForStarted());
  }
  void cleanup() {
    if (her.state() != QProcess::NotRunning) { her.kill(); her.waitForFinished(); }
  }

  void placedShownHiddenAndStopped() {
    QCOMPARE(next(), QByteArray("ivx.persona/1 ready ivx-nina"));
    send("place 1 910 64 370 336 1");
    QCOMPARE(next(), QByteArray("applied 1 910 64 370 336 1"));
    send("place 2 0 0 0 0 0"); // minimized
    QCOMPARE(next(), QByteArray("applied 2 0 0 0 0 0"));
    send("hello there"); // not the contract's: ignored
    send("place x 1 2 3 4 1");
    send("place " + QByteArray(280, '0') + "4 1 1 50 50 1"); // over 256 bytes: not the contract's
    QCOMPARE(next(500), QByteArray()); // none of them applied
    send("place 3 900 60 380 340 1"); // shown again, elsewhere
    QCOMPARE(next(), QByteArray("applied 3 900 60 380 340 1"));
    QCOMPARE(her.state(), QProcess::Running);
    QElapsedTimer t;
    t.start();
    her.closeWriteChannel(); // the System UI stops her
    QVERIFY(her.waitForFinished(1500));
    QVERIFY2(t.elapsed() < 1000, qPrintable(QString::number(t.elapsed())));
    QCOMPARE(her.exitStatus(), QProcess::NormalExit);
    QCOMPARE(her.exitCode(), 0);
  }

  // Contract 2 with the real program: nothing of it before the System UI says "speaks 2" (the case above); then her
  // state, one of the contract's words, and places go on as before.
  void speaksTwoThenHerState() {
    QCOMPARE(next(), QByteArray("ivx.persona/1 ready ivx-nina"));
    send("speaks 2");
    const QByteArray state = next();
    QVERIFY2((QList<QByteArray>{"state asleep", "state awake", "state hearing", "state speaking", "state away"}).contains(state),
             state.constData());
    send("speaks 2"); // again: said once
    send("place 1 910 0 370 400 1");
    QCOMPARE(next(), QByteArray("applied 1 910 0 370 400 1"));
  }

  void herAppId() {
    her.kill();
    her.waitForFinished();
    her.setArguments({"--ivx-control", "--app-id", "nina-test", "--fake", FIXTURES});
    her.start();
    QCOMPARE(next(), QByteArray("ivx.persona/1 ready nina-test"));
    send("place 1 0 0 370 336 1");
    QCOMPARE(next(), QByteArray("applied 1 0 0 370 336 1"));
  }
};

QTEST_GUILESS_MAIN(TestIvx)
#include "tst_ivx.moc"
