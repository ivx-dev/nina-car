#include "presenter.h"
#include "icons.h"
#include <QDateTime>
#include <QDesktopServices>
#include <QRegularExpression>
#include <QTimer>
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
  // her core hears for a field, for nobody or for her (Do dictate on, none, off); a refusal (a core without it) is
  // only noted: the view still keeps a field's hearing out of her bubbles
  voiceKey_ = new VoiceKey([this](const QString &w) {
    port_->doAction("dictate", w, [w](const QJsonObject &, const QString &error) {
      if (!error.isEmpty()) qInfo("dictate %s: %s", qPrintable(w), qPrintable(error));
    });
  }, this);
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
  lines_.clear();
  saying_.clear();
  cur_ = split_ = nina_ = 0;
  closed_.clear();
  tent_.clear();
  listening_ = bare_ = -1;
  bareText_.clear();
  static const QRegularExpression youWere(QStringLiteral("^\\((You were|You are)[^)]*\\)\n"));
  for (const auto &v : events) { // Live's history(): the turns (not a note), her replies, her explanations
    const QJsonObject e = v.toObject();
    const qint64 at = qint64(e.value("at").toDouble() * 1000);
    quint64 id = 0;
    if (e.contains("turn")) {
      const QJsonObject t = e.value("turn").toObject();
      const QString x = t.value("text").toString();
      if (!t.value("note").toBool() && !x.startsWith(QLatin1String("SAY: "))) id = add("you", QString(x).remove(youWere));
    } else if (e.contains("replyDone")) id = add("nina", e.value("replyDone").toObject().value("said").toString());
    else if (e.contains("explanation")) id = add("nina", e.value("explanation").toObject().value("text").toString());
    else if (e.contains("card")) takeCard(e.value("card").toObject(), at); // kept with her conversation: its last state
    if (Line *l = line(id); l && at > 0) l->at = at;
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
  if (!hostAsks_ || what != QLatin1String("small")) return false;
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
  else if (e.contains("card")) takeCard(e.value("card").toObject()); // her question as a card (her event "card")
  else if (e.contains("surprises")) { surprises_ = e.value("surprises").toObject().toVariantMap(); emit stateChanged(); } // her flag
  else if (takeHearing(e)) {}
  else if (e.contains("turn")) { // Live's case "turn"
    const QJsonObject tn = e.value("turn").toObject();
    if (tn.value("note").toBool()) {
      // A note is her core's line to her model ('A timer or an alarm the person set has rung: "tea". Tell them now, in a
      // few words.'): it is never drawn. She tells it herself next, aloud or, her voice off, as her written reply. (Live's
      // panel draws the raw note while her voice is off, from the days a note was a task's result; in a car a person
      // read the instruction to her model in italics when the tea rang: ivx-image's guest, 24 December 2026.)
    } else {
      static const QRegularExpression youWere(QStringLiteral("^\\((You were|You are)[^)]*\\)\n"));
      const QString t = tn.value("text").toString().remove(youWere).trimmed();
      if (!t.isEmpty()) heard_ = t;
      const Line *last = lines_.isEmpty() ? nullptr : &lines_.last();
      if (Line *c = line(cur_); c && !t.isEmpty()) { // heard as it was spoken: the turn's text settles it
        for (const Part &x : c->parts) closed_.insert(x.seq, c->id); // a late transcript of these corrects this bubble
        if (closed_.size() > 200) closed_.clear();
        const auto norm = [](QString x) {
          static const QRegularExpression nonWord(QStringLiteral("[^\\p{L}\\p{N} ]"), QRegularExpression::UseUnicodePropertiesOption);
          return x.toLower().remove(nonWord).simplified();
        };
        QString tt = t; // a bubble closed above her reply holds this turn's first words: not repeated here
        if (const Line *s = line(split_); s && norm(t).startsWith(norm(s->text))) {
          const QStringList w = t.split(QRegularExpression(QStringLiteral("\\s+")), Qt::SkipEmptyParts);
          const qsizetype n = s->text.split(QRegularExpression(QStringLiteral("\\s+")), Qt::SkipEmptyParts).size();
          tt = w.mid(n).join(' ');
          if (tt.isEmpty()) tt = t;
        }
        QStringList now;
        for (const Part &x : c->parts) now << x.text;
        if (norm(now.join(' ')) != norm(tt)) c->parts = {Part{0, tt, true}};
        for (Part &x : c->parts) x.final = true;
        c->live = false;
        join(*c);
        cur_ = 0;
        listening_ = -1;
        emit saidChanged();
      } else if (!t.isEmpty() && bare_ >= 0) { // her name alone: its transcript is still to come
        Line *m = line(add("you", t));
        m->parts = {Part{bare_, m->text, true}};
        m->parted = m->bare = true;
        closed_.insert(bare_, m->id);
      } else if (!t.isEmpty() && bareRest(t)) { // the words after her name: in her name's bubble already
      } else if (!t.isEmpty() && !(last && last->who == QLatin1String("you") && last->text == t && QDateTime::currentMSecsSinceEpoch() - last->at < 5000))
        add("you", t); // a typed line: shown already
      bare_ = -1;
    }
    nina_ = split_ = 0; saying_.clear(); // her reply to it: a new line
  } else if (e.contains("said")) { // a piece of her reply as she speaks it: her line grows
    saying_ += e.value("said").toObject().value("text").toString();
    if (Line *n = line(nina_)) { n->text = saying_.trimmed(); emit saidChanged(); }
    else nina_ = add("nina", saying_);
  } else if (e.contains("replyDone")) {
    said_ = e.value("replyDone").toObject().value("said").toString().trimmed();
    if (said_.isEmpty()) said_ = saying_.trimmed();
    if (Line *n = line(nina_)) n->text = said_; // the whole, in the line it grew in
    else add("nina", said_);
    nina_ = 0; saying_.clear();
    emit saidChanged();
  }
  else if (e.contains("explanation")) { said_ = e.value("explanation").toObject().value("text").toString().trimmed(); add("nina", said_); }
}

