#include "googlecloud.h"
#include <QEventLoop>
#include <QJsonArray>
#include <QJsonDocument>
#include <QNetworkAccessManager>
#include <QNetworkReply>
#include <QNetworkRequest>
#include <QRandomGenerator>
#include <QTimer>
#include <QUrlQuery>

// form: an application/x-www-form-urlencoded body (every value percent-encoded: a "+" in a token stays a "+")
QByteArray form(const QList<QPair<QString, QString>> &kv) {
  QByteArray out;
  for (const auto &p : kv) {
    if (!out.isEmpty()) out += '&';
    out += QUrl::toPercentEncoding(p.first) + '=' + QUrl::toPercentEncoding(p.second);
  }
  return out;
}

GoogleBases GoogleBases::google() {
  return {"https://accounts.google.com/o/oauth2/v2/auth", "https://oauth2.googleapis.com/token",
          "https://cloudresourcemanager.googleapis.com", "https://serviceusage.googleapis.com",
          "https://apikeys.googleapis.com", "https://generativelanguage.googleapis.com", "https://www.googleapis.com"};
}

GoogleBases GoogleBases::fake(const QString &base) {
  return {base + "/auth", base + "/token", base + "/crm", base + "/serviceusage", base + "/apikeys", base + "/gemini",
          base + "/youtube"};
}

GoogleBases GoogleBases::fromEnvironment() {
  const QString f = qEnvironmentVariable("NINA_GOOGLE_FAKE");
  return f.isEmpty() ? google() : fake(f);
}

QJsonObject GoogleReply::json() const { return QJsonDocument::fromJson(body).object(); }

GoogleError GoogleError::of(const GoogleReply &r) {
  GoogleError e;
  e.status = r.status;
  if (r.status == 0) { e.message = r.netError.isEmpty() ? QStringLiteral("no answer") : r.netError; return e; }
  const QJsonObject o = r.json();
  const QJsonValue ev = o.value("error");
  if (ev.isString()) { // the OAuth token endpoint's form: {"error": "invalid_grant", "error_description": "…"}
    e.code = ev.toString();
    e.message = o.value("error_description").toString();
    return e;
  }
  const QJsonObject err = ev.toObject();
  e.code = err.value("status").toString();
  e.message = err.value("message").toString();
  for (const QJsonValue &d : err.value("details").toArray()) {
    const QJsonObject x = d.toObject();
    if (e.reason.isEmpty()) e.reason = x.value("reason").toString();
    for (const QJsonValue &v : x.value("violations").toArray()) {
      const QString t = v.toObject().value("type").toString();
      if (!t.isEmpty()) e.violations << t;
    }
  }
  if (e.message.isEmpty()) e.message = QString::fromUtf8(r.body.left(200));
  return e;
}

// the person's project cannot carry the call's quota yet: Google refused x-goog-user-project (USER_PROJECT_DENIED), its
// owner's serviceusage.services.use has not propagated ("Caller does not have required permission to use project X"), or
// its Service Usage API is not on (SERVICE_DISABLED: "Service Usage API has not been used in project X before or it is
// disabled"; the owner's setup, 2026-12-24, stopped there): the call goes again on the sign-in client's quota, as
// nina-live's setup does (setup/google/projects.go UserProjectRefused)
bool GoogleError::userProjectRefused() const {
  if (reason == "USER_PROJECT_DENIED") return true;
  if (status != 403) return false;
  return message.contains("x-goog-user-project") || message.contains("serviceusage.services.use") ||
         (reason == "SERVICE_DISABLED" && message.contains("serviceusage", Qt::CaseInsensitive)) ||
         message.contains("Service Usage API has not been used");
}

bool GoogleError::settling() const {
  if (cancelled || terms()) return false;
  static const QStringList refused{"ACCESS_TOKEN_SCOPE_INSUFFICIENT", "BILLING_DISABLED", "USER_PROJECT_DENIED",
                                   "CREDENTIALS_MISSING", "ACCESS_TOKEN_EXPIRED"};
  if (refused.contains(reason)) return false;
  return status == 0 || status == 403 || status == 404 || status == 429 || status >= 500;
}

QString GoogleError::words() const {
  if (cancelled) return QStringLiteral("stopped");
  QString w = what.isEmpty() ? QString() : what + ": ";
  if (status == 0) return w + "Google did not answer (" + message + ")";
  w += QString("Google refused (%1%2)").arg(status).arg(code.isEmpty() ? QString() : " " + code);
  if (!message.isEmpty()) w += ": " + (message.size() > 300 ? message.left(300) + "…" : message);
  return w;
}

