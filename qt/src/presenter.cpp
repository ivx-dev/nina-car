#include "presenter.h"
#include "icons.h"
#include <QDesktopServices>
#include <QJsonArray>
#include <QJsonDocument>
#include <QQmlEngine>
#include <QUuid>
#include <QCoreApplication>
#include <QDir>
#ifdef NINA_QT_GRPC
#include "grpcport.h"
#endif

Presenter *Presenter::s_instance = nullptr;

Presenter::Presenter(Port *port, const QUrl &assets, QObject *parent)
    : QObject(parent), port_(port), assets_(assets) {
  // this view, as its writes name it ("from"): her web pages' ids are 8 letters; a view's own, "qt-" first
  screen_ = new Screen(port, "qt-" + QUuid::createUuid().toString(QUuid::Id128).left(8), this);
  connect(port, &Port::state, this, &Presenter::takeState);
  connect(port, &Port::event, this, &Presenter::takeEvent);
  connect(this, &Presenter::statusChanged, this, &Presenter::tellMood);
  connect(this, &Presenter::linkChanged, this, &Presenter::tellMood);
  mood_ = mood();
  connect(port, &Port::conversation, this, &Presenter::takeConversation);
  connect(port, &Port::link, this, [this](bool up) {
    if (up_ == up) return;
    up_ = up;
    if (!up && inSetup_) setupRestart_ = true; // her setup's end: she restarts with her keys
    asideOut_ = false; // a call out on the link gone: told again with the next state
    emit linkChanged();
  });
  connect(screen_, &Screen::refused, this, &Presenter::refused);
}

// create: the one made by the app (or a test), else, in a host that imports the module alone (a car's System UI
// placing CarPanel), one of its own on her panel's gRPC from the environment: NINA_GRPC (host:port or unix:/path),
// NINA_TOKEN, NINA_ASSETS (her www; the build's by default). It lives with the application, so an item hidden or
// gone leaves her stream and state running.
Presenter *Presenter::create(QQmlEngine *engine, QJSEngine *) {
#ifdef NINA_QT_GRPC
  if (!s_instance && !qEnvironmentVariable("NINA_GRPC").isEmpty()) {
    auto *port = new GrpcPort(qEnvironmentVariable("NINA_GRPC"), qEnvironmentVariable("NINA_TOKEN"), QCoreApplication::instance());
    const QString www = qEnvironmentVariable("NINA_ASSETS", QString::fromUtf8(NINA_ASSETS_DIR));
    s_instance = new Presenter(port, QUrl::fromLocalFile(QDir(www).absolutePath() + "/"), QCoreApplication::instance());
    s_instance->start();
  }
#endif
  if (!s_instance) qWarning("Nina: no Presenter (set NINA_GRPC, her panel's gRPC address)");
  // her line icons (image://icon/...), from her www: the host's engine has them without asking
  else if (engine && !engine->imageProvider("icon")) engine->addImageProvider("icon", new Icons(s_instance->assets().toLocalFile()));
  QJSEngine::setObjectOwnership(s_instance, QJSEngine::CppOwnership);
  return s_instance;
}

QUrl Presenter::scene(const QString &name, int frame) const {
  if (name.isEmpty()) return {};
  return assets_.resolved(QUrl(QString("scenes/%1/%2.webp").arg(name).arg(frame)));
}

void Presenter::takeState(const QJsonObject &s) {
  status_ = s.value("status").toObject().toVariantMap();
  prefs_ = s.value("prefs").toObject().toVariantMap();
  choices_.clear();
  for (const auto &c : s.value("choices").toArray()) {
    const QJsonObject o = c.toObject();
    choices_.insert(o.value("key").toString(), o.value("values").toArray().toVariantList());
  }
  const QJsonObject facts = s.value("facts").toObject();
  takePlugins(facts.value("plugins").toArray());
  takePersonas(facts.value("personas").toArray());
  panel_ = facts.value("panel").toObject().toVariantMap();
  surprises_ = facts.value("surprises").toObject().toVariantMap();
  account_ = facts.value("account").toString();
  if (aside_ >= 0) { if (asideOut_) asideAgain_ = true; else tellAside(); } // her core started again: aside is not kept
  if (setupDue_ && nativeSetup_) { setupDue_ = false; emit setupWanted(); } // a fresh profile: her setup, in her window
  if (setupDue_ && !panel_.value("web").toString().isEmpty()) { setupDue_ = false; QMetaObject::invokeMethod(this, &Presenter::openSetup, Qt::QueuedConnection); }
  emit statusChanged();
  emit prefsChanged();
  emit stateChanged();
  screen_->follow(facts.value("screen").toObject()); // at the start; after a reconnect, the record it missed
  if (setupRestart_) { inSetup_ = setupRestart_ = false; emit setupDone(); } // back from her setup's restart
}