// takeHearing: the person's words as her ears hear them, into the open bubble (Live's nina-presenter.js, its cases
// typed, vad_start, vad_end, barge_pause, interim, heard, barge_in, echo, phantom_name, asleep_local, asleep_ignored,
// bare_name, aside). seq: the hearing's number.
bool Presenter::takeHearing(const QJsonObject &e) {
  const auto seqOf = [](const QJsonObject &o) { return o.value("seq").toInt(); };
  static const QRegularExpression onlyName(QStringLiteral("^\\W*nina\\W*$"), QRegularExpression::CaseInsensitiveOption | QRegularExpression::UseUnicodePropertiesOption);
  static const QRegularExpression quotes(QStringLiteral("['\"\u2018\u2019\u201C\u201D()]"));
  // a noise transcribed as her name in quotes ('Nina'): not words
  const auto noise = [](const QString &x) { return onlyName.match(x.trimmed()).hasMatch() && quotes.match(x).hasMatch(); };
  if (voiceKey_->take(e)) return true; // a field's hearing (dictation), or nobody's: not the person's words to her
  if (e.contains("typed")) add("you", e.value("typed").toObject().value("text").toString());
  else if (e.contains("vadStart")) {
    const QJsonObject v = e.value("vadStart").toObject();
    if (v.value("tentative").toBool()) tent_.insert(seqOf(v));
    else { listening_ = seqOf(v); emit saidChanged(); }
  } else if (e.contains("vadEnd")) {
    const int seq = seqOf(e.value("vadEnd").toObject());
    if (listening_ == seq) QTimer::singleShot(2500, this, [this, seq] { if (listening_ == seq) { listening_ = -1; emit saidChanged(); } });
  } else if (e.contains("bargePause")) { // a voice over hers: shown from now on
    const int seq = seqOf(e.value("bargePause").toObject());
    tent_.remove(seq);
    listening_ = seq;
    emit saidChanged();
  } else if (e.contains("interim")) {
    const QJsonObject v = e.value("interim").toObject();
    const int seq = seqOf(v);
    const QString text = v.value("text").toString();
    if (tent_.contains(seq) || text.isEmpty() || closed_.contains(seq) || noise(text)) return true; // a closed hearing: no new bubble
    const int i = partOf(seq);
    Line *l = line(cur_);
    if (!l->parts[i].final) { l->parts[i].text = text.trimmed(); listening_ = -1; join(*l); emit saidChanged(); }
  } else if (e.contains("heard")) {
    const QJsonObject v = e.value("heard").toObject();
    const int seq = seqOf(v);
    const QString text = v.value("text").toString().trimmed();
    if (v.value("tentative").toBool()) return true; // over her voice: echo or barge_in decide
    if (closed_.contains(seq)) { // late: its turn closed the bubble already: the corrected words there
      if (Line *m = line(closed_.value(seq))) {
        if (m->bare && !text.isEmpty()) { bareText_ = text; bareAt_ = QDateTime::currentMSecsSinceEpoch(); }
        if (!text.isEmpty() && m->parts.size() == 1) { m->parts[0].text = text; m->text = text; emit saidChanged(); }
      }
      return true;
    }
    Line *c = line(cur_);
    const auto partIn = [seq](Line *l) { if (l) for (int k = 0; k < l->parts.size(); ++k) if (l->parts[k].seq == seq) return k; return -1; };
    if (v.value("late").toBool() && partIn(c) < 0) return true; // late, and no bubble of its own
    if (text.isEmpty()) { // an empty final: the words shown while the person spoke stand
      if (const int k = partIn(c); k >= 0 && !c->parts[k].text.isEmpty()) {
        c->parts[k].final = true;
        if (listening_ == seq) listening_ = -1;
        join(*c);
        emit saidChanged();
      } else drop(seq); // nothing was shown: no words, no bubble
      return true;
    }
    if (noise(text)) { drop(seq); return true; }
    const int i = partOf(seq);
    Line *l = line(cur_);
    l->parts[i].text = text;
    l->parts[i].final = true;
    if (listening_ == seq) listening_ = -1;
    join(*l);
    emit saidChanged();
  } else if (e.contains("bargeIn")) {
    const QJsonObject v = e.value("bargeIn").toObject();
    tent_.remove(seqOf(v));
    const int i = partOf(seqOf(v));
    Line *l = line(cur_);
    l->parts[i].text = v.value("heard").toString().trimmed();
    l->parts[i].final = true;
    join(*l);
    emit saidChanged();
  } else if (e.contains("echo") || e.contains("phantomName") || e.contains("asleepLocal")) {
    const int seq = seqOf(e.value(e.contains("echo") ? "echo" : e.contains("phantomName") ? "phantomName" : "asleepLocal").toObject());
    tent_.remove(seq);
    drop(seq);
  } else if (e.contains("asleepIgnored")) { // asleep, words not for her: not drawn
    if (const int seq = seqOf(e.value("asleepIgnored").toObject())) { tent_.remove(seq); drop(seq); }
  } else if (e.contains("bareName")) { bare_ = seqOf(e.value("bareName").toObject()); bareText_.clear(); }
  else if (e.contains("aside")) {
    if (Line *c = line(cur_)) { c->aside = true; c->live = false; cur_ = 0; emit saidChanged(); }
  } else return false;
  return true;
}