GoogleReply GoogleHttp::call(const QByteArray &verb, const QUrl &url, const QByteArray &body,
                             const QList<QPair<QByteArray, QByteArray>> &headers, const QByteArray &type, int timeoutMs) {
  GoogleReply out;
  if (cancelled()) { out.netError = "cancelled"; return out; }
  QNetworkRequest req(url);
  for (const auto &h : headers) req.setRawHeader(h.first, h.second);
  if (!body.isEmpty() || verb == "POST") req.setHeader(QNetworkRequest::ContentTypeHeader, type);
  QNetworkReply *r = nam_->sendCustomRequest(req, verb, body);
  QEventLoop loop;
  QTimer limit, watch;
  limit.setSingleShot(true);
  QObject::connect(r, &QNetworkReply::finished, &loop, &QEventLoop::quit);
  QObject::connect(&limit, &QTimer::timeout, &loop, &QEventLoop::quit);
  QObject::connect(&watch, &QTimer::timeout, &loop, [&] { if (cancelled()) loop.quit(); });
  limit.start(timeoutMs);
  watch.start(100);
  if (!r->isFinished()) loop.exec();
  if (!r->isFinished()) {
    out.netError = cancelled() ? QStringLiteral("cancelled") : QString("no answer in %1 s").arg(timeoutMs / 1000);
    r->abort();
  } else {
    out.status = r->attribute(QNetworkRequest::HttpStatusCodeAttribute).toInt();
    out.body = r->readAll();
    if (out.status == 0) out.netError = r->errorString();
  }
  r->deleteLater();
  return out;
}

bool GoogleHttp::sleep(int ms) {
  if (ms <= 0) return !cancelled();
  QEventLoop loop;
  QTimer t, watch;
  t.setSingleShot(true);
  QObject::connect(&t, &QTimer::timeout, &loop, &QEventLoop::quit);
  QObject::connect(&watch, &QTimer::timeout, &loop, [&] { if (cancelled()) loop.quit(); });
  t.start(ms);
  watch.start(100);
  loop.exec();
  return !cancelled();
}

bool GoogleCloud::send(const QString &what, const QByteArray &verb, const QUrl &url, const QJsonObject *body,
                       const QString &project, QJsonObject *out, GoogleError *err, bool settle) {
  bool asUser = !project.isEmpty(); // on the person's project's quota; refused (not allowed yet): the client's
  for (int i = 0;; ++i) {
    QList<QPair<QByteArray, QByteArray>> h{{"Authorization", "Bearer " + token_.toUtf8()}};
    if (asUser) h.append({"x-goog-user-project", project.toUtf8()});
    const GoogleReply r = http_.call(verb, url, body ? QJsonDocument(*body).toJson(QJsonDocument::Compact) : QByteArray(), h);
    if (r.ok()) { if (out) *out = r.json(); return true; }
    GoogleError e = GoogleError::of(r);
    e.what = what;
    e.cancelled = http_.cancelled();
    if (asUser && e.userProjectRefused()) { asUser = false; --i; continue; }
    if (!settle || !e.settling() || i >= waits.size()) { *err = e; return false; }
    if (!http_.sleep(waits[i])) { e.cancelled = true; *err = e; return false; }
  }
}

bool GoogleCloud::waitOp(const QString &what, const QString &base, const QJsonObject &op0, QJsonObject *response,
                         GoogleError *err) {
  QJsonObject op = op0;
  int waited = 0;
  while (!op.value("done").toBool()) {
    const QString name = op.value("name").toString();
    if (name.isEmpty()) { *err = {what, 0, {}, "Google's answer named no operation to wait for"}; return false; }
    if (waited >= pollFor) { *err = {what, 0, {}, QString("not done in %1 s").arg(pollFor / 1000)}; return false; }
    if (!http_.sleep(poll)) { err->what = what; err->cancelled = true; return false; }
    waited += poll;
    if (!send(what, "GET", QUrl(base + "/" + name), nullptr, {}, &op, err)) return false;
  }
  if (op.contains("error")) {
    GoogleReply r;
    r.status = 400;
    r.body = QJsonDocument(QJsonObject{{"error", op.value("error")}}).toJson();
    *err = GoogleError::of(r);
    err->status = op.value("error").toObject().value("code").toInt(400);
    err->what = what;
    return false;
  }
  if (response) *response = op.value("response").toObject();
  return true;
}

