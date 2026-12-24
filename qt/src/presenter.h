// presenter.h: what the view knows of her, from her panel (Port): her status, prefs and choices, her plugins, the
// plugins' cards (data), what her screens show (Screen), her last words; and the person's acts sent back. A view's
// state only: no logic of hers (her core is the presenter; nina-live docs/design/qt-view.md).
#pragma once
#include "port.h"
#include "screen.h"
#include "voicekey.h"
#include <QHash>
#include <QJSValue>
#include <QSet>
#include <QObject>
#include <QUrl>
#include <QVariantMap>
#include <qqmlintegration.h>

class QQmlEngine;
class QJSEngine;

class Presenter : public QObject {
  Q_OBJECT
  QML_ELEMENT
  QML_SINGLETON
  Q_PROPERTY(bool up READ up NOTIFY linkChanged)                    // her panel's stream up
  Q_PROPERTY(QVariantMap status READ status NOTIFY statusChanged)   // Status
  Q_PROPERTY(QVariantMap prefs READ prefs NOTIFY prefsChanged)      // Prefs (the fields set)
  Q_PROPERTY(QVariantMap choices READ choices NOTIFY stateChanged)  // a pref's key: what it may be
  Q_PROPERTY(QVariantList plugins READ plugins NOTIFY pluginsChanged) // Plugin{name, title, data}
  Q_PROPERTY(QVariantMap cards READ cards NOTIFY cardsChanged)      // a plugin's name: its Card
  Q_PROPERTY(QVariantMap codes READ codes NOTIFY cardsChanged)      // "plugin/event": {qr, text} (a Code element's)
  Q_PROPERTY(Screen *screen READ screen CONSTANT)
  Q_PROPERTY(VoiceKey *voiceKey READ voiceKey CONSTANT)          // the keyboard's voice key: dictation into a field
  Q_PROPERTY(QString said READ said NOTIFY saidChanged)             // her last reply, or the person's last words
  Q_PROPERTY(QString heard READ heard NOTIFY saidChanged)
  // conversation: what was said here, in order, the last 20: her face's chat, as Live's presenter keeps it
  // (nina-kiosk nina-presenter.js): {who: "you", "nina" or "note", text}; the person's as heard also parts: [{text,
  // final}] (the utterances as the endpointer split them, a part not final still forming), live (still open), aside
  Q_PROPERTY(QVariantList conversation READ conversation NOTIFY saidChanged)
  // listeningTo: a hearing open (its number), before its words come: Live's dots; -1 none
  Q_PROPERTY(int listeningTo READ listeningTo NOTIFY saidChanged)
  Q_PROPERTY(QUrl assets READ assets CONSTANT)                      // her www (scenes/)
  // surprises: {unseen, open}, what surprised her that she has not told (facts.surprises, and the event surprises)
  Q_PROPERTY(QVariantMap surprises READ surprises NOTIFY stateChanged)
  Q_PROPERTY(QVariantMap panel READ panel NOTIFY stateChanged)      // Endpoints{web, grpc}: her panel as bound (facts.panel)
  Q_PROPERTY(QString fault READ fault NOTIFY faultChanged)          // her core started by the app, stopped: its words
  Q_PROPERTY(QUrl settingsPage READ settingsPage NOTIFY stateChanged) // her settings as Live's page in her window; empty: her Qt cards
  Q_PROPERTY(QObject *pageHost READ pageHost NOTIFY stateChanged)    // her car pages' host (pagehost.h), where her core is the car's
  Q_PROPERTY(QString account READ account NOTIFY stateChanged)      // her Google account as her setup linked it (Facts.account)
  Q_PROPERTY(QVariantMap standIn READ standIn NOTIFY whoChanged)    // who stands in for her now (Persona: name, said, face…); {}: she
  Q_PROPERTY(bool hostAsks READ hostAsks WRITE setHostAsks NOTIFY hostAsksChanged) // the System UI that hosts her takes askHost (a car's; else false)
  Q_PROPERTY(QString mood READ mood NOTIFY moodChanged)             // asleep, awake, hearing, speaking, away: for what stands for her elsewhere
  Q_PROPERTY(QString profile READ profile CONSTANT)                 // the profile this window is ("": none)
  Q_PROPERTY(QString opened READ opened NOTIFY openedChanged)       // the last address opened in the browser (her setup)
  Q_PROPERTY(int raised READ raised NOTIFY openedChanged)           // times a second launch brought this window to the front
public:
  Presenter(Port *port, const QUrl &assets, QObject *parent = nullptr);
  static Presenter *create(QQmlEngine *, QJSEngine *); // QML's: the one made in main (or a test's)
  static void setInstance(Presenter *p) { s_instance = p; }