Presenter::Line *Presenter::line(quint64 id) {
  if (!id) return nullptr;
  for (Line &l : lines_) if (l.id == id) return &l;
  return nullptr;
}

quint64 Presenter::add(const QString &who, const QString &text) {
  if (text.trimmed().isEmpty()) return 0;
  Line l;
  l.id = nextLine_++;
  l.who = who;
  l.text = text.trimmed();
  l.at = QDateTime::currentMSecsSinceEpoch();
  lines_.append(l);
  cap();
  emit saidChanged();
  return l.id;
}

// cap: the last 20, an open card kept however old (Live's trim); a withdrawn one is not (its state is withdrawn while
// it is away): answered in words then, no event of it comes again (nina-controller, s-6cc9d47a), and it leaves nothing
void Presenter::cap() {
  while (lines_.size() > 20) {
    qsizetype i = 0;
    while (i < lines_.size() && lines_[i].who == QLatin1String("card") && lines_[i].card.value("state").toString() == QLatin1String("open")) ++i;
    if (i >= lines_.size()) break;
    lines_.removeAt(i);
  }
}

// takeCard: a card's view as her panel tells it, once at every change: the line drawn for its card and generation
// updated in place, else a new one (Live's upsert). The keys are core.CardView's as panel.proto names them (chosen_set
// too, fsttm-live 8491ecf); the card's id is a word, never parsed.
void Presenter::takeCard(const QJsonObject &view, qint64 at) {
  const QVariantMap v = view.toVariantMap();
  const QString card = v.value("card").toString(), gen = v.value("generation").toString();
  if (card.isEmpty()) return;
  // a confirm card withdrawn (the car drives, or its state is not known): off her screens, the question still open
  const bool away = v.value("state").toString() == QLatin1String("withdrawn") && v.value("kind").toString() == QLatin1String("confirm");
  for (Line &l : lines_) {
    if (l.who == QLatin1String("card") && l.card.value("card").toString() == card && l.card.value("generation").toString() == gen) {
      l.card = v;
      l.hidden = away;
      l.busy.clear();
      emit saidChanged();
      return;
    }
  }
  if (away) return; // withdrawn before it was ever drawn here: nothing to take off
  Line l;
  l.id = nextLine_++;
  l.who = QStringLiteral("card");
  l.card = v;
  const double opened = v.value("opened").toDouble();
  l.at = at > 0 ? at : opened > 0 ? qint64(opened * 1000) : QDateTime::currentMSecsSinceEpoch();
  lines_.append(l);
  cap();
  emit saidChanged();
}

