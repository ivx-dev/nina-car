#include "fakeport.h"
#include <QDateTime>
#include <QJsonDocument>

FakePort::FakePort(QObject *parent) : Port(parent) {
  screen_ = QJsonObject{{"rev", 0}, {"epoch", 1797800000000.0}};
}

void FakePort::answer(std::function<void()> f) {
  if (holding_) held_.append(std::move(f));
  else f();
}

void FakePort::release(int i) {
  if (i < 0 || i >= held_.size()) return;
  const auto f = held_.takeAt(i);
  f();
}

void FakePort::hold(bool on) {
  holding_ = on;
  if (on) return;
  const auto h = held_;
  held_.clear();
  for (const auto &f : h) f();
}

void FakePort::start() {
  emit link(true);
  QJsonObject s = state_;
  QJsonObject facts = s.value("facts").toObject();
  facts.insert("screen", screen_);
  s.insert("facts", facts);
  emit state(normal(s));
  if (hasConversation_) {
    QJsonArray c;
    for (const auto &e : conversation_) c.append(normal(e.toObject()));
    emit conversation(c);
  }
}

void FakePort::up() { start(); }

void FakePort::restart(qint64 epoch) { screen_ = QJsonObject{{"rev", 0}, {"epoch", double(epoch)}}; }

// write: the fields set replace the record's; a rev named that is not the last: refused with the record as it is
QJsonObject FakePort::write(const QJsonObject &w, bool tell) {
  if (w.contains("rev") && qint64(w.value("rev").toDouble()) != qint64(screen_.value("rev").toDouble()))
    return QJsonObject{{"error", "the screen changed since revision " + QString::number(qint64(w.value("rev").toDouble()))},
                       {"screen", screen_}};
  // her panel's own rules (fsttm-live web: screen.go), written apart from the view's (Screen::applied)
  QJsonArray gs = screen_.value("guests").toArray();
  if (!w.value("guests").toArray().isEmpty()) gs = w.value("guests").toArray();
  for (const auto &p : w.value("put").toArray()) {
    bool set = false;
    for (int i = 0; i < gs.size() && !set; ++i)
      if (gs.at(i).toObject().value("key") == p.toObject().value("key")) { gs.replace(i, p); set = true; }
    if (!set) gs.append(p);
  }
  for (const auto &d : w.value("drop").toArray()) {
    for (int i = gs.size() - 1; i >= 0; --i)
      if (gs.at(i).toObject().value("key").toString() == d.toString()) gs.removeAt(i);
    if (screen_.value("openGuest").toString() == d.toString()) screen_.remove("openGuest");
  }
  if (gs.isEmpty()) screen_.remove("guests"); else screen_.insert("guests", gs);
  const bool takes = !w.contains("openWas") || w.value("openWas").toString() == screen_.value("openGuest").toString();
  if (w.contains("openGuest") && takes) {
    if (w.value("openGuest").toString().isEmpty()) screen_.remove("openGuest");
    else screen_.insert("openGuest", w.value("openGuest"));
  }
  if (w.contains("stg")) {
    if (w.value("stg").toObject().value("what").toString().isEmpty()) screen_.remove("stg");
    else screen_.insert("stg", w.value("stg"));
  }
  screen_.insert("rev", screen_.value("rev").toDouble() + 1);
  screen_.insert("at", double(QDateTime::currentSecsSinceEpoch()));
  if (w.value("from").toString().isEmpty()) screen_.remove("from");
  else screen_.insert("from", w.value("from"));
  // protojson: int64 as strings, as a real port receives them (normal reads them back)
  QJsonObject told = screen_;
  for (const char *k : {"rev", "epoch", "at"})
    if (told.contains(k)) told.insert(k, QString::number(qint64(told.value(k).toDouble())));
  if (tell) emit event(normal(QJsonObject{{"screen", told}}));
  return QJsonObject{{"ok", true}, {"rev", QString::number(qint64(screen_.value("rev").toDouble()))}};
}

void FakePort::setScreen(const QJsonObject &w, Answer done) {
  QJsonObject c = w;
  c.insert("call", "SetScreen");
  calls_.append(c);
  const QJsonObject a = normal(write(w));
  answer([a, done] { done(a, {}); });
}

void FakePort::doAction(const QString &action, const QString &arg, Answer done) {
  calls_.append(QJsonObject{{"call", "Do"}, {"action", action}, {"arg", arg}});
  answer([this, action, arg, done] {
    if (!refuse.isEmpty()) { done({}, refuse); return; }
    if (action == "plugin_call") {
      const QJsonObject a = QJsonDocument::fromJson(arg.toUtf8()).object();
      const QString plugin = a.value("plugin").toString();
      if (!cards_.contains(plugin)) { done({}, "no plugin " + plugin); return; }
      if (a.value("path").toString() == "/ui/card")
        emit event(normal(QJsonObject{{"uiCard", QJsonObject{{"plugin", plugin}, {"card", cards_.value(plugin)}}}}));
    }
    done(normal(state_.value("status").toObject()), {});
  });
}

void FakePort::setPrefs(const QJsonObject &p, Answer done) {
  QJsonObject c = p;
  c.insert("call", "SetPrefs");
  calls_.append(c);
  // taken at once and told to every screen (her panel's prefs event), its answer (her prefs as this write left them)
  // on its own way: held, it comes after the event, or after a later write's (a unary reply has no order)
  QJsonObject prefs = state_.value("prefs").toObject();
  for (auto it = p.begin(); it != p.end(); ++it) prefs.insert(it.key(), it.value());
  state_.insert("prefs", prefs);
  if (!quiet) emit event(QJsonObject{{"prefs", prefs}});
  answer([prefs, done] { done(prefs, {}); });
}
