// tst_profiles: her profiles (nina-live docs/design/qt-view.md step 7b): a new one's folder (0700, profile.json) and its
// GNOME launcher ("Nina — new", then her account's name; Exec --profile ID --core, StartupWMClass nina-<id>); its
// folder prepared by the command given (CMD prepare DIR), a failed one told and taken away; its socket stable; a second
// window of a profile attached to the core answering on it, told when that core stops.
#include "core.h"
#include "profiles.h"
#include <QDir>
#include <QFile>
#include <QFileInfo>
#include <QJsonDocument>
#include <QJsonObject>
#include <QLocalServer>
#include <QSignalSpy>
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
    QCOMPARE(Profiles::dir(id), home_.filePath("data") + "/nina-qt/profiles/" + id);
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

  // a second window of a profile: her core answers on its socket, attached; that core gone, told
  void aSecondWindowAttaches() {
    const QString sock = Profiles::socketFor("abcd1234");
    QLocalServer live;
    QVERIFY(live.listen(sock));
    QVERIFY(Core::live(sock));
    Core c;
    QSignalSpy ready(&c, &Core::ready), failed(&c, &Core::failed);
    c.attach(sock);
    QVERIFY(ready.wait(1000));
    QCOMPARE(ready.at(0).at(0).toString(), "unix://" + sock);
    QVERIFY(!c.owner());
    live.close();
    QVERIFY(failed.wait(5000));
    QVERIFY(failed.at(0).at(0).toString().startsWith("her core stopped"));
    QVERIFY(!Core::live(sock));
  }
};

QTEST_GUILESS_MAIN(TstProfiles)
#include "tst_profiles.moc"