QString Presenter::closedWords(const QVariantMap &v) {
  static const QHash<QString, QString> how{{"tapped", "tapped"}, {"said", "said"}, {"message", "by message"}};
  const QString by = how.value(v.value("by").toString()), state = v.value("state").toString();
  if (state == QLatin1String("answered")) {
    const QStringList ids = v.value("multiple").toBool() && v.value("chosen").toString() == QLatin1String("done")
                                ? v.value("chosen_set").toStringList() : QStringList{v.value("chosen").toString()};
    QStringList names;
    for (const QString &id : ids) {
      if (id == QLatin1String("none")) { names << (v.value("none").toString().isEmpty() ? QStringLiteral("None of these") : v.value("none").toString()); continue; }
      for (const QVariant &o : v.value("options").toList())
        if (o.toMap().value("id").toString() == id && !o.toMap().value("label").toString().isEmpty()) names << o.toMap().value("label").toString();
    }
    return (names.isEmpty() ? QStringLiteral("Answered") : QStringLiteral("Chosen: ") + names.join(QStringLiteral(", "))) +
           (by.isEmpty() ? QString() : QStringLiteral(" (") + by + QLatin1Char(')'));
  }
  if (state == QLatin1String("lapsed")) return QStringLiteral("No longer asked: nobody answered");
  if (state == QLatin1String("replaced")) return QStringLiteral("Replaced by a newer question");
  if (state == QLatin1String("withdrawn")) return QStringLiteral("No longer asked");
  return {};
}

void Presenter::pressCard(const QString &card, const QString &generation, const QString &act, const QString &option) {
  Line *l = nullptr;
  for (Line &x : lines_)
    if (x.who == QLatin1String("card") && x.card.value("card").toString() == card && x.card.value("generation").toString() == generation) l = &x;
  if (!l || l->hidden) return;
  if (act == QLatin1String("more")) { l->more = true; emit saidChanged(); return; }
  if (l->card.value("state").toString() != QLatin1String("open")) return;
  QJsonObject arg{{"card", card}, {"generation", generation}};
  QString action = QStringLiteral("choice_answer");
  if (act == QLatin1String("answer")) arg["option"] = option;
  else if (act == QLatin1String("done")) arg["option"] = QStringLiteral("done");
  else if (act == QLatin1String("tick")) {
    bool found = false, ticked = false;
    for (const QVariant &o : l->card.value("options").toList())
      if (o.toMap().value("id").toString() == option) { found = true; ticked = o.toMap().value("ticked").toBool(); }
    if (!found) return;
    action = QStringLiteral("choice_tick");
    arg["option"] = option;
    arg["on"] = !ticked;
  } else return;
  l->busy = option.isEmpty() ? act : option; // until her panel's view says what came of it
  emit saidChanged();
  const quint64 id = l->id;
  port_->doAction(action, QString::fromUtf8(QJsonDocument(arg).toJson(QJsonDocument::Compact)), [this, id, action](const QJsonObject &, const QString &err) {
    if (err.isEmpty()) return;
    if (Line *x = line(id)) { x->busy.clear(); emit saidChanged(); } // not taken: the card stays as it is
    emit refused(action + ": " + err);
  });
}

void Presenter::join(Line &l) {
  QStringList w;
  for (const Part &p : l.parts) if (!p.text.isEmpty()) w << p.text;
  l.text = w.join(' ');
}

