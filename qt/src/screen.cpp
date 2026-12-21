#include "screen.h"

static qint64 num(const QJsonValue &v) { return qint64(v.toDouble()); }

Screen::Screen(Port *port, const QString &id, QObject *parent) : QObject(parent), port_(port), id_(id) {}

void Screen::follow(const QJsonObject &rec) {
  if (!rec.contains("rev") && !rec.contains("epoch")) return;
  const double epoch = rec.value("epoch").toDouble();
  const bool first = epoch_ < 0;
  if (epoch != epoch_) { epoch_ = epoch; rev_ = 0; } // her panel started again: its revisions anew
  const qint64 r = num(rec.value("rev"));
  if (r <= rev_ && !first) return;
  rev_ = r;
  if (rec.value("from").toString() == id_) return; // this view's own write, told back
  if (writing_) { held_ = rec; return; }           // a write of its own still out: held
  show(rec);
}

void Screen::show(const QJsonObject &rec) {
  QJsonObject s;
  for (const char *k : {"guests", "openGuest", "stg"})
    if (rec.contains(k)) s.insert(k, rec.value(k));
  shown_ = s;
  emit changed();
}

void Screen::answered(qint64 r) {
  if (--writing_ > 0) return;
  const QJsonObject h = held_;
  held_ = {};
  if (!h.isEmpty() && num(h.value("rev")) > r) show(h);
}

// applied: what her panel does with a write: the fields set replace the record's; put sets guests by key, drop takes
// them away (an open one closed with it); open_guest taken only while the open card is open_was; an empty open guest
// or a stage with no "what": none
QJsonObject Screen::applied(QJsonObject rec, const QJsonObject &w) {
  if (w.contains("guests") && !w.value("guests").toArray().isEmpty()) rec.insert("guests", w.value("guests"));
  QJsonArray gs = rec.value("guests").toArray();
  auto find = [&gs](const QString &key) {
    for (int i = 0; i < gs.size(); ++i)
      if (gs.at(i).toObject().value("key").toString() == key) return i;
    return -1;
  };
  for (const auto &p : w.value("put").toArray()) {
    const int i = find(p.toObject().value("key").toString());
    if (i < 0) gs.append(p); else gs.replace(i, p);
  }
  for (const auto &d : w.value("drop").toArray()) {
    const int i = find(d.toString());
    if (i >= 0) gs.removeAt(i);
    if (rec.value("openGuest").toString() == d.toString()) rec.remove("openGuest");
  }
  if (gs.isEmpty()) rec.remove("guests"); else rec.insert("guests", gs);
  const bool takes = !w.contains("openWas") || w.value("openWas").toString() == rec.value("openGuest").toString();
  if (w.contains("openGuest") && takes) {
    if (w.value("openGuest").toString().isEmpty()) rec.remove("openGuest");
    else rec.insert("openGuest", w.value("openGuest"));
  }
  if (w.contains("stg")) {
    if (w.value("stg").toObject().value("what").toString().isEmpty()) rec.remove("stg");
    else rec.insert("stg", w.value("stg"));
  }
  return rec;
}

void Screen::write(const QJsonObject &fields) {
  shown_ = applied(shown_, fields);
  emit changed();
  QJsonObject w = fields;
  w.insert("from", id_);
  ++writing_;
  port_->setScreen(w, [this](const QJsonObject &ans, const QString &err) {
    if (!err.isEmpty()) { answered(0); emit refused(err); return; }
    if (!ans.value("error").toString().isEmpty()) { // refused: the record as it is now
      const QJsonObject now = ans.value("screen").toObject();
      epoch_ = now.value("epoch").toDouble();
      rev_ = num(now.value("rev"));
      held_ = {};
      --writing_;
      show(now);
      emit refused(ans.value("error").toString());
      return;
    }
    const qint64 r = num(ans.value("rev"));
    rev_ = qMax(rev_, r);
    answered(r);
  });
}

void Screen::open(const QString &key) {
  const QString was = openGuest();
  if (was == key) { dock(); return; }
  QJsonObject stg = shown_.value("stg").toObject();
  if (key == "stage") { // the stage over her face: no other card open
    if (stg.isEmpty()) return;
    stg.insert("min", false);
    QJsonObject f{{"stg", stg}};
    if (!was.isEmpty()) { f.insert("openGuest", ""); f.insert("openWas", was); }
    write(f);
    return;
  }
  bool here = false;
  for (const auto &g : shown_.value("guests").toArray()) here |= g.toObject().value("key").toString() == key;
  if (!here) return;
  QJsonObject f{{"openGuest", key}, {"openWas", was}};
  if (!stg.isEmpty() && !stg.value("min").toBool()) { stg.insert("min", true); f.insert("stg", stg); } // one card at a time
  write(f);
}

void Screen::dock() {
  const QString key = openGuest();
  if (!key.isEmpty()) write({{"openGuest", ""}, {"openWas", key}});
}

void Screen::close(const QString &key) { write({{"drop", QJsonArray{key}}}); }

void Screen::stageDock() {
  QJsonObject stg = shown_.value("stg").toObject();
  if (stg.isEmpty() || stg.value("min").toBool()) return;
  stg.insert("min", true);
  write({{"stg", stg}});
}

void Screen::stageClose() {
  if (!shown_.value("stg").toObject().isEmpty()) write({{"stg", QJsonObject{}}});
}
