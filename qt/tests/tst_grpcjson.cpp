// tst_grpcjson: the gRPC port's JSON is exactly protojson of panel.v1 (json_name keys, keyed lists, a oneof's one key):
// fsttm-live's fixtures (made by its own projection) read into the typed messages QtProtobuf made, and written back,
// give the same JSON (fields at their defaults aside: protojson leaves them out)
#include "core.h"
#include <QFileInfo>
#include <QSignalSpy>
#include <QTemporaryDir>
#include "grpcport.h"
#include <QFile>
#include <QJsonArray>
#include <QJsonDocument>
#include <QtTest>

using namespace fsttm::panel::v1;

static QJsonObject fixture(const QString &name) {
  QFile f(QString(FIXTURES) + "/" + name);
  return f.open(QIODevice::ReadOnly) ? QJsonDocument::fromJson(f.readAll()).object() : QJsonObject{};
}

// bare: a value without its default fields (false, 0, "", [], {}), int64 strings as numbers: what both forms mean
static QJsonValue bare(const QJsonValue &v) {
  if (v.isObject()) {
    QJsonObject o;
    const QJsonObject in = Port::normal(v.toObject());
    for (auto it = in.begin(); it != in.end(); ++it) {
      const QJsonValue b = bare(it.value());
      if (b.isBool() && !b.toBool()) continue;
      if (b.isDouble() && b.toDouble() == 0) continue;
      if (b.isString() && b.toString().isEmpty()) continue;
      if (b.isArray() && b.toArray().isEmpty()) continue;
      if (b.isObject() && b.toObject().isEmpty() && it.key() != "empty" && it.key() != "stg") continue;
      o.insert(it.key(), b);
    }
    return o;
  }
  if (v.isArray()) {
    QJsonArray a;
    for (const auto &x : v.toArray()) a.append(bare(x));
    return a;
  }
  return v;
}

template <typename M> static void roundTrip(const QJsonObject &in) {
  M m;
  QVERIFY2(GrpcPort::typed(in, &m), "protojson not read into its typed message");
  const QJsonObject out = GrpcPort::json(m);
  if (bare(out) != bare(in))
    QFAIL(qPrintable("not the same:\n" + QJsonDocument(bare(in).toObject()).toJson() + "\n---\n" +
                     QJsonDocument(bare(out).toObject()).toJson()));
}