// partOf: Live's part(): a new hearing while the open bubble is no longer the last (her words, a note came after it):
// the open one is closed where it stands (its hearings kept, so a late final still corrects it), and the new one
// starts at the end, in the order spoken. → its part's index in the open bubble (line(cur_)).
int Presenter::partOf(int seq) {
  const auto has = [seq](const Line &l) { for (const Part &p : l.parts) if (p.seq == seq) return true; return false; };
  if (Line *c = line(cur_); c && &lines_.last() != c && !has(*c)) {
    bool words = false;
    for (const Part &p : c->parts) words = words || !p.text.isEmpty();
    if (words) {
      for (Part &p : c->parts) { p.final = true; closed_.insert(p.seq, c->id); }
      c->live = false;
      join(*c);
      split_ = c->id;
    } else lines_.removeIf([id = c->id](const Line &l) { return l.id == id; }); // nothing shown yet: no empty bubble left
    cur_ = 0;
  }
  if (!line(cur_)) {
    Line l;
    l.id = nextLine_++;
    l.who = QStringLiteral("you");
    l.parted = l.live = true;
    l.at = QDateTime::currentMSecsSinceEpoch();
    lines_.append(l);
    cap();
    cur_ = l.id;
  }
  Line *c = line(cur_);
  for (int k = 0; k < c->parts.size(); ++k) if (c->parts[k].seq == seq) return k;
  c->parts.append(Part{seq, {}, false});
  return int(c->parts.size()) - 1;
}

// drop: a hearing that was not the person's words (her echo, her name over a noise, a sound while she slept)
void Presenter::drop(int seq) {
  if (listening_ == seq) listening_ = -1;
  if (Line *c = line(cur_)) {
    c->parts.removeIf([seq](const Part &p) { return p.seq == seq; });
    if (c->parts.isEmpty()) { lines_.removeIf([id = c->id](const Line &l) { return l.id == id; }); cur_ = 0; }
    else join(*c);
  }
  emit saidChanged();
}

// bareRest: the turn's words are some of her name's transcript, in order (no look at which: any language)
bool Presenter::bareRest(const QString &t) {
  if (bareText_.isEmpty() || QDateTime::currentMSecsSinceEpoch() - bareAt_ > 15000) return false;
  const auto words = [](const QString &x) {
    static const QRegularExpression nonWord(QStringLiteral("[^\\p{L}\\p{M}\\p{N}\\s]"), QRegularExpression::UseUnicodePropertiesOption);
    return QString(x).toLower().replace(nonWord, QStringLiteral(" ")).split(QRegularExpression(QStringLiteral("\\s+")), Qt::SkipEmptyParts);
  };
  const QStringList all = words(bareText_), w = words(t);
  qsizetype i = 0;
  for (const QString &x : all) if (i < w.size() && x == w[i]) ++i;
  if (w.isEmpty() || i < w.size() || w.size() >= all.size()) return false;
  bareText_.clear();
  return true;
}

// conversation: the lines a view draws: a bubble of the person's with no words yet is not one
QVariantList Presenter::conversation() const {
  QVariantList out;
  for (const Line &l : lines_) {
    QVariantList parts;
    for (const Part &p : l.parts) if (!p.text.isEmpty()) parts << QVariantMap{{"text", p.text}, {"final", p.final}};
    if (l.parted && parts.isEmpty()) continue;
    if (l.who == QLatin1String("card")) { // her card: its view, what is pressed, and its state in words when closed
      if (l.hidden) continue;
      out << QVariantMap{{"who", l.who}, {"text", l.card.value("question")}, {"card", l.card}, {"more", l.more}, {"busy", l.busy},
                         {"closed", closedWords(l.card)}};
      continue;
    }
    QVariantMap m{{"who", l.who}, {"text", l.text}};
    if (l.parted) { m["parts"] = parts; m["live"] = l.live; }
    if (l.aside) m["aside"] = true;
    out << m;
  }
  return out;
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

// settingsPage: Live's settings page, her panel's (side.html?page=settings), in her window's web view; its cards her
// panel's own answer (/api/state, /api/do): the same cards as on Live's host, nothing of them ported to Qt
QUrl Presenter::settingsPage() const {
  if (webPages_ && pageHost_) return QUrl("ivx-card://settings/index.html?kind=full"); // the car's page, at her pages' door
  const QString web = panel_.value("web").toString();
  if (!webPages_ || web.isEmpty() || web.startsWith("unix:")) return {};
  return QUrl((web.contains("://") ? web : "http://" + web) + "/nina/side.html?page=settings&app=qt");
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
