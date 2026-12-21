// tst_port: the port's reading (int64 numbers again, in one place, from the proto's own fields), the proto copy and
// the fixtures equal to fsttm-live's, and every element of the proto's catalog drawn by a component of its own.
#include "port.h"
#include <QFile>
#include <QJsonArray>
#include <QJsonDocument>
#include <QRegularExpression>
#include <QSet>
#include <QtTest>

static QByteArray read(const QString &path) {
  QFile f(path);
  return f.open(QIODevice::ReadOnly) ? f.readAll() : QByteArray();
}
static QJsonObject fixture(const QString &name) { return QJsonDocument::fromJson(read(QString(FIXTURES) + "/" + name)).object(); }

class TstPort : public QObject {
  Q_OBJECT
private slots:
  void int64AreNumbers() {
    const QJsonObject s = Port::normal(fixture("ascreen.protojson.json"));
    const QJsonObject music = s.value("guests").toArray().at(0).toObject();
    QCOMPARE(music.value("at").type(), QJsonValue::Double);
    QCOMPARE(qint64(music.value("at").toDouble()), Q_INT64_C(1797839408001));
    const QJsonObject timers = s.value("guests").toArray().at(1).toObject();
    QCOMPARE(qint64(timers.value("end").toDouble()), Q_INT64_C(1797839700000));
    // a string that is a number, in a field that is not an int64 (an Arg's value): a string still
    const QJsonObject weather = s.value("guests").toArray().at(2).toObject();
    QCOMPARE(weather.value("args").toArray().at(1).toObject().value("value"), QJsonValue("3"));
    QCOMPARE(s.value("stg").toObject().value("o").toArray().at(0).toObject().value("value"), QJsonValue("Cats"));
  }
  void eventsNormal() { // the stream's screen event: rev, epoch, at numbers
    const QJsonArray evs = fixture("events.protojson.json").value("events").toArray();
    bool seen = false;
    for (const auto &e : evs) {
      const QJsonObject n = Port::normal(e.toObject());
      if (!n.contains("screen")) continue;
      seen = true;
      const QJsonObject sc = n.value("screen").toObject();
      QCOMPARE(qint64(sc.value("rev").toDouble()), Q_INT64_C(3));
      QCOMPARE(qint64(sc.value("epoch").toDouble()), Q_INT64_C(1797839400000));
      QCOMPARE(sc.value("at").type(), QJsonValue::Double);
    }
    QVERIFY(seen);
  }
  // a field name an int64 in one message and a string in another would be read wrong by name: none is (a message
  // field of the same name, an object, is not read)
  void noNameTwoTypes() {
    const QString proto = QString::fromUtf8(read(NINA_PROTO));
    QVERIFY(!proto.isEmpty());
    static const QRegularExpression field(R"(^\s*(?:optional\s+|repeated\s+)?([A-Za-z0-9_.]+)\s+([a-z_]+)\s*=\s*\d+)",
                                          QRegularExpression::MultilineOption);
    QHash<QString, QSet<QString>> kinds;
    for (auto it = field.globalMatch(proto); it.hasNext();) {
      const auto m = it.next();
      if (m.captured(1) == "rpc" || m.captured(1) == "option") continue;
      const QString ty = m.captured(1);
      if (ty.endsWith("int64") || ty.endsWith("fixed64")) kinds[m.captured(2)].insert("int64");
      else if (ty == "string" || ty == "bytes") kinds[m.captured(2)].insert("string");
    }
    QVERIFY(kinds.size() > 30);
    for (auto it = kinds.begin(); it != kinds.end(); ++it)
      QVERIFY2(it.value().size() == 1, qPrintable("an int64 and a string: " + it.key()));
    for (const char *n : {"rev", "epoch", "at", "end", "turn"}) QVERIFY2(Port::isInt64(n), n);
    for (const char *n : {"value", "title", "key", "openGuest", "max_length"}) QVERIFY2(!Port::isInt64(n), n);
  }
  // each element of the proto's catalog (Element's oneof) has its component, and Element.qml knows it
  void everyElementDrawn() {
    const QString proto = QString::fromUtf8(read(NINA_PROTO));
    const int a = proto.indexOf("message Element {"), b = proto.indexOf("\n}", a);
    QVERIFY(a > 0 && b > a);
    static const QRegularExpression one(R"(^\s+([A-Z][A-Za-z]*)\s+([a-z_]+)\s*=\s*\d+;)", QRegularExpression::MultilineOption);
    const QString el = QString::fromUtf8(read(QString(NINA_PROTO).replace("proto/panel.proto", "qml/Element.qml")));
    int n = 0;
    for (auto it = one.globalMatch(proto.mid(a, b - a)); it.hasNext(); ++n) {
      const QString kind = it.next().captured(2);
      QVERIFY2(el.contains("\"" + kind + "\""), qPrintable("Element.qml lacks " + kind));
      const QString file = QString(NINA_PROTO).replace("proto/panel.proto", "qml/E" + kind.left(1).toUpper() + kind.mid(1) + ".qml");
      QVERIFY2(QFile::exists(file), qPrintable("no component for " + kind));
    }
    QCOMPARE(n, 16);
  }
  // the copies are fsttm-live's (FSTTM_LIVE_DIR: a checkout of its panel/grpc; none given: skipped)
  void copiesAreFsttmLives() {
    const QString d = QString(FSTTM_LIVE_DIR);
    if (d.isEmpty()) QSKIP("FSTTM_LIVE_DIR not given");
    QCOMPARE(read(NINA_PROTO), read(d + "/api/panel/v1/panel.proto"));
    for (const char *f : {"host-card", "ascreen", "state", "events"})
      QCOMPARE(read(QString(FIXTURES) + "/" + f + ".protojson.json"), read(d + "/api/panel/v1/testdata/" + f + ".protojson.json"));
  }
};

QTEST_GUILESS_MAIN(TstPort)
#include "tst_port.moc"
