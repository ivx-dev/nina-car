// googlesetup.h: her Google setup in her Qt app (the user, 2026-12-22: "We need auth for Google from qt app …
// recreate setup dialog in qt, add login to Google, verify and run authorization and project creation"), for a profile's
// window: her core's HOME is the profile's folder, and what this writes there is what nina-live's own setup writes, so
// her core reads it as it is (googlefiles.h). The steps, each checked before the next (as nina-live's setup):
//
//   choose    the person's services (Calendar, Tasks, Photos, YouTube, her voice; Gmail, Drive and Contacts only when
//             chosen); her Gemini key for her tasks is always made
//   signin    Google's page in the browser (googlesignin.h): the chosen services' permissions, Google Cloud's
//             (cloud-platform: her projects and keys made in the person's account) and the account's address
//   check     what Google allowed: a permission left unticked is said, with a sign-in again or going on without it
//   projects  what will be made where is said first; the person presses Make: two projects in their account, the
//             APIs turned on, a Gemini key in each (googlecloud.h), in a worker thread, a line per step
//   keys      each key made answers (a new key takes a moment to reach every part of Google)
//   done      her core started again with her keys (restartWanted)
//
// A refusal is said in Google's own words with what to do (the Cloud terms not accepted: Google Cloud's page opened for
// the person to accept them, then Try again). No secret reaches QML, the log or a progress line.
#pragma once
#include "googlecloud.h"
#include "googlefiles.h"
#include <QObject>
#include <QStringList>
#include <QVariantList>
#include <atomic>
#include <qqmlintegration.h>

class GoogleSignIn;
class QNetworkAccessManager;
class QQmlEngine;
class QJSEngine;
class QThread;
struct GoogleGranted;

class GoogleSetup : public QObject {
  Q_OBJECT
  QML_ELEMENT
  QML_SINGLETON
  Q_PROPERTY(bool available READ available NOTIFY changed)        // a profile's folder, and Nina's client in it
  Q_PROPERTY(QString why READ why NOTIFY changed)                 // not available: why
  Q_PROPERTY(QString step READ step NOTIFY changed)               // choose | signin | check | projects | keys | done
  Q_PROPERTY(bool busy READ busy NOTIFY changed)
  Q_PROPERTY(QVariantList services READ services NOTIFY changed)  // [{id, title, why, chosen, warn}]
  Q_PROPERTY(QString account READ account NOTIFY changed)
  Q_PROPERTY(QStringList missing READ missing NOTIFY changed)     // the chosen services Google did not allow (titles)
  Q_PROPERTY(QString plan READ plan NOTIFY changed)               // what Make will make, where
  Q_PROPERTY(QStringList lines READ lines NOTIFY changed)         // what was done, a line each
  Q_PROPERTY(QString problem READ problem NOTIFY changed)         // the last refusal, in Google's words
  Q_PROPERTY(QString hint READ hint NOTIFY changed)               // what to do about it
  Q_PROPERTY(bool terms READ terms NOTIFY changed)                // the refusal: Google Cloud's terms not accepted
  Q_PROPERTY(QString page READ page NOTIFY changed)               // Google's sign-in page open ("": none)
  Q_PROPERTY(bool inWindow READ inWindow NOTIFY changed)          // Google's pages shown in her window (a web view), not a browser
  Q_PROPERTY(QString shown READ shown NOTIFY changed)             // inWindow: the page her window shows now ("": none)
  Q_PROPERTY(bool browserKnown READ browserKnown NOTIFY changed)  // a system browser to switch to (a desktop's; a car: none)

public:
  static constexpr const char *NinaClientID = "398407533654-m2ajchvqjrk3ff8la1sekdlup4f9smg7.apps.googleusercontent.com";

  // not default-constructible: else QML makes one of its own (no profile) instead of asking create() for main's
  explicit GoogleSetup(QObject *parent);
  ~GoogleSetup() override;
  static void setInstance(GoogleSetup *s);
  static GoogleSetup *create(QQmlEngine *, QJSEngine *);

