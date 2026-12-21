// tst_grpcjson: the gRPC port's JSON is exactly protojson of panel.v1 (json_name keys, keyed lists, a oneof's one key):
// fsttm-live's fixtures (made by its own projection) read into the typed messages QtProtobuf made, and written back,
// give the same JSON (fields at their defaults aside: protojson leaves them out)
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
