// googlecloud.h: what her Google setup asks of Google once the person has signed in. With the person's access token
// (the cloud-platform scope) it finds or makes two projects in the person's own account, one for her voice (Gemini
// Live) and one for her tasks (Gemini Flash, and the Google APIs the person's services need), so every quota is the
// person's and nobody's is Nina's; it turns on the APIs and makes a Gemini key in each, restricted to the Gemini API
// (and YouTube's key in the tasks project, when chosen). A second run finds them again (the projects by their label
// nina=voice / nina=tasks, or by the ids remembered; the keys by their names): nothing is made twice. The same
// projects, labels and key names as nina-live's setup, so either finds what the other made.
//
//   cloudresourcemanager  GET  v3/projects/ID | v3/projects:search?query=labels.nina:ROLE
//                         POST v3/projects {projectId, displayName, labels}             → an operation, polled
//   serviceusage          POST v1/projects/ID/services:batchEnable {serviceIds}          → an operation, polled
//   apikeys               GET  v2/projects/ID/locations/global/keys, …/keys/K/keyString
//                         POST v2/projects/ID/locations/global/keys {displayName, restrictions} → an operation, polled
//
// Synchronous (each call waits in a local event loop): it runs in a worker thread. What was just made settles at Google
// for a while: a 403, 404, 429 or 5xx is tried again after the next of `waits`; a real refusal (the Cloud terms not
// accepted, a scope missing, a bad request) ends the run at once with Google's own words. No key, token or secret is
// logged or put in a progress line.
#pragma once
#include <QByteArray>
#include <QJsonObject>
#include <QList>
#include <QMap>
#include <QPair>
#include <QString>
#include <QStringList>
#include <QUrl>
#include <atomic>
#include <functional>

class QNetworkAccessManager;

QByteArray form(const QList<QPair<QString, QString>> &kv); // a form body, every value percent-encoded

// GoogleBases: Google's endpoints (a test's or a spec's fake: one base, a path per service)
struct GoogleBases {
  QString auth, token, crm, serviceusage, apikeys, gemini, youtube;
  static GoogleBases google();
  static GoogleBases fake(const QString &base); // base/auth, base/token, base/crm, base/serviceusage, …
  static GoogleBases fromEnvironment();         // NINA_GOOGLE_FAKE=http://127.0.0.1:PORT: fake(it); else google()
};

struct GoogleReply {
  int status = 0;       // 0: no answer (net, a timeout, cancelled)
  QByteArray body;
  QString netError;
  QJsonObject json() const;
  bool ok() const { return status >= 200 && status < 300; }
};

// GoogleError: a refusal as Google says it (or why there was no answer)
struct GoogleError {
  QString what;          // what was being done ("the voice project")
  int status = 0;
  QString code, message, reason; // google.rpc status (FAILED_PRECONDITION), its message, ErrorInfo's reason
  QStringList violations;        // PreconditionFailure's types (TOS: the Cloud terms not accepted)
  bool cancelled = false;

  static GoogleError of(const GoogleReply &r);
  bool terms() const { return violations.contains("TOS") || reason == "TOS"; }
  bool userProjectRefused() const;
  bool settling() const;      // tried again after a wait: what was just made has not reached every part of Google
  QString words() const;      // for the person: what, and Google's own words
};

class GoogleHttp {
public:
  GoogleHttp(QNetworkAccessManager *nam, const std::atomic<bool> *cancel = nullptr) : nam_(nam), cancel_(cancel) {}
  GoogleReply call(const QByteArray &verb, const QUrl &url, const QByteArray &body = {},
                   const QList<QPair<QByteArray, QByteArray>> &headers = {}, const QByteArray &type = "application/json",
                   int timeoutMs = 60000);
  bool sleep(int ms); // false: cancelled
  bool cancelled() const { return cancel_ && cancel_->load(); }
private:
  QNetworkAccessManager *nam_;
  const std::atomic<bool> *cancel_;
};

// what her setup asks for
struct ProvisionAsk {
  QString accessToken;
  bool voice = true;              // her voice's own project and key (else her tasks' key alone)
  bool youtube = false;           // YouTube's key in the tasks project
  QStringList tasksApis;          // the APIs her chosen services need, in the tasks project
  QMap<QString, QString> known;   // role → project id (remembered from a run before)
};

struct Provisioned {
  QString voiceProject, tasksProject, voiceKey, tasksKey, youtubeKey;
  QStringList made; // the projects made by this run (found ones are not)
};

class GoogleCloud {
public:
  static constexpr const char *VoiceKeyName = "Nina (voice)";
  static constexpr const char *TasksKeyName = "Nina (tasks)";
  static constexpr const char *YouTubeKeyName = "Nina (YouTube)";
  static constexpr const char *Gemini = "generativelanguage.googleapis.com";
  static constexpr const char *YouTube = "youtube.googleapis.com";

  GoogleCloud(QNetworkAccessManager *nam, const GoogleBases &bases, const std::atomic<bool> *cancel = nullptr)
      : http_(nam, cancel), b_(bases) {}

  QList<int> waits{2000, 5000, 10000, 20000, 30000}; // ms before each try again of a settling call
  int poll = 1000;                                    // ms between an operation's polls
  int pollFor = 300000;                               // ms an operation is waited for
  std::function<void(const QString &)> progress;      // one line per step (no secret in it)
  std::function<void(const QString &role, const QString &id)> remember; // a project found or made: kept at once

  bool run(const ProvisionAsk &ask, Provisioned *out, GoogleError *err);
  // checkKey: KEY answers on SERVICE (Gemini: a model list; YouTube: its language list, one unit of quota)
  bool checkKey(const QString &service, const QString &key, GoogleError *err);
  // refresh: an access token for the token file's refresh token (a setup run again later, without a sign-in)
  bool refresh(const QString &clientId, const QString &secret, const QString &refreshToken, QString *access,
               GoogleError *err);

private:
  struct Project { QString id, name, created; };
  bool send(const QString &what, const QByteArray &verb, const QUrl &url, const QJsonObject *body,
            const QString &project, QJsonObject *out, GoogleError *err, bool settle = true);
  bool waitOp(const QString &what, const QString &base, const QJsonObject &op, QJsonObject *response, GoogleError *err);
  bool ensureProject(const QString &role, const QString &display, const QString &known, const QString &keyName,
                     Project *p, bool *made, GoogleError *err);
  bool enable(const QString &what, const QString &project, QStringList ids, GoogleError *err);
  bool key(const QString &what, const QString &project, const QString &name, const QString &target, QString *keyString,
           GoogleError *err);
  bool hasKey(const QString &project, const QString &name);
  void say(const QString &s) { if (progress) progress(s); }

  GoogleHttp http_;
  GoogleBases b_;
  QString token_;
};