  void setHome(const QString &home); // the profile's folder ("": none, the setup is not available)
  void setBases(const GoogleBases &b) { bases_ = b; }
  void setWaits(const QList<int> &waits, int poll) { waits_ = waits; poll_ = poll; } // a test's: no real waits
  void setClientId(const QString &id) { clientId_ = id; } // a test's client
  // the user, 2026-12-24: "on the Nina car we don't have browser, so Nina Qt should use the OAuth way"; "can use web
  // view rendering anytime in Qt application. We already have it in the car image": Google's pages in her own window
  void setInWindow(bool on) { inWindow_ = on; emit changed(); }
  bool inWindow() const { return inWindow_; }
  QString shown() const { return shown_; }
  void setBrowserKnown(bool on) { browserKnown_ = on; emit changed(); }
  bool browserKnown() const { return browserKnown_; }

  bool available() const;
  QString why() const;
  QString step() const { return step_; }
  bool busy() const { return busy_; }
  QVariantList services() const;
  QString account() const { return account_; }
  QStringList missing() const { return missing_; }
  QString plan() const;
  QStringList lines() const { return lines_; }
  QString problem() const { return problem_; }
  QString hint() const { return hint_; }
  bool terms() const { return terms_; }
  QString page() const;

  QStringList chosen() const { return chosen_; }
  QStringList scopesAsked() const; // the chosen services' permissions, Google Cloud's and the account's

  // the setup: at its projects when a sign-in is kept in the profile (no sign-in again: the owner, 2026-12-24, "two-
  // factor and take too long"), else from its start (its choice as kept); FROMSTART: from its start always (Start over)
  Q_INVOKABLE void open(bool fromStart = false);
  Q_INVOKABLE void choose(const QString &id, bool on);
  Q_INVOKABLE void signIn();
  Q_INVOKABLE void openPage();             // Google's sign-in page again (a tab closed)
  Q_INVOKABLE void cancel();
  Q_INVOKABLE void goOn();                 // past the check, without what was not allowed
  Q_INVOKABLE void make();                 // the projects and keys: the person's yes
  Q_INVOKABLE void openTerms();            // Google Cloud's page, its terms to accept
  Q_INVOKABLE void restartHer();           // done: her core again, with her keys
  Q_INVOKABLE void closePage();            // the page her window shows, closed (the person's Back)
  Q_INVOKABLE void openLink(const QString &url); // a link in a refusal (Google's https only): where her setup opens pages
  Q_INVOKABLE void useBrowser();           // Google's pages in the system's browser from now (Google turned the view away)

signals:
  void changed();
  void restartWanted();
  void opened(const QString &url);         // a page opened in the browser (Google's)

private:
  void go(const QString &step);
  void fail(const QString &problem, const QString &hint, bool terms = false);
  void granted(const GoogleGranted &g);
  void provisioned(bool ok, const Provisioned &p, const GoogleError &e, const QString &access);
  void checkKeys();
  void keysChecked(const QString &problem);
  void browse(const QString &url);
  void keepChoice();
  QString title(const QString &id) const;

  GoogleFiles files_;
  GoogleBases bases_ = GoogleBases::fromEnvironment();
  QList<int> waits_{2000, 5000, 10000, 20000, 30000};
  int poll_ = 1000;
  QString clientId_ = NinaClientID;
  bool inWindow_ = false;
  bool browserKnown_ = true;
  QString shown_;
  QNetworkAccessManager *nam_;
  GoogleSignIn *signin_;
  QThread *worker_ = nullptr;
  std::atomic<bool> stop_{false};
  QString step_ = "choose", account_, problem_, hint_, access_;
  QStringList chosen_, missing_, lines_, granted_;
  bool busy_ = false, terms_ = false, goOn_ = false;
};