bool GoogleCloud::hasKey(const QString &project, const QString &name) {
  QJsonObject keys;
  GoogleError e;
  if (!send("its keys", "GET", QUrl(b_.apikeys + "/v2/projects/" + project + "/locations/global/keys"), nullptr, project,
            &keys, &e, false))
    return false;
  for (const QJsonValue &k : keys.value("keys").toArray())
    if (k.toObject().value("displayName").toString() == name && !k.toObject().contains("deleteTime")) return true;
  return false;
}

bool GoogleCloud::ensureProject(const QString &role, const QString &display, const QString &known,
                                const QString &keyName, Project *p, bool *made, GoogleError *err) {
  const QString what = "the " + role + " project";
  *made = false;
  const auto take = [p](const QJsonObject &o) {
    *p = {o.value("projectId").toString(), o.value("name").toString(), o.value("createTime").toString()};
  };
  if (!known.isEmpty()) { // asked for by id first: Google's search lags behind a project made a moment ago
    QJsonObject o;
    GoogleError e;
    if (send(what, "GET", QUrl(b_.crm + "/v3/projects/" + known), nullptr, {}, &o, &e, false) &&
        o.value("state").toString() == "ACTIVE") {
      take(o);
      return true;
    }
  }
  QUrl search(b_.crm + "/v3/projects:search");
  search.setQuery(QUrlQuery{{"query", "labels.nina:" + role}});
  QJsonObject found;
  if (!send(what, "GET", search, nullptr, {}, &found, err)) return false;
  QList<QJsonObject> active;
  for (const QJsonValue &v : found.value("projects").toArray())
    if (v.toObject().value("state").toString() == "ACTIVE") active << v.toObject();
  if (!active.isEmpty()) { // several (a run stopped half way, made again): the one with her key, else the oldest
    std::sort(active.begin(), active.end(), [](const QJsonObject &a, const QJsonObject &b) {
      return a.value("createTime").toString() < b.value("createTime").toString();
    });
    for (const QJsonObject &o : active)
      if (active.size() > 1 && hasKey(o.value("projectId").toString(), keyName)) { take(o); return true; }
    take(active.first());
    return true;
  }
  for (int tries = 0; tries < 3; ++tries) {
    const QString id = QString("nina-%1-%2").arg(role).arg(QRandomGenerator::system()->generate(), 8, 16, QChar('0'));
    const QJsonObject body{{"projectId", id}, {"displayName", display}, {"labels", QJsonObject{{"nina", role}}}};
    QJsonObject op;
    if (!send(what, "POST", QUrl(b_.crm + "/v3/projects"), &body, {}, &op, err)) {
      if (err->status == 409) continue; // the id is someone's already: another
      return false;
    }
    QJsonObject proj;
    if (!waitOp(what, b_.crm + "/v3", op, &proj, err)) return false;
    if (proj.value("projectId").toString().isEmpty()) proj.insert("projectId", id);
    take(proj);
    *made = true;
    return true;
  }
  *err = {what, 409, "ALREADY_EXISTS", "three project ids were taken already"};
  return false;
}

bool GoogleCloud::enable(const QString &what, const QString &project, QStringList ids, GoogleError *err) {
  ids.removeDuplicates();
  for (qsizetype i = 0; i < ids.size(); i += 20) { // batchEnable takes at most 20
    const QJsonObject body{{"serviceIds", QJsonArray::fromStringList(ids.mid(i, 20))}};
    QJsonObject op;
    if (!send(what, "POST", QUrl(b_.serviceusage + "/v1/projects/" + project + "/services:batchEnable"), &body, project,
              &op, err))
      return false;
    if (!waitOp(what, b_.serviceusage + "/v1", op, nullptr, err)) return false;
  }
  return true;
}

