// instance.h: one window per profile, and one profile hearing at a time (the user, 2026-12-21: "no second window.
// bring front first"; "With two profiles one profile at a time from topmost window").
//
// Instance: the profile's window answers on <runtime>/nina-qt/<id>.app (a local server, 0600). A second launch of the
// profile (its launcher again, the picker choosing it) finds it there, tells it "raise" with its own activation token
// (GNOME gives a launched app XDG_ACTIVATION_TOKEN; X11's DESKTOP_STARTUP_ID), and exits: the window comes to the front
// (on Wayland with that token, best effort: GNOME may say "Nina is ready" instead).
//
// Front: the profile whose window was activated last hears this machine's microphone and speaks; the others are aside
// (her core's "aside" on). Its id is written to <runtime>/nina-qt/front on each activation of a profile's window;
// every window watches that file. Another app in front changes nothing (the last Nina activated keeps hearing); a
// window closing while in front leaves the file as it is, the next window activated takes it.
//
// Shared (another Nina on this machine: the house's, --house, while she hears: House::hears): the microphone is the
// window's only while it is in front (the user, 2026-12-21: "window in front gets it"). A window gone behind or closed gives the front up (the file
// emptied), and with no profile window in front every profile is aside and the house's Nina hears (House).
#pragma once
#include <QFileSystemWatcher>
#include <QLocalServer>
#include <QNetworkAccessManager>
#include <QObject>
#include <QString>
#include <QTimer>
#include <QUrl>

class Instance : public QObject {
  Q_OBJECT
public:
  explicit Instance(const QString &id, QObject *parent = nullptr) : QObject(parent), id_(id) {}
  static QString path(const QString &id);
  // tell: the profile's window, if one answers: told to raise (with TOKEN), true; none: false
  static bool tell(const QString &id, const QString &token);
  // listen: this window the profile's (a stale socket, its window gone, taken over); false: another window answers
  bool listen();
signals:
  void raise(const QString &token);
private:
  QString id_;
  QLocalServer server_;
};

class Front : public QObject {
  Q_OBJECT
public:
  Front(const QString &id, const QString &file, QObject *parent = nullptr);
  static QString path();         // <runtime>/nina-qt/front
  void take();                   // this profile in front (its window activated)
  void release();                // shared: this window behind or closing: the front no one's, if it was this one's
  void setShared(bool on) { shared_ = on; look(); }
  bool aside() const { return aside_; }
  bool inFront() const { return inFront_; }
  QString front() const;         // the profile in front ("": none yet, or none now)
signals:
  void asideChanged(bool aside); // told at the start too
  void inFrontChanged(bool on);  // this profile's window the one in front, or no longer
  void released();               // this window gave the front up (to no one)
private:
  QString id_, file_;
  QFileSystemWatcher watch_;
  bool aside_ = false, told_ = false, shared_ = false, inFront_ = false;
  void look();
};

// House: the other Nina on this machine (her panel, --house http://127.0.0.1:8770), aside while a profile's window is
// in front: told "aside for:20s" then and again every 8 s; "aside off" when the front goes to no one. A window gone
// without a word (a crash): she hears again by herself 20 s later.
class House : public QObject {
  Q_OBJECT
public:
  House(const QUrl &panel, QObject *parent = nullptr);
  void inFront(bool on);  // a profile's window of this app in front: aside, renewed; no longer: no renewal
  void free();            // the front no one's: off at once
  void quitting() { quitting_ = true; } // the app ending: "off" waited for (1.5 s at most), or it never leaves
  int told() const { return told_; }
  // hears: her panel answers and her microphone is on (her prefs), read every 5 s: only then does a profile's window
  // step aside when it is not in front (the user, 2026-12-21: "we can stop localhost or just off its mic": with hers
  // off or her stopped, the profile hears whatever window is in front, as with no house)
  bool hears() const { return hears_; }
  void watch(int everyMs = 5000);
signals:
  void answered(const QString &arg, bool ok); // a call's answer (the tests')
  void hearsChanged(bool on);
private:
  QUrl url_, state_;
  QNetworkAccessManager net_;
  QTimer renew_, look_;
  bool hears_ = false;
  void read();
  int told_ = 0;
  bool quitting_ = false;
  void tell(const QString &arg);
};
