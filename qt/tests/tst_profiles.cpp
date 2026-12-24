// tst_profiles: her profiles (nina-live docs/design/qt-view.md step 7b): a new one's folder (0700, profile.json) and its
// GNOME launcher ("Nina — new", then her account's name; Exec --profile ID --core, StartupWMClass nina-<id>); its
// folder prepared by the command given (CMD prepare DIR), a failed one told and taken away; its socket stable; one
// window per profile (a second launch raises the first); one profile hearing (the front file).
#include "core.h"
#include "instance.h"
#include "profiles.h"
#include <QThread>
#include <QDir>
#include <QFile>
#include <QFileInfo>
#include <QJsonDocument>
#include <QJsonObject>
#include <QLocalServer>
#include <QSignalSpy>
#include <QTcpServer>
#include <QTcpSocket>
#include <QTemporaryDir>
#include <QtTest>

class TstProfiles : public QObject {
  Q_OBJECT
  QTemporaryDir home_;
  static QString read(const QString &p) { QFile f(p); return f.open(QIODevice::ReadOnly) ? QString::fromUtf8(f.readAll()) : QString(); }
  QString script(const QString &name, const QString &body) {
    const QString p = home_.filePath(name);
    QFile f(p);
    if (!f.open(QIODevice::WriteOnly)) return {};
    f.write(("#!/bin/sh\n" + body).toUtf8());
    f.close();
    f.setPermissions(QFileDevice::ReadOwner | QFileDevice::WriteOwner | QFileDevice::ExeOwner);
    return p;
  }

private slots:
  void initTestCase() {
    qputenv("XDG_DATA_HOME", home_.filePath("data").toUtf8());
    qputenv("XDG_CONFIG_HOME", home_.filePath("config").toUtf8());
    qputenv("XDG_RUNTIME_DIR", home_.filePath("run").toUtf8());
    QDir().mkpath(home_.filePath("run"));
  }

  void aNewProfileAndItsLauncher() {
    Profiles ps("/opt/nina/nina-qt", "/opt/nina/nina-local", "");
    QCOMPARE(ps.list().size(), 0);
    QSignalSpy chosen(&ps, &Profiles::chosen);
    ps.add();
    QCOMPARE(chosen.size(), 1);
    const QString id = chosen.at(0).at(0).toString();
    QVERIFY(chosen.at(0).at(1).toBool()); // fresh: her setup opened
    QVERIFY(Profiles::validId(id));
    QCOMPARE(Profiles::dir(id), home_.filePath("config") + "/nina-qt/profiles/" + id);
    QCOMPARE(QFileInfo(Profiles::dir(id)).permissions() & (QFileDevice::ReadGroup | QFileDevice::ReadOther), QFileDevice::Permissions{});
    QCOMPARE(QJsonDocument::fromJson(read(Profiles::dir(id) + "/profile.json").toUtf8()).object().value("id").toString(), id);
    const QString l = read(home_.filePath("data") + "/applications/nina-" + id + ".desktop");
    QVERIFY2(l.contains("\nName=Nina — new\n"), qPrintable(l));
    QVERIFY2(l.contains("\nExec=\"/opt/nina/nina-qt\" --profile " + id + " --core \"/opt/nina/nina-local\"\n"), qPrintable(l));
    QVERIFY2(l.contains("\nStartupWMClass=nina-" + id + "\n"), qPrintable(l));
    QCOMPARE(ps.list().size(), 1);
    QCOMPARE(ps.list().at(0).toMap().value("title").toString(), QString("Nina — new"));

    QSignalSpy changed(&ps, &Profiles::changed);
    QVERIFY(ps.setAccount(id, "ana@example.com"));
    QVERIFY(!ps.setAccount(id, "ana@example.com")); // the same: nothing written
    QVERIFY(!ps.setAccount(id, ""));                // none told (her setup not done): kept
    QCOMPARE(changed.size(), 1);
    QVERIFY(read(Profiles::launcherPath(id)).contains("\nName=Nina — ana@example.com\n"));
    QCOMPARE(ps.list().at(0).toMap().value("title").toString(), QString("Nina — ana@example.com"));
    QCOMPARE(Profiles::socketFor(id), home_.filePath("run") + "/nina-qt/" + id + ".sock"); // stable: one core per profile
  }