  bool up() const { return up_; }
  QVariantMap status() const { return status_; }
  QVariantMap prefs() const { return prefs_; }
  QVariantMap choices() const { return choices_; }
  QVariantList plugins() const { return plugins_; }
  QVariantMap cards() const { return cards_; }
  QVariantMap codes() const { return codes_; }
  Screen *screen() const { return screen_; }
  QString said() const { return said_; }
  QVariantList conversation() const;
  int listeningTo() const { return listening_; }
  QString heard() const { return heard_; }
  QUrl assets() const { return assets_; }
  VoiceKey *voiceKey() const { return voiceKey_; }
  QVariantMap panel() const { return panel_; }
  QVariantMap surprises() const { return surprises_; }
  QString fault() const { return fault_; }
  QString account() const { return account_; }
  QVariantMap standIn() const { return standIn_; }
  QString profile() const { return profile_; }
  QString opened() const { return opened_; }
  int raised() const { return raised_; }
  void countRaise() { ++raised_; emit openedChanged(); }
  // setAside: another profile's window in front (Front): her core told "aside" on, else off; told again at each
  // state (her core started again: aside is not kept)
  void setAside(bool on);
  void setProfile(const QString &id, bool fresh) { profile_ = id; setupDue_ = fresh; }
  // openSetup: her guided setup (setup.html on her panel's web, as bound) in the default browser; with
  // NINA_QT_OPEN_LOG set (tests) only told (opened), no browser
  // Her picture's button whose doing is her host's (a car's System UI: ivxcontrol.h): "small". Nothing happens here: the
  // host is asked, and does it. false: no host takes it (the button is not shown then). Home and Settings are the car's
  // top bar's, not her picture's (the owner, 24 December 2026).
  bool hostAsks() const { return hostAsks_; }
  void setHostAsks(bool on) { if (on != hostAsks_) { hostAsks_ = on; emit hostAsksChanged(); } }
  Q_INVOKABLE bool askHost(const QString &what);
  QString mood() const;
  Q_INVOKABLE void openSetup();
  Q_INVOKABLE void askSetup(); // her setup: in her own window when it has one (a profile's), else her panel's page
  void setNativeSetup(bool on) { nativeSetup_ = on; }
  // her settings page: Live's own cards in a web view of her window (a build with Qt WebEngine; the owner, 2026-12-24),
  // from her panel's web; "" without a web view or before her web is known
  void setWebPages(bool on) { if (on != webPages_) { webPages_ = on; emit stateChanged(); } }
  QUrl settingsPage() const;
  // her car pages in her window (her core the car's, no IVI Core: pagehost.h): her settings are the car's page then
  QObject *pageHost() const { return pageHost_; }
  void setPageHost(QObject *host) { if (host != pageHost_) { pageHost_ = host; emit stateChanged(); } }
  void setFault(const QString &f) { if (f != fault_) { fault_ = f; emit faultChanged(); } }

  // the person's acts; done(error): "" when done
  Q_INVOKABLE void act(const QString &action, const QString &arg, const QJSValue &done = {});
  // pressCard: a press on one of her cards (Live's tapOf): act answer | tick | done | more, and the option touched;
  // more only shows the options past the first four. Nothing is read here: the card, its generation and the option go
  // to her panel as choice_answer (or choice_tick), and what came of it is her next view of the card.
  Q_INVOKABLE void pressCard(const QString &card, const QString &generation, const QString &act, const QString &option);
  // closedWords: a closed card's state in words (Live's closedWords)
  Q_INVOKABLE static QString closedWords(const QVariantMap &view);
  Q_INVOKABLE void setPrefs(const QVariantMap &patch, const QJSValue &done = {});
  // pluginCall: a plugin's path called (Do plugin_call {plugin, path, body}); body: the card's values as strings
  Q_INVOKABLE void pluginCall(const QString &plugin, const QString &path, const QVariantMap &body, const QJSValue &done = {});
  Q_INVOKABLE void askCard(const QString &plugin) { pluginCall(plugin, "/ui/card", {}); }
  Q_INVOKABLE QUrl scene(const QString &name, int frame = 1) const;

