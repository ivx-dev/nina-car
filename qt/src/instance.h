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
#pragma once
#include <QFileSystemWatcher>
#include <QLocalServer>
#include <QObject>
#include <QString>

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
  bool aside() const { return aside_; }
  QString front() const;         // the profile in front ("": none yet)
signals:
  void asideChanged(bool aside); // told at the start too
private:
  QString id_, file_;
  QFileSystemWatcher watch_;
  bool aside_ = false, told_ = false;
  void look();
};