  void aProfilePreparedByTheCommand() {
    Profiles ps("/opt/nina/nina-qt", "", script("prep.sh", "[ \"$1\" = prepare ] || exit 9; echo made > \"$2/nina.yaml\"\n"));
    QSignalSpy chosen(&ps, &Profiles::chosen);
    ps.add();
    QVERIFY(!ps.busy().isEmpty());
    QVERIFY(chosen.wait(5000));
    const QString id = chosen.at(0).at(0).toString();
    QCOMPARE(read(Profiles::dir(id) + "/nina.yaml"), QString("made\n"));
    QVERIFY(ps.busy().isEmpty());
  }

  void aProfileNotPreparedIsTold() {
    Profiles ps("/opt/nina/nina-qt", "", script("bad.sh", "echo 'no catalog image' >&2; exit 1\n"));
    const int before = ps.list().size();
    QSignalSpy changed(&ps, &Profiles::changed), chosen(&ps, &Profiles::chosen);
    ps.add();
    QTRY_VERIFY_WITH_TIMEOUT(!ps.fault().isEmpty(), 5000);
    QVERIFY2(ps.fault().contains("could not be prepared (1)") && ps.fault().contains("no catalog image"), qPrintable(ps.fault()));
    QCOMPARE(chosen.size(), 0);
    QCOMPARE(ps.list().size(), before); // its folder taken away
  }