class TstGrpcJson : public QObject {
  Q_OBJECT
  static QString script(QTemporaryDir &d, const QString &name, const QString &body) {
    const QString p = d.filePath(name);
    QFile f(p);
    if (!f.open(QIODevice::WriteOnly)) return {};
    f.write(("#!/bin/sh\n" + body).toUtf8());
    f.close();
    f.setPermissions(QFileDevice::ReadOwner | QFileDevice::WriteOwner | QFileDevice::ExeOwner);
    return p;
  }

private slots:
  void card() { roundTrip<Event>(fixture("host-card.protojson.json")); } // its ui_card event
  void screen() { roundTrip<Screen>(fixture("ascreen.protojson.json")); }
  void state() { roundTrip<State>(fixture("state.protojson.json")); }
  void events() { roundTrip<Events>(fixture("events.protojson.json")); }
  void anEventsOneKey() {
    const QJsonArray evs = fixture("events.protojson.json").value("events").toArray();
    QVERIFY(!evs.isEmpty());
    for (const auto &e : evs) {
      Event m;
      QVERIFY(GrpcPort::typed(e.toObject(), &m));
      QCOMPARE(GrpcPort::json(m).keys(), e.toObject().keys());
    }
  }
  // her gRPC address as QtGrpc's channel takes it
  void addresses() {
    QCOMPARE(GrpcPort::url("127.0.0.1:8771"), QUrl("http://127.0.0.1:8771"));
    QCOMPARE(GrpcPort::url("unix:/run/user/1000/nina-qt/1-a.sock"), QUrl("unix:///run/user/1000/nina-qt/1-a.sock"));
    QCOMPARE(GrpcPort::url("unix:///run/user/1000/nina-qt/1-a.sock"), QUrl("unix:///run/user/1000/nina-qt/1-a.sock"));
    QCOMPARE(GrpcPort::url("unix-abstract:nina"), QUrl("unix-abstract:nina"));
    QCOMPARE(GrpcPort::url("http://10.0.2.2:8771"), QUrl("http://10.0.2.2:8771"));
  }
  // her core started by the app: a socket of its own each time, in a folder only she and the app read
  void aSocketOfItsOwn() {
    QTemporaryDir d;
    const QString dir = d.filePath("nina-qt"), a = Core::socketPath(dir), b = Core::socketPath(dir);
    QVERIFY(a != b);
    QVERIFY(a.startsWith(dir + "/" + QString::number(QCoreApplication::applicationPid()) + "-"));
    QCOMPARE(QFileInfo(dir).permissions() & (QFileDevice::ReadGroup | QFileDevice::ReadOther | QFileDevice::WriteOther), QFileDevice::Permissions{});
  }
  // a stand-in for her core: told -config, -web 127.0.0.1:0 and -grpc unix:SOCK; opens "her socket" (a file there), and
  // stops on SIGTERM; the app connects when it is there, and stops her with it
  void herCoreStartsAndStops() {
    QTemporaryDir d;
    qputenv("XDG_RUNTIME_DIR", d.path().toUtf8());
    const QString bin = script(d, "core.sh",
        "[ \"$1 $3 $4 $5\" = \"-config -web 127.0.0.1:0 -grpc\" ] || { echo \"args: $*\" >&2; exit 9; }\n"
        "s=${6#unix:}; trap 'rm -f \"$s\"; exit 0' TERM; : > \"$s\"; while :; do sleep 0.1; done\n");
    Core c;
    QSignalSpy ready(&c, &Core::ready), failed(&c, &Core::failed);
    QVERIFY(c.start(bin, "her.yaml"));
    QVERIFY(ready.wait(5000));
    QCOMPARE(ready.at(0).at(0).toString(), "unix://" + c.socket());
    QVERIFY(c.socket().startsWith(d.path() + "/nina-qt/"));
    QVERIFY(QFileInfo::exists(c.socket()));
    c.stop();
    QVERIFY(!QFileInfo::exists(c.socket())); // she was told to stop (SIGTERM) and waited for
    QCOMPARE(failed.size(), 0);              // the app's stop: not a failure
  }
  // the car's core (nina-car-core, by its name): her panel on gRPC alone, no web; her pages at a door of their own
  // beside her socket; the car core's own arguments after them (-rules DIR)
  void theCarsCoreHasNoWebAndADoorForHerPages() {
    QTemporaryDir d;
    qputenv("XDG_RUNTIME_DIR", d.path().toUtf8());
    QVERIFY(Core::isCar("/usr/bin/nina-car-core") && !Core::isCar("/usr/bin/nina-local") && !Core::isCar("nina"));
    const QString bin = script(d, "nina-car-core",
        "[ \"$1 $3 $5 $7 $8\" = \"-home -grpc -pages -rules /her/rules\" ] || { echo \"args: $*\" >&2; exit 9; }\n"
        "case \"$*\" in *-web*) echo web >&2; exit 8;; esac\n"
        "echo \"${6#unix:}\" > \"$2/door\"; s=${4#unix:}; trap 'rm -f \"$s\"; exit 0' TERM; : > \"$s\"; while :; do sleep 0.1; done\n");
    Core c;
    QSignalSpy ready(&c, &Core::ready), failed(&c, &Core::failed);
    c.setExtra({"-rules", "/her/rules"});
    QVERIFY(c.startHome(bin, d.path()));
    QVERIFY2(ready.wait(5000), failed.isEmpty() ? "" : qPrintable(failed.at(0).at(0).toString()));
    QVERIFY(c.pagesSocket().startsWith(d.path() + "/nina-qt/") && c.pagesSocket().endsWith("-pages.sock"));
    QFile door(d.filePath("door"));
    QVERIFY(door.open(QIODevice::ReadOnly));
    QCOMPARE(QString::fromUtf8(door.readAll()).trimmed(), c.pagesSocket());
    c.stop();
  }
  // her core stopping before her socket: her last words told, not a panel that waits
  void herCoreFailingIsTold() {
    QTemporaryDir d;
    qputenv("XDG_RUNTIME_DIR", d.path().toUtf8());
    Core c;
    QSignalSpy failed(&c, &Core::failed);
    QVERIFY(c.start(script(d, "bad.sh", "echo 'config: no such file' >&2; exit 3\n"), "none.yaml"));
    QVERIFY(failed.wait(5000));
    const QString w = failed.at(0).at(0).toString();
    QVERIFY2(w.contains("could not start: exited (3)") && w.contains("config: no such file"), qPrintable(w));
  }
  void aWriteTyped() { // the view's writes: rev as a number, put and drop
    ScreenWrite w;
    QVERIFY(GrpcPort::typed(QJsonObject{{"rev", 7}, {"from", "qt-x"}, {"openGuest", ""}, {"drop", QJsonArray{"music"}}}, &w));
    QCOMPARE(w.rev(), Q_INT64_C(7));
    QVERIFY(w.hasOpenGuest());
    QCOMPARE(w.openGuest(), QString());
    QCOMPARE(w.drop(), QStringList({"music"}));
  }
};

QTEST_GUILESS_MAIN(TstGrpcJson)
#include "tst_grpcjson.moc"