// takeConversation: her conversation as her panel keeps it (at the start, and after a reconnect): her lines again from
// it, the last 20, in place of the ones drawn (a reconnect: the turns missed while away come in, none twice)
void Presenter::takeConversation(const QJsonArray &events) {
  conversation_.clear();
  saying_.clear();
  sayingAt_ = -1;
  for (const auto &v : events) {
    const QJsonObject e = v.toObject();
    if (e.contains("turn")) {
      const QJsonObject t = e.value("turn").toObject();
      if (!t.value("note").toBool()) say("you", t.value("text").toString().trimmed());
    } else if (e.contains("replyDone")) {
      say("nina", e.value("replyDone").toObject().value("said").toString().trimmed());
    } else if (e.contains("explanation")) {
      say("nina", e.value("explanation").toObject().value("text").toString().trimmed());
    }
  }
  emit saidChanged();
}

void Presenter::takePlugins(const QJsonArray &ps) {
  plugins_ = ps.toVariantList();
  emit pluginsChanged();
}

// mood: what stands for her elsewhere shows (a car's bar: a circle and a microphone), from her status as her panel
// tells it: her link down, away; else what she does, the loudest first.
QString Presenter::mood() const {
  if (!up_) return QStringLiteral("away");
  if (status_.value("speaking").toBool()) return QStringLiteral("speaking");
  if (status_.value("hearing").toBool()) return QStringLiteral("hearing");
  if (status_.value("awake").toBool() || status_.value("heeding").toBool()) return QStringLiteral("awake");
  return QStringLiteral("asleep");
}

void Presenter::tellMood() {
  const QString m = mood();
  if (m == mood_) return;
  mood_ = m;
  emit moodChanged();
}

bool Presenter::askHost(const QString &what) {
  if (!hostAsks_ || (what != QLatin1String("home") && what != QLatin1String("settings") && what != QLatin1String("small"))) return false;
  emit hostAsk(what);
  return true;
}

// takePersonas: who can be here (Facts.personas, the event personas): the one here now, when it stands in for her. None
// here, or she herself: {} (her view's own faces and her own name).
void Presenter::takePersonas(const QJsonArray &ps) {
  QVariantMap who;
  for (const auto &p : ps) {
    const QJsonObject o = p.toObject();
    if (o.value("here").toBool() && o.value("standsIn").toBool()) { who = o.toVariantMap(); break; }
  }
  if (who == standIn_) return;
  standIn_ = who;
  emit whoChanged();
}

void Presenter::takeEvent(const QJsonObject &e) {
  if (e.contains("status")) { status_ = e.value("status").toObject().toVariantMap(); emit statusChanged(); }
  else if (e.contains("screen")) screen_->follow(e.value("screen").toObject());
  else if (e.contains("prefs")) {
    ++prefsHeard_;
    const QJsonObject p = e.value("prefs").toObject();
    for (auto it = p.begin(); it != p.end(); ++it) prefs_.insert(it.key(), it.value().toVariant());
    emit prefsChanged();
  } else if (e.contains("uiCard")) {
    const QJsonObject c = e.value("uiCard").toObject();
    cards_.insert(c.value("plugin").toString(), c.value("card").toObject().toVariantMap());
    emit cardsChanged();
  } else if (e.contains("code")) { // a Code element's image and text (empty: gone), never in a card
    const QJsonObject c = e.value("code").toObject();
    const QString k = c.value("plugin").toString() + "/" + c.value("event").toString();
    if (c.value("qr").toString().isEmpty() && c.value("text").toString().isEmpty()) codes_.remove(k);
    else codes_.insert(k, QVariantMap{{"qr", c.value("qr").toString()}, {"text", c.value("text").toString()}});
    emit cardsChanged();
  } else if (e.contains("personas")) takePersonas(e.value("personas").toObject().value("personas").toArray());
  else if (e.contains("plugins")) { // her settings: her plugins, and her account when she signed in since her state
    const QJsonObject p = e.value("plugins").toObject();
    const QString a = p.value("account").toString();
    if (!a.isEmpty() && a != account_) { account_ = a; emit stateChanged(); }
    takePlugins(p.value("plugins").toArray());
  }
  else if (e.contains("turn")) {
    const QJsonObject t = e.value("turn").toObject();
    if (!t.value("note").toBool()) { heard_ = t.value("text").toString().trimmed(); say("you", heard_); }
    saying_.clear(); sayingAt_ = -1; // her reply to it: a new line
  } else if (e.contains("said")) { // a piece of her reply as she speaks it: her line grows (as her pages')
    saying_ += e.value("said").toObject().value("text").toString();
    grow(saying_.trimmed());
  } else if (e.contains("replyDone")) {
    said_ = e.value("replyDone").toObject().value("said").toString().trimmed();
    if (said_.isEmpty()) said_ = saying_.trimmed();
    grow(said_); // the whole, in the line it grew in
    saying_.clear(); sayingAt_ = -1;
    emit saidChanged();
  }
  else if (e.contains("explanation")) { said_ = e.value("explanation").toObject().value("text").toString().trimmed(); say("nina", said_); }
}