  // one window per profile: a second launch finds it, tells it to raise (its activation token), and ends
  void aSecondLaunchRaisesTheFirst() {
    QVERIFY(!Instance::tell("abcd1234", "tok")); // none open: this launch opens it
    Instance first("abcd1234");
    QVERIFY(first.listen());
    QCOMPARE(QFileInfo(Instance::path("abcd1234")).permissions() & (QFileDevice::ReadGroup | QFileDevice::ReadOther), QFileDevice::Permissions{});
    Instance again("abcd1234");
    QVERIFY(!again.listen()); // the first answers: not a second window
    QSignalSpy raised(&first, &Instance::raise);
    bool told = false;
    QThread *t = QThread::create([&] { told = Instance::tell("abcd1234", "gnome-token-1"); });
    t->start();
    QVERIFY(raised.wait(3000));
    t->wait();
    delete t;
    QVERIFY(told);
    QCOMPARE(raised.at(0).at(0).toString(), QString("gnome-token-1"));
  }
  void aStaleInstanceIsTakenOver() {
    {
      QLocalServer gone; // a window killed: its socket left behind
      gone.setSocketOptions(QLocalServer::UserAccessOption);
      QVERIFY(gone.listen(Instance::path("dead0000")));
      // destroyed without removeServer: QLocalServer removes it, so leave a plain file to be sure
    }
    QFile f(Instance::path("dead0000")); QVERIFY(f.open(QIODevice::WriteOnly)); f.close();
    QVERIFY(!Instance::tell("dead0000", ""));
    Instance i("dead0000");
    QVERIFY(i.listen());
  }
  // one profile hears: the one whose window was activated last; the other aside; the front file left as it is
  void theProfileInFrontHears() {
    const QString file = home_.filePath("run/nina-qt/front-test");
    Front a("aaaa1111", file), b("bbbb2222", file);
    QSignalSpy aSide(&a, &Front::asideChanged), bSide(&b, &Front::asideChanged);
    QTRY_COMPARE(aSide.size(), 1); // told at the start: no front yet, hers
    QCOMPARE(aSide.at(0).at(0).toBool(), false);
    a.take();
    QCOMPARE(a.front(), QString("aaaa1111"));
    QTRY_VERIFY(b.aside());
    QVERIFY(!a.aside());
    b.take();
    QTRY_VERIFY(a.aside());
    QVERIFY(!b.aside());
    a.take();
    QTRY_VERIFY(b.aside() && !a.aside());
    const QString was = a.front();
    { Front c("cccc3333", file); QTRY_VERIFY(c.aside()); } // a window opened and closed without being activated
    QCOMPARE(a.front(), was);                                // the file as it was
  }
  // shared (another Nina on this machine, --house; the user 2026-12-21: "window in front gets it"): the window in front
  // hears; given up (behind, closed), no profile hears. CONTROL: a window not in front gives nothing up
  void sharedTheWindowInFrontHearsAndGivesItUp() {
    const QString file = home_.filePath("run/nina-qt/front-shared");
    Front a("aaaa1111", file), b("bbbb2222", file);
    a.setShared(true); b.setShared(true);
    QTRY_VERIFY(a.aside() && b.aside()); // no window in front yet: the house's hears
    QSignalSpy aIn(&a, &Front::inFrontChanged), aGone(&a, &Front::released);
    a.take();
    QTRY_VERIFY(!a.aside() && a.inFront());
    QTRY_VERIFY(b.aside());
    QCOMPARE(aIn.size(), 1);
    b.release(); // CONTROL: B not in front: nothing given up
    QCOMPARE(a.front(), QString("aaaa1111"));
    a.release(); // A behind
    QCOMPARE(aGone.size(), 1);
    QCOMPARE(a.front(), QString());
    QTRY_VERIFY(a.aside() && !a.inFront() && b.aside());
    b.take();
    QTRY_VERIFY(!b.aside() && a.aside());
  }
  // House::hears: her panel answering with her microphone on; off, or her panel gone: not (the profile then hears
  // behind, too). CONTROL: on again, she hears again
  void theHouseHearsOnlyWithHerMicOn() {
    QTcpServer srv;
    QVERIFY(srv.listen(QHostAddress::LocalHost));
    bool mic = true;
    connect(&srv, &QTcpServer::newConnection, this, [&] {
      while (QTcpSocket *c = srv.nextPendingConnection()) {
        connect(c, &QTcpSocket::readyRead, c, [&mic, c] {
          if (!c->readAll().startsWith("GET /api/state ")) return;
          const QByteArray b = QByteArray(R"({"status":{},"prefs":{"mic":)") + (mic ? "true" : "false") + "}}";
          c->write("HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nConnection: close\r\nContent-Length: "
                   + QByteArray::number(b.size()) + "\r\n\r\n" + b);
          c->disconnectFromHost();
        });
      }
    });
    const quint16 port = srv.serverPort();
    House h(QUrl(QString("http://127.0.0.1:%1").arg(port)));
    QSignalSpy hears(&h, &House::hearsChanged);
    h.watch(100);
    QTRY_VERIFY(h.hears());
    mic = false;
    QTRY_VERIFY(!h.hears());
    mic = true;
    QTRY_VERIFY(h.hears()); // CONTROL
    srv.close(); // her panel gone
    QTRY_VERIFY(!h.hears());
    QCOMPARE(hears.size(), 4);
  }
  // House: told "aside for:20s" when a window of this app comes in front and again while it stays; "off" when the front
  // goes to no one; nothing when this window goes behind another of hers (that one tells it)
  void theHouseIsToldAside() {
    QTcpServer srv;
    QVERIFY(srv.listen(QHostAddress::LocalHost));
    QStringList bodies;
    connect(&srv, &QTcpServer::newConnection, this, [&] {
      while (QTcpSocket *c = srv.nextPendingConnection()) {
        connect(c, &QTcpSocket::readyRead, c, [&bodies, c] {
          const QByteArray all = c->property("buf").toByteArray() + c->readAll();
          c->setProperty("buf", all);
          const int h = all.indexOf("\r\n\r\n");
          if (h < 0) return;
          const QByteArray head = all.left(h).toLower();
          const int at = head.indexOf("content-length:");
          const int len = at < 0 ? 0 : head.mid(at + 15, head.indexOf("\r\n", at) - at - 15).trimmed().toInt();
          if (all.size() < h + 4 + len) return;
          QVERIFY(all.startsWith("POST /api/do "));
          bodies << QString::fromUtf8(all.mid(h + 4, len));
          c->write("HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: 2\r\nConnection: close\r\n\r\n{}");
          c->disconnectFromHost();
        });
      }
    });
    House h(QUrl(QString("http://127.0.0.1:%1").arg(srv.serverPort())));
    QSignalSpy answers(&h, &House::answered);
    h.inFront(true);
    QTRY_COMPARE(bodies.size(), 1);
    QCOMPARE(bodies.at(0), QString(R"({"action":"aside","arg":"for:20s"})"));
    QTRY_VERIFY_WITH_TIMEOUT(bodies.size() >= 2, 10000); // renewed while in front (every 8 s)
    QCOMPARE(bodies.at(1), bodies.at(0));
    h.inFront(false); // behind another window of hers: no renewal, no off
    const int n = bodies.size();
    QTest::qWait(300);
    QCOMPARE(bodies.size(), n);
    h.free();
    QTRY_COMPARE(bodies.size(), n + 1);
    QCOMPARE(bodies.last(), QString(R"({"action":"aside","arg":"off"})"));
    QTRY_VERIFY(answers.size() == bodies.size() && answers.last().at(1).toBool());
  }
};

QTEST_GUILESS_MAIN(TstProfiles)
#include "tst_profiles.moc"
