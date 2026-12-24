// profiles.h: her profiles (the user, 2026-12-21: "each user profile get separate data ... like right now i have few
// chrome profiles"; nina-live docs/design/qt-view.md step 7b). A profile is a folder, her core's HOME (nina-local
// -home DIR: her config, keys, Google token, log, plugins), under $XDG_CONFIG_HOME/nina-qt/profiles/<id>/ (~/.config), with
// profile.json {id, account}; its socket is stable, <runtime>/nina-qt/<id>.sock (one core per profile: a second window
// attaches); its launcher in GNOME, $XDG_DATA_HOME/applications/nina-<id>.desktop ("Nina — <account>", "Nina — new"
// until her Google account is linked in her setup). The picker (no --profile) lists them and adds one: a new id, its
// folder prepared (--prepare CMD: CMD prepare DIR, nina-live's mobile/cmd/nina-local/run.sh for now), its launcher,
// then chosen(id, fresh): this process becomes its window (her setup opened when fresh).
#pragma once
#include <QObject>
#include <QProcess>
#include <QStringList>
#include <QVariantList>
#include <QtQml/qqmlregistration.h>

class QQmlEngine;
class QJSEngine;

class Profiles : public QObject {
  Q_OBJECT
  QML_ELEMENT
  QML_SINGLETON
  Q_PROPERTY(QVariantList list READ list NOTIFY changed)   // [{id, account, title}], oldest first
  Q_PROPERTY(QString busy READ busy NOTIFY changed)        // words while a profile is being made ("": none)
  Q_PROPERTY(QString fault READ fault NOTIFY changed)      // a profile not made: why
public:
  // app: this program (its launchers' Exec); core: her core (nina-local), named in them too
  Profiles(const QString &app, const QString &core, const QString &prepare, QObject *parent = nullptr);
  static Profiles *create(QQmlEngine *, QJSEngine *);
  void setHouse(const QString &url) { house_ = url; } // --house, named in the launchers too
  static void setInstance(Profiles *p) { s_instance = p; }

  static QString dataHome();                      // $XDG_DATA_HOME, else ~/.local/share
  static QString configHome();                    // $XDG_CONFIG_HOME, else ~/.config
  static QString root();                          // <config home>/nina-qt/profiles
  static QString dir(const QString &id);
  static QString runtime();                       // $XDG_RUNTIME_DIR/nina-qt (0700)
  static QString socketFor(const QString &id);    // <runtime>/<id>.sock
  static QString launcherPath(const QString &id); // <data home>/applications/nina-<id>.desktop
  static bool validId(const QString &id);
  static QString titleOf(const QString &account) { return account.isEmpty() ? "Nina — new" : "Nina — " + account; }

  QVariantList list() const;
  QString busy() const { return busy_; }
  QString fault() const { return fault_; }
  // account: the profile's Google account as her setup linked it; told by her core (Facts.account): kept and its
  // launcher named by it (true: changed)
  bool setAccount(const QString &id, const QString &account);
  QString account(const QString &id) const;
  bool writeLauncher(const QString &id) const;

  Q_INVOKABLE void choose(const QString &id) { emit chosen(id, false); }
  Q_INVOKABLE void add();

signals:
  void changed();
  void chosen(const QString &id, bool fresh);

private:
  static Profiles *s_instance;
  QString app_, core_, prepare_, house_, busy_, fault_;
  QProcess prep_;
  bool writeProfile(const QString &id, const QString &account) const;
};