// grow: her line of this reply (made at its first piece), its text now this
void Presenter::grow(const QString &text) {
  if (text.isEmpty()) return;
  const int base = conversationDropped_;
  if (sayingAt_ < 0 || sayingAt_ - base < 0 || sayingAt_ - base >= conversation_.size()) {
    say("nina", text);
    sayingAt_ = conversationDropped_ + int(conversation_.size()) - 1;
    return;
  }
  conversation_[sayingAt_ - base] = QVariantMap{{"who", "nina"}, {"text", text}};
  emit saidChanged();
}

void Presenter::say(const QString &who, const QString &text) {
  if (!text.isEmpty()) conversation_.append(QVariantMap{{"who", who}, {"text", text}});
  while (conversation_.size() > 20) { conversation_.removeFirst(); ++conversationDropped_; }
  emit saidChanged();
}

Port::Answer Presenter::answer(const QJSValue &done, const QString &what) {
  return [this, done, what](const QJsonObject &, const QString &err) {
    if (!err.isEmpty()) emit refused(what + ": " + err);
    if (done.isCallable()) QJSValue(done).call({QJSValue(err)});
  };
}

void Presenter::act(const QString &action, const QString &arg, const QJSValue &done) {
  port_->doAction(action, arg, answer(done, action));
}

void Presenter::setPrefs(const QVariantMap &patch, const QJSValue &done) {
  // her answer: her prefs as this write left them. Her stream's prefs event says the same, in her order; the answers
  // come in any order (a unary reply each, before or after the events, a later write's before an earlier's). So an
  // answer is drawn only when it is the last write's and no prefs event came since it was sent (her stream down, or
  // slower): else the events, in her order, have drawn it or something newer
  const Port::Answer told = answer(done, "prefs");
  const quint64 mine = ++prefsWrites_, heard = prefsHeard_;
  port_->setPrefs(QJsonObject::fromVariantMap(patch), [this, told, mine, heard](const QJsonObject &a, const QString &err) {
    if (err.isEmpty() && !a.isEmpty() && mine == prefsWrites_ && heard == prefsHeard_) {
      for (auto it = a.begin(); it != a.end(); ++it) prefs_.insert(it.key(), it.value().toVariant());
      emit prefsChanged();
    }
    told(a, err);
  });
}

void Presenter::pluginCall(const QString &plugin, const QString &path, const QVariantMap &body, const QJSValue &done) {
  const QJsonObject a{{"plugin", plugin}, {"path", path}, {"body", QJsonObject::fromVariantMap(body)}};
  port_->doAction("plugin_call", QString::fromUtf8(QJsonDocument(a).toJson(QJsonDocument::Compact)), answer(done, plugin));
}

void Presenter::setAside(bool on) {
  if (aside_ == int(on)) return;
  aside_ = on;
  tellAside();
}

// tellAside: her core told aside_, one call at a time: two calls out together may reach her in either order (a state's
// "off" overtook a window's "on" just after it: the window behind went on hearing); a change while one is out, or a
// state that asks for it again, is told when its answer is back
void Presenter::tellAside() {
  if (aside_ < 0 || !up_) return;
  if (asideOut_) { asideAgain_ = true; return; }
  asideOut_ = true;
  asideAgain_ = false;
  const int sent = aside_;
  port_->doAction("aside", sent ? "on" : "off", [this, sent](const QJsonObject &, const QString &err) {
    asideOut_ = false;
    if (!err.isEmpty()) emit refused("aside: " + err);
    if (asideAgain_ || aside_ != sent) tellAside();
  });
}

void Presenter::askSetup() {
  if (nativeSetup_) { emit setupWanted(); return; } // her setup in her own window (GoogleSetup: a profile's)
  openSetup();                                       // else her panel's page, in the browser
}

void Presenter::openSetup() {
  const QString web = panel_.value("web").toString();
  if (web.isEmpty() || web.startsWith("unix:")) { emit refused("her panel's web address is not known yet"); return; }
  opened_ = (web.contains("://") ? web : "http://" + web) + "/nina/setup.html?app=qt";
  inSetup_ = true;
  emit openedChanged();
  if (qEnvironmentVariableIsSet("NINA_QT_OPEN_LOG")) qInfo("open: %s", qPrintable(opened_));
  else QDesktopServices::openUrl(QUrl(opened_));
}