  void start() { port_->start(); }

signals:
  void linkChanged();
  void statusChanged();
  void prefsChanged();
  void stateChanged();
  void whoChanged();
  void hostAsksChanged();
  void hostAsk(const QString &what); // askHost, while a host takes it
  void moodChanged();
  void pluginsChanged();
  void cardsChanged();
  void saidChanged();
  void faultChanged();
  void openedChanged();
  void refused(const QString &what); // an act not done: its words
  // setupDone: her setup, opened from here, ended: her core restarted with her keys and is back (main: her window to
  // the front, the browser's page left behind; the user, 2026-12-21: "we need some go back mechanism")
  void setupDone();
  void setupWanted(); // her setup page, in her window

private:
  void tellAside();
  static Presenter *s_instance;
  Port *port_;
  Screen *screen_;
  VoiceKey *voiceKey_;
  QUrl assets_;
  bool up_ = false;
  QVariantMap status_, prefs_, choices_, cards_, codes_, panel_, standIn_, surprises_;
  QString fault_, account_, profile_, opened_;
  bool hostAsks_ = false;
  QString mood_; // as last told (moodChanged)
  void tellMood();
  bool setupDue_ = false;
  bool nativeSetup_ = false; // her setup is her window's own page (GoogleSetup)
  bool webPages_ = false;    // her settings are Live's page in a web view (settingsPage)
  QObject *pageHost_ = nullptr;
  bool inSetup_ = false, setupRestart_ = false; // her setup opened here; her core gone since (her setup's restart)
  int raised_ = 0;
  int aside_ = -1; // -1: nothing to tell (no profile); 0 off, 1 on
  bool asideOut_ = false, asideAgain_ = false; // tellAside: a call out; told again when its answer is back
  quint64 prefsWrites_ = 0, prefsHeard_ = 0; // her prefs: writes sent, prefs events heard (a reply's turn: below) // a new profile: her setup opened once her web is known
  QVariantList plugins_;
  QString said_, heard_;
  // the conversation's lines, as Live's presenter has them (msgs, cur, its parts); each line known by its id
  struct Part { int seq = 0; QString text; bool final = false; };
  // a card of hers that asks (her event "card", nina-core core.CardView; s-6cc9d47a steps/question-card.md) is a line
  // too: who "card", its last view; withdrawn while the car drives (a confirm), it is hidden in its place, not dropped,
  // and its event 5 (open again, the same card and generation) shows it there again; busy: the option pressed, until
  // the card is told again or the press is refused
  struct Line { quint64 id = 0; QString who, text; QList<Part> parts; bool parted = false, live = false, aside = false, bare = false; qint64 at = 0;
                QVariantMap card; bool hidden = false, more = false; QString busy; };
  QList<Line> lines_;
  quint64 nextLine_ = 1;
  Line *line(quint64 id);
  quint64 add(const QString &who, const QString &text); // a whole line (Live's add); 0: none (no words)
  void cap();                                         // the oldest let go past 20 (an open card kept: it is still asked)
  void takeCard(const QJsonObject &view, qint64 at = 0); // Live's upsert (nina-choice.js): its line updated, else a new one
  int partOf(int seq);                                // the open bubble's part of this hearing (Live's part())
  void drop(int seq);                                 // a hearing that was not the person's words
  static void join(Line &l);
  bool bareRest(const QString &t);
  bool takeHearing(const QJsonObject &e);             // the person's words as they are heard; true: it was one
  quint64 cur_ = 0, split_ = 0, nina_ = 0;            // the person's open bubble; one closed above her reply; her reply's
  QHash<int, quint64> closed_;                        // a closed bubble's hearings: a late transcript corrects it
  QSet<int> tent_;                                    // hearings over her voice: shown once they are a barge-in
  int listening_ = -1, bare_ = -1;                    // a hearing open (the dots); her name alone, until its turn
  QString bareText_;                                  // such a transcript, now in its bubble
  qint64 bareAt_ = 0;
  QString saying_;                                    // her reply so far (its "said" pieces)
  void takeState(const QJsonObject &s);
  void takeEvent(const QJsonObject &e);
  void takeConversation(const QJsonArray &events);
  void takePlugins(const QJsonArray &ps);
  void takePersonas(const QJsonArray &ps);
  Port::Answer answer(const QJSValue &done, const QString &what);
};