bool GoogleCloud::key(const QString &what, const QString &project, const QString &name, const QString &target,
                      QString *keyString, GoogleError *err) {
  const QString keys = b_.apikeys + "/v2/projects/" + project + "/locations/global/keys";
  QJsonObject list;
  if (!send(what, "GET", QUrl(keys), nullptr, project, &list, err)) return false;
  QString keyName;
  for (const QJsonValue &v : list.value("keys").toArray()) {
    const QJsonObject k = v.toObject();
    if (k.value("displayName").toString() == name && !k.contains("deleteTime")) { keyName = k.value("name").toString(); break; }
  }
  if (keyName.isEmpty()) {
    const QJsonObject body{{"displayName", name},
                           {"restrictions", QJsonObject{{"apiTargets", QJsonArray{QJsonObject{{"service", target}}}}}}};
    QJsonObject op, made;
    if (!send(what, "POST", QUrl(keys), &body, project, &op, err)) return false;
    if (!waitOp(what, b_.apikeys + "/v2", op, &made, err)) return false;
    *keyString = made.value("keyString").toString();
    if (!keyString->isEmpty()) return true;
    keyName = made.value("name").toString();
    if (keyName.isEmpty()) { *err = {what, 0, {}, "Google's answer named no key"}; return false; }
  }
  QJsonObject ks;
  if (!send(what, "GET", QUrl(b_.apikeys + "/v2/" + keyName + "/keyString"), nullptr, project, &ks, err)) return false;
  *keyString = ks.value("keyString").toString();
  if (keyString->isEmpty()) { *err = {what, 0, {}, "Google gave no key"}; return false; }
  return true;
}

bool GoogleCloud::run(const ProvisionAsk &ask, Provisioned *out, GoogleError *err) {
  token_ = ask.accessToken;
  Project voice, tasks;
  bool made = false;
  if (ask.voice) {
    say("Finding or making the project for her voice");
    if (!ensureProject("voice", "Nina voice", ask.known.value("voice"), VoiceKeyName, &voice, &made, err)) return false;
    if (remember) remember("voice", voice.id);
    if (made) out->made << voice.id;
    out->voiceProject = voice.id;
  }
  say("Finding or making the project for her tasks");
  if (!ensureProject("tasks", "Nina tasks", ask.known.value("tasks"), TasksKeyName, &tasks, &made, err)) return false;
  if (remember) remember("tasks", tasks.id);
  if (made) out->made << tasks.id;
  out->tasksProject = tasks.id;

  if (ask.voice) {
    say("Turning on Gemini in her voice's project");
    if (!enable("the voice project's APIs", voice.id, {Gemini, "apikeys.googleapis.com"}, err)) return false;
    say("Making her voice's key");
    if (!key("the voice key", voice.id, VoiceKeyName, Gemini, &out->voiceKey, err)) return false;
  }
  say("Turning on Gemini and your services in her tasks' project");
  QStringList apis{Gemini, "apikeys.googleapis.com"};
  apis << ask.tasksApis;
  if (ask.youtube) apis << YouTube;
  if (!enable("the tasks project's APIs", tasks.id, apis, err)) return false;
  say("Making her tasks' key");
  if (!key("the tasks key", tasks.id, TasksKeyName, Gemini, &out->tasksKey, err)) return false;
  if (ask.youtube) {
    say("Making her YouTube key");
    if (!key("the YouTube key", tasks.id, YouTubeKeyName, YouTube, &out->youtubeKey, err)) return false;
  }
  return true;
}

bool GoogleCloud::checkKey(const QString &service, const QString &key, GoogleError *err) {
  const bool yt = service == YouTube;
  const QUrl u(yt ? b_.youtube + "/youtube/v3/i18nLanguages?part=snippet&hl=en" : b_.gemini + "/v1beta/models?pageSize=1");
  const QString what = yt ? QStringLiteral("her YouTube key") : QStringLiteral("her Gemini key");
  for (int i = 0;; ++i) { // a key made a moment ago is refused until it has reached every part of Google
    const GoogleReply r = http_.call("GET", u, {}, {{"x-goog-api-key", key.toUtf8()}});
    if (r.ok()) return true;
    GoogleError e = GoogleError::of(r);
    e.what = what;
    e.cancelled = http_.cancelled();
    const bool young = r.status == 400 || r.status == 403 || e.settling();
    if (e.cancelled || !young || i >= waits.size()) { *err = e; return false; }
    if (!http_.sleep(waits[i])) { e.cancelled = true; *err = e; return false; }
  }
}

bool GoogleCloud::refresh(const QString &clientId, const QString &secret, const QString &refreshToken, QString *access,
                          GoogleError *err) {
  const GoogleReply r = http_.call("POST", QUrl(b_.token),
                                   form({{"client_id", clientId}, {"client_secret", secret},
                                         {"refresh_token", refreshToken}, {"grant_type", "refresh_token"}}),
                                   {}, "application/x-www-form-urlencoded");
  if (!r.ok()) { *err = GoogleError::of(r); err->what = "her sign-in"; return false; }
  *access = r.json().value("access_token").toString();
  if (access->isEmpty()) { *err = {"her sign-in", r.status, {}, "Google gave no access token"}; return false; }
  return true;
}
