// tst_google: her Google setup against a fake Google (an HTTP server in the test): the sign-in (PKCE S256, the state,
// offline and consent asked, the account from the id_token, what was granted), her projects and keys (made, found
// again, a settling refusal tried again, the Cloud terms refused at once), her files (0600, .prev kept, the token's
// other fields kept), and the setup's steps end to end. No secret is ever in the log.
#include "googlecloud.h"
#include "googlefiles.h"
#include "googlesetup.h"
#include "googlesignin.h"
#include <QCryptographicHash>
#include <QDir>
#include <QFile>
#include <QFileInfo>
#include <QJsonArray>
#include <QJsonDocument>
#include <QJsonObject>
#include <QNetworkAccessManager>
#include <QNetworkReply>
#include <QSignalSpy>
#include <QTcpServer>
#include <QTcpSocket>
#include <QTemporaryDir>
#include <QTest>
#include <QUrlQuery>

namespace {
QStringList logged;
void keep(QtMsgType, const QMessageLogContext &, const QString &m) {
  logged << m;
  fprintf(stderr, "  log: %s\n", qPrintable(m.left(160))); // seen in the test's output (the secrets checked absent)
}

const QString ClientId = "test-client.apps.googleusercontent.com", Secret = "test-secret-5ecr3t",
              Refresh = "1//fake-refresh+tok/en", Access = "ya29.fake-access";
const QString Auth = "https://www.googleapis.com/auth/";

QByteArray b64url(const QByteArray &b) { return b.toBase64(QByteArray::Base64UrlEncoding | QByteArray::OmitTrailingEquals); }

// FakeGoogle: Google's endpoints as her setup calls them, one connection a request
class FakeGoogle : public QObject {
public:
  QTcpServer server;
  QString base() const { return QString("http://127.0.0.1:%1").arg(server.serverPort()); }
  // what was asked
  QString challenge, nonce, grantScopes = "openid " + Auth + "userinfo.email " + Auth + "cloud-platform " + Auth +
                                          "calendar.events " + Auth + "calendar.calendarlist.readonly " + Auth + "tasks";
  QList<QUrlQuery> tokenForms;
  int creates = 0, keyCreates = 0, enable403 = 0, gemini400 = 0, n = 100;
  bool tos = false;
  bool usageOff = false; // the person's new project: its Service Usage API not on (the owner's setup, 2026-12-24)
  QMap<QString, QJsonObject> projects;
  QMap<QString, QStringList> enabled;
  QMap<QString, QList<QJsonObject>> keys;
  QMap<QString, QJsonObject> ops;
  QStringList userProjects;

  FakeGoogle() {
    server.listen(QHostAddress::LocalHost, 0);
    connect(&server, &QTcpServer::newConnection, this, [this] {
      while (QTcpSocket *s = server.nextPendingConnection()) {
        auto *buf = new QByteArray;
        connect(s, &QTcpSocket::disconnected, s, [s, buf] { delete buf; s->deleteLater(); });
        connect(s, &QTcpSocket::readyRead, s, [this, s, buf] {
          buf->append(s->readAll());
          const qsizetype end = buf->indexOf("\r\n\r\n");
          if (end < 0) return;
          const QList<QByteArray> lines = buf->left(end).split('\n');
          QMap<QByteArray, QByteArray> h;
          for (qsizetype i = 1; i < lines.size(); ++i) {
            const qsizetype c = lines[i].indexOf(':');
            if (c > 0) h.insert(lines[i].left(c).trimmed().toLower(), lines[i].mid(c + 1).trimmed());
          }
          const qsizetype len = h.value("content-length", "0").toLongLong();
          if (buf->size() < end + 4 + len) return;
          const QList<QByteArray> first = lines[0].trimmed().split(' ');
          const QByteArray body = buf->mid(end + 4, len);
          int status = 200;
          const QJsonObject out = route(first.value(0), QUrl(QString::fromUtf8(first.value(1))), h, body, &status);
          const QByteArray b = QJsonDocument(out).toJson(QJsonDocument::Compact);
          s->write("HTTP/1.1 " + QByteArray::number(status) + " X\r\nContent-Type: application/json\r\nContent-Length: " +
                   QByteArray::number(b.size()) + "\r\nConnection: close\r\n\r\n" + b);
          s->disconnectFromHost();
        });
      }
    });
  }

  static QJsonObject err(int code, const QString &status, const QString &msg, const QJsonArray &details = {}) {
    return QJsonObject{{"error", QJsonObject{{"code", code}, {"status", status}, {"message", msg}, {"details", details}}}};
  }
  QJsonObject op(const QString &kind, const QJsonObject &response) {
    const QString name = QString("operations/%1.%2").arg(kind).arg(++n);
    ops.insert(name, QJsonObject{{"name", name}, {"done", true}, {"response", response}});
    return QJsonObject{{"name", name}, {"done", false}};
  }

  QJsonObject route(const QByteArray &verb, const QUrl &u, const QMap<QByteArray, QByteArray> &h, const QByteArray &body,
                    int *status) {
    const QString p = u.path();
    const QJsonObject in = QJsonDocument::fromJson(body).object();
    if (h.contains("x-goog-user-project")) userProjects << QString::fromUtf8(h.value("x-goog-user-project"));
    const QString bearer = QString::fromUtf8(h.value("authorization"));
    if (p == "/token") {
      const QUrlQuery f(QString::fromUtf8(body));
      tokenForms << f;
      if (f.queryItemValue("client_id") != ClientId || f.queryItemValue("client_secret", QUrl::FullyDecoded) != Secret) {
        *status = 401; return QJsonObject{{"error", "invalid_client"}};
      }
      if (f.queryItemValue("grant_type") == "refresh_token") {
        if (f.queryItemValue("refresh_token", QUrl::FullyDecoded) != Refresh) { *status = 400; return QJsonObject{{"error", "invalid_grant"}}; }
        return QJsonObject{{"access_token", "ya29.refreshed"}, {"expires_in", 3599}, {"token_type", "Bearer"}};
      }
      const QByteArray verifier = f.queryItemValue("code_verifier", QUrl::FullyDecoded).toUtf8();
      if (f.queryItemValue("code") != "the-code" || b64url(QCryptographicHash::hash(verifier, QCryptographicHash::Sha256)) != challenge.toUtf8()) {
        *status = 400; return QJsonObject{{"error", "invalid_grant"}, {"error_description", "code or verifier"}};
      }
      QJsonObject claims{{"email", "ada@example.org"}, {"sub", "1"}, {"aud", ClientId}, {"iss", "https://accounts.google.com"}};
      if (!nonce.isEmpty()) claims.insert("nonce", nonce);
      const QByteArray idt = b64url("{\"alg\":\"none\"}") + "." + b64url(QJsonDocument(claims).toJson(QJsonDocument::Compact)) + ".sig";
      return QJsonObject{{"access_token", Access}, {"refresh_token", Refresh}, {"expires_in", 3599}, {"token_type", "Bearer"},
                         {"scope", grantScopes}, {"id_token", QString::fromLatin1(idt)}};
    }
    if (p.startsWith("/crm/") || p.startsWith("/serviceusage/") || p.startsWith("/apikeys/")) {
      if (!bearer.startsWith("Bearer ya29.")) { *status = 401; return err(401, "UNAUTHENTICATED", "no token"); }
    }
    if (p.startsWith("/crm/v3/operations/") || p.startsWith("/serviceusage/v1/operations/") || p.startsWith("/apikeys/v2/operations/")) {
      const QString name = p.mid(p.indexOf("operations/"));
      return ops.value(name, err(404, "NOT_FOUND", "no such operation"));
    }
    if (p == "/crm/v3/projects:search") {
      const QString role = QUrlQuery(u).queryItemValue("query").section(':', 1);
      QJsonArray found;
      for (const QJsonObject &o : projects)
        if (o.value("labels").toObject().value("nina").toString() == role) found << o;
      return QJsonObject{{"projects", found}};
    }
    if (p.startsWith("/crm/v3/projects/") && verb == "GET") {
      const QString id = p.section('/', 4);
      if (!projects.contains(id)) { *status = 403; return err(403, "PERMISSION_DENIED", "not yours or none"); }
      return projects.value(id);
    }
    if (p == "/crm/v3/projects" && verb == "POST") {
      ++creates;
      if (tos) {
        *status = 400;
        return err(400, "FAILED_PRECONDITION", "Callers must accept Terms of Service",
                   {QJsonObject{{"@type", "type.googleapis.com/google.rpc.PreconditionFailure"},
                                {"violations", QJsonArray{QJsonObject{{"type", "TOS"}}}}}});
      }
      QJsonObject proj = in;
      proj.insert("name", QString("projects/%1").arg(++n));
      proj.insert("state", "ACTIVE");
      proj.insert("createTime", QString("2026-12-22T10:%1:00Z").arg(n % 60, 2, 10, QChar('0')));
      projects.insert(in.value("projectId").toString(), proj);
      return op("cp", proj);
    }
    if (p.startsWith("/serviceusage/v1/projects/") && p.endsWith("/services:batchEnable")) {
      if (enable403 > 0) { --enable403; *status = 403; return err(403, "PERMISSION_DENIED", "project not ready yet"); }
      const QString id = p.section('/', 4, 4);
      if (usageOff && h.contains("x-goog-user-project")) {
        *status = 403;
        return err(403, "PERMISSION_DENIED", "Service Usage API has not been used in project " + id + " before or it is disabled. "
                   "Enable it by visiting https://console.developers.google.com/apis/api/serviceusage.googleapis.com/overview?project=" +
                   id + " then retry.", QJsonArray{QJsonObject{{"@type", "type.googleapis.com/google.rpc.ErrorInfo"},
                                                               {"reason", "SERVICE_DISABLED"}, {"domain", "googleapis.com"}}});
      }
      for (const QJsonValue &v : in.value("serviceIds").toArray()) enabled[id] << v.toString();
      return op("acf", QJsonObject{});
    }
    if (p.startsWith("/apikeys/v2/projects/") && p.endsWith("/locations/global/keys")) {
      const QString id = p.section('/', 4, 4);
      if (verb == "GET") {
        QJsonArray ks;
        for (QJsonObject k : keys.value(id)) { k.remove("keyString"); ks << k; }
        return QJsonObject{{"keys", ks}};
      }
      ++keyCreates;
      const QString name = QString("projects/%1/locations/global/keys/k%2").arg(id).arg(++n);
      QJsonObject k = in;
      k.insert("name", name);
      k.insert("keyString", QString("AIza-fake-%1-%2").arg(id).arg(n));
      keys[id] << k;
      return op("akmf", k);
    }
    if (p.startsWith("/apikeys/v2/projects/") && p.endsWith("/keyString")) {
      const QString name = p.mid(QString("/apikeys/v2/").size()).chopped(QString("/keyString").size());
      for (const auto &list : keys)
        for (const QJsonObject &k : list)
          if (k.value("name").toString() == name) return QJsonObject{{"keyString", k.value("keyString")}};
      *status = 404;
      return err(404, "NOT_FOUND", "no key");
    }
    if (p == "/gemini/v1beta/models" || p == "/youtube/youtube/v3/i18nLanguages") {
      if (gemini400 > 0) { --gemini400; *status = 400; return err(400, "INVALID_ARGUMENT", "API key not valid"); }
      const QString k = QString::fromUtf8(h.value("x-goog-api-key"));
      for (const auto &list : keys)
        for (const QJsonObject &x : list)
          if (x.value("keyString").toString() == k) return QJsonObject{{"models", QJsonArray{}}};
      *status = 400;
      return err(400, "INVALID_ARGUMENT", "API key not valid");
    }
    *status = 404;
    return err(404, "NOT_FOUND", "fake: " + QString::fromUtf8(verb) + " " + p);
  }
};

// drive: Google's page "answered" as a browser would after the person allowed: the redirect with its code and state
void drive(FakeGoogle &g, const QUrl &page, const QString &state = {}, const QString &error = {}, int *browser = nullptr) {
  const QUrlQuery q(page);
  g.challenge = q.queryItemValue("code_challenge");
  g.nonce = q.queryItemValue("nonce");
  QUrl back(q.queryItemValue("redirect_uri", QUrl::FullyDecoded));
  QUrlQuery r;
  if (error.isEmpty()) r.addQueryItem("code", "the-code"); else r.addQueryItem("error", error);
  r.addQueryItem("state", state.isEmpty() ? q.queryItemValue("state") : state);
  back.setQuery(r);
  static QNetworkAccessManager nam;
  QNetworkReply *rep = nam.get(QNetworkRequest(back));
  QObject::connect(rep, &QNetworkReply::finished, rep, [rep, browser] {
    if (browser) *browser = rep->attribute(QNetworkRequest::HttpStatusCodeAttribute).toInt(); // the person's tab
    rep->deleteLater();
  });
}

QByteArray clientJson() {
  return QJsonDocument(QJsonObject{{"installed", QJsonObject{{"client_id", ClientId}, {"client_secret", Secret}}}}).toJson();
}

bool clean(const QStringList &log) {
  for (const QString &m : log)
    for (const QString &s : {Secret, Refresh, Access, QString("AIza-fake"), QString("ya29.refreshed")})
      if (m.contains(s)) { qCritical() << "a secret in the log:" << m.left(80); return false; }
  return true;
}
} // namespace

class TstGoogle : public QObject {
  Q_OBJECT
private slots:
  void initTestCase() {
    qputenv("NINA_QT_OPEN_LOG", "1");
    qInstallMessageHandler(keep);
  }

  void filesAreTheOwnersAndKeepWhatTheyReplace() {
    QTemporaryDir d;
    const QString p = d.path() + "/a/b/secret.key";
    QVERIFY(GoogleFiles::writeSecret(p, "one\n"));
    QCOMPARE(QFileInfo(p).permissions() & 0x0777, QFileDevice::ReadUser | QFileDevice::WriteUser);
    QCOMPARE(QFileInfo(d.path() + "/a/b").permissions() & 0x0777, QFileDevice::ReadUser | QFileDevice::WriteUser | QFileDevice::ExeUser);
    QCOMPARE(QFileInfo(d.path() + "/a").permissions() & 0x0077, QFileDevice::Permissions{});
    QVERIFY(GoogleFiles::writeSecret(p, "one\n"));
    QVERIFY(!QFileInfo::exists(p + ".prev")); // the same: nothing kept beside it
    QVERIFY(GoogleFiles::writeSecret(p, "two\n"));
    QCOMPARE(GoogleFiles::readKey(p), QString("two"));
    QCOMPARE(GoogleFiles::readKey(p + ".prev"), QString("one"));
    QCOMPARE(QFileInfo(p + ".prev").permissions() & 0x0077, QFileDevice::Permissions{});
    QVERIFY(GoogleFiles::writeSecret(d.path() + "/env", "# a comment\nOPENROUTER_API_KEY=\"sk-x\"\n"));
    QCOMPARE(GoogleFiles::readKey(d.path() + "/env"), QString("sk-x"));
  }

  void theTokenKeepsWhatItDoesNotKnow() {
    QTemporaryDir d;
    const QString p = d.path() + "/google-token.json";
    QVERIFY(GoogleFiles::writeSecret(p, R"({"client_id":"c","client_secret":"s","refresh_token":"r","source":"x","future":{"a":1},"projects":{"tasks":"nina-tasks-1"}})"));
    GoogleToken t = GoogleToken::read(p);
    QVERIFY(t.ok());
    QCOMPARE(t.projects.value("tasks"), QString("nina-tasks-1"));
    t.quotaProject = "nina-tasks-1";
    t.projects.insert("voice", "nina-voice-2");
    const QJsonObject o = QJsonDocument::fromJson(t.json()).object();
    QCOMPARE(o.value("source").toString(), QString("x"));
    QCOMPARE(o.value("future").toObject().value("a").toInt(), 1);
    QCOMPARE(o.value("quota_project").toString(), QString("nina-tasks-1"));
    QCOMPARE(o.value("projects").toObject().value("voice").toString(), QString("nina-voice-2"));
  }

  void theClientIsNinasOwn() {
    QTemporaryDir d;
    QFile f(d.path() + "/c.json");
    QVERIFY(f.open(QIODevice::WriteOnly));
    f.write(clientJson());
    f.close();
    QVERIFY(GoogleClient::find({d.path() + "/none.json", f.fileName()}, ClientId).ok());
    QVERIFY(!GoogleClient::find({f.fileName()}, "another.apps.googleusercontent.com").ok());
  }

  // the sign-in: PKCE S256 (the verifier sent with the code hashes to the challenge the page carried), offline,
  // consent, the account from the id_token, what Google granted
  void aSignInWithPkce() {
    logged.clear();
    FakeGoogle g;
    QNetworkAccessManager nam;
    GoogleSignIn s(&nam);
    QSignalSpy ok(&s, &GoogleSignIn::signedIn), bad(&s, &GoogleSignIn::failed);
    QUrl page;
    connect(&s, &GoogleSignIn::browse, this, [&](const QUrl &u) { page = u; });
    s.start({ClientId, Secret}, {"openid", "email", Auth + "cloud-platform", Auth + "tasks"}, GoogleBases::fake(g.base()));
    QTRY_VERIFY(!page.isEmpty());
    const QUrlQuery q(page);
    QCOMPARE(page.toString(QUrl::RemoveQuery), g.base() + "/auth");
    QCOMPARE(q.queryItemValue("code_challenge_method"), QString("S256"));
    QCOMPARE(q.queryItemValue("access_type"), QString("offline"));
    QVERIFY(q.queryItemValue("prompt", QUrl::FullyDecoded).contains("consent"));
    QCOMPARE(q.queryItemValue("include_granted_scopes"), QString("true"));
    QVERIFY(q.queryItemValue("scope", QUrl::FullyDecoded).contains(Auth + "cloud-platform"));
    QVERIFY(q.queryItemValue("redirect_uri", QUrl::FullyDecoded).startsWith("http://127.0.0.1:"));
    QVERIFY(!q.hasQueryItem("client_secret")); // never in the page's address
    drive(g, page);
    QTRY_COMPARE_WITH_TIMEOUT(ok.size() + bad.size(), 1, 5000);
    QCOMPARE(bad.size(), 0);
    const GoogleGranted got = ok.at(0).at(0).value<GoogleGranted>();
    QCOMPARE(got.refresh, Refresh);
    QCOMPARE(got.access, Access);
    QCOMPARE(got.account, QString("ada@example.org"));
    QVERIFY(got.scopes.contains(Auth + "cloud-platform"));
    QCOMPARE(g.tokenForms.size(), 1);
    QCOMPARE(g.tokenForms[0].queryItemValue("grant_type"), QString("authorization_code"));
    QVERIFY(clean(logged));
  }

  // CONTROL: an answer without this sign-in's state is refused, and no code is exchanged
  void anAnswerNotThisSignInsIsRefused() {
    FakeGoogle g;
    QNetworkAccessManager nam;
    GoogleSignIn s(&nam);
    QSignalSpy ok(&s, &GoogleSignIn::signedIn), bad(&s, &GoogleSignIn::failed);
    QUrl page;
    connect(&s, &GoogleSignIn::browse, this, [&](const QUrl &u) { page = u; });
    s.start({ClientId, Secret}, {"openid", "email"}, GoogleBases::fake(g.base()));
    QTRY_VERIFY(!page.isEmpty());
    int browser = -1;
    drive(g, page, "not-the-state", {}, &browser);
    QTRY_VERIFY(browser != -1);
    QCOMPARE(browser, 200); // the person's tab gets a page, not a broken connection
    QTest::qWait(300);
    QCOMPARE(ok.size(), 0);
    QCOMPARE(g.tokenForms.size(), 0);
  }

  void aDeclineIsSaid() {
    FakeGoogle g;
    QNetworkAccessManager nam;
    GoogleSignIn s(&nam);
    QSignalSpy bad(&s, &GoogleSignIn::failed);
    QUrl page;
    connect(&s, &GoogleSignIn::browse, this, [&](const QUrl &u) { page = u; });
    s.start({ClientId, Secret}, {"openid"}, GoogleBases::fake(g.base()));
    QTRY_VERIFY(!page.isEmpty());
    int browser = -1;
    drive(g, page, {}, "access_denied", &browser);
    QTRY_COMPARE_WITH_TIMEOUT(bad.size(), 1, 5000);
    QTRY_VERIFY(browser != -1);
    QCOMPARE(browser, 200); // the person's tab gets a page, not a broken connection
    QVERIFY2(bad.at(0).at(0).toString().contains("did not allow"), qPrintable(bad.at(0).at(0).toString()));
  }

  // her projects and keys: two projects (labelled), the APIs on, a key each restricted to its API; a run again finds
  // them all (nothing made twice); a settling 403 tried again
  void herProjectsAndKeysMadeThenFoundAgain() {
    logged.clear();
    FakeGoogle g;
    g.enable403 = 2;
    QNetworkAccessManager nam;
    GoogleCloud c(&nam, GoogleBases::fake(g.base()));
    c.waits = {0, 0, 0};
    c.poll = 0;
    QMap<QString, QString> remembered;
    c.remember = [&](const QString &r, const QString &id) { remembered.insert(r, id); };
    QStringList said;
    c.progress = [&](const QString &l) { said << l; };
    ProvisionAsk a;
    a.accessToken = Access;
    a.youtube = true;
    a.tasksApis = {"calendar-json.googleapis.com", "tasks.googleapis.com"};
    Provisioned p;
    GoogleError e;
    QVERIFY2(c.run(a, &p, &e), qPrintable(e.words()));
    QCOMPARE(g.creates, 2);
    QCOMPARE(p.made.size(), 2);
    QVERIFY(p.voiceProject.startsWith("nina-voice-"));
    QVERIFY(p.tasksProject.startsWith("nina-tasks-"));
    QCOMPARE(g.projects.value(p.voiceProject).value("labels").toObject().value("nina").toString(), QString("voice"));
    QCOMPARE(g.projects.value(p.tasksProject).value("displayName").toString(), QString("Nina tasks"));
    QVERIFY(g.enabled.value(p.voiceProject).contains("generativelanguage.googleapis.com"));
    QVERIFY(g.enabled.value(p.tasksProject).contains("tasks.googleapis.com"));
    QVERIFY(g.enabled.value(p.tasksProject).contains("youtube.googleapis.com"));
    QCOMPARE(g.keyCreates, 3);
    for (const QJsonObject &k : g.keys.value(p.tasksProject)) {
      const QString target = k.value("restrictions").toObject().value("apiTargets").toArray().at(0).toObject().value("service").toString();
      QCOMPARE(target, k.value("displayName").toString() == "Nina (YouTube)" ? QString("youtube.googleapis.com") : QString("generativelanguage.googleapis.com"));
    }
    QVERIFY(p.voiceKey.startsWith("AIza-fake-" + p.voiceProject));
    QVERIFY(p.tasksKey.startsWith("AIza-fake-" + p.tasksProject));
    QVERIFY(!p.youtubeKey.isEmpty() && p.youtubeKey != p.tasksKey);
    QCOMPARE(remembered.value("tasks"), p.tasksProject);
    QVERIFY(g.userProjects.contains(p.tasksProject)); // the person's quota, not the sign-in client's
    for (const QString &l : said) QVERIFY(!l.contains("AIza"));

    // again, by the ids remembered: found, nothing made
    a.known = remembered;
    Provisioned again;
    QVERIFY2(c.run(a, &again, &e), qPrintable(e.words()));
    QCOMPARE(g.creates, 2);
    QCOMPARE(g.keyCreates, 3);
    QVERIFY(again.made.isEmpty());
    QCOMPARE(again.tasksKey, p.tasksKey);
    QCOMPARE(again.voiceKey, p.voiceKey);
    // and by their labels alone (nothing remembered)
    a.known.clear();
    Provisioned third;
    QVERIFY2(c.run(a, &third, &e), qPrintable(e.words()));
    QCOMPARE(g.creates, 2);
    QCOMPARE(third.tasksProject, p.tasksProject);
    QVERIFY(clean(logged));
  }

  // the Cloud terms not accepted (every new account): refused at once, said as such, nothing tried again
  // her new project's Service Usage API not on: Google refuses the call on its quota (403 SERVICE_DISABLED), and the
  // same call goes again on the sign-in client's, as nina-live's setup does: nothing for the person to enable
  void aProjectsServiceUsageNotOnYet() {
    FakeGoogle g;
    g.usageOff = true;
    QNetworkAccessManager nam;
    GoogleCloud c(&nam, GoogleBases::fake(g.base()));
    c.waits = {0, 0, 0};
    c.poll = 0;
    ProvisionAsk a;
    a.accessToken = Access;
    a.tasksApis = {"calendar-json.googleapis.com"};
    Provisioned p;
    GoogleError e;
    QVERIFY2(c.run(a, &p, &e), qPrintable(e.words()));
    QVERIFY(g.enabled.value(p.voiceProject).contains("generativelanguage.googleapis.com"));
    QVERIFY(g.enabled.value(p.tasksProject).contains("calendar-json.googleapis.com"));
  }

  void theCloudTermsRefusedAtOnce() {
    FakeGoogle g;
    g.tos = true;
    QNetworkAccessManager nam;
    GoogleCloud c(&nam, GoogleBases::fake(g.base()));
    c.waits = {0, 0, 0};
    c.poll = 0;
    ProvisionAsk a;
    a.accessToken = Access;
    a.voice = false;
    Provisioned p;
    GoogleError e;
    QVERIFY(!c.run(a, &p, &e));
    QVERIFY(e.terms());
    QCOMPARE(g.creates, 1);
    QVERIFY(e.words().contains("the tasks project"));
  }

  void aNewKeyIsWaitedFor() {
    FakeGoogle g;
    QNetworkAccessManager nam;
    GoogleCloud c(&nam, GoogleBases::fake(g.base()));
    c.waits = {0, 0, 0};
    c.poll = 0;
    ProvisionAsk a;
    a.accessToken = Access;
    a.voice = false;
    Provisioned p;
    GoogleError e;
    QVERIFY(c.run(a, &p, &e));
    g.gemini400 = 2; // a key made a moment ago: refused twice, then it answers
    QVERIFY2(c.checkKey(GoogleCloud::Gemini, p.tasksKey, &e), qPrintable(e.words()));
    QVERIFY(!c.checkKey(GoogleCloud::Gemini, "AIza-not-a-key", &e)); // CONTROL: a wrong key stays refused
  }

  void aRefreshForALaterRun() {
    FakeGoogle g;
    QNetworkAccessManager nam;
    GoogleCloud c(&nam, GoogleBases::fake(g.base()));
    QString access;
    GoogleError e;
    QVERIFY2(c.refresh(ClientId, Secret, Refresh, &access, &e), qPrintable(e.words())); // a "+" and "/" in it kept
    QCOMPARE(access, QString("ya29.refreshed"));
    QVERIFY(!c.refresh(ClientId, Secret, "1//revoked", &access, &e));
    QCOMPARE(e.code, QString("invalid_grant"));
  }

  // the steps end to end in a profile's folder: what her core then reads
  void theSetupEndToEnd() {
    logged.clear();
    FakeGoogle g;
    g.grantScopes += " " + Auth + "photoslibrary.appendonly"; // photos not chosen: granted anyway, no matter
    QTemporaryDir home;
    QVERIFY(GoogleFiles::writeSecret(home.path() + "/nina/nina-signin-desktop.json", clientJson()));
    GoogleSetup s(nullptr);
    s.setClientId(ClientId);
    s.setBases(GoogleBases::fake(g.base()));
    s.setWaits({0, 0, 0}, 0);
    s.setHome(home.path());
    QVERIFY2(s.available(), qPrintable(s.why()));
    QCOMPARE(s.step(), QString("choose"));
    QVERIFY(s.chosen().contains("calendar") && s.chosen().contains("tasks") && s.chosen().contains("voice"));
    QVERIFY(s.scopesAsked().contains(Auth + "cloud-platform"));
    connect(&s, &GoogleSetup::opened, this, [&](const QString &u) { if (u.startsWith(g.base())) drive(g, QUrl(u)); });
    s.signIn();
    QCOMPARE(s.step(), QString("signin"));
    QTRY_COMPARE_WITH_TIMEOUT(s.step(), QString("projects"), 5000);
    QCOMPARE(s.account(), QString("ada@example.org"));
    QVERIFY(s.plan().contains("Nina voice") && s.plan().contains("ada@example.org"));
    const GoogleToken signedIn = GoogleToken::read(home.path() + "/.config/nina/google-token.json");
    QCOMPARE(signedIn.refreshToken, Refresh);
    QCOMPARE(signedIn.clientId, ClientId);
    QCOMPARE(QJsonDocument::fromJson([&] { QFile f(home.path() + "/.config/nina/google-token-services.json"); f.open(QIODevice::ReadOnly); return f.readAll(); }())
                 .object().value("services").toArray().size(), s.chosen().size());
    QCOMPARE(g.creates, 0); // nothing made before the person's yes
    s.make();
    QTRY_COMPARE_WITH_TIMEOUT(s.step(), QString("done"), 10000);
    QVERIFY2(s.problem().isEmpty(), qPrintable(s.problem()));
    QCOMPARE(g.creates, 2);
    const QString voice = GoogleFiles::readKey(home.path() + "/.config/fsttm/gemini.key");
    const QString tasks = GoogleFiles::readKey(home.path() + "/.config/fsttm/gemini-tasks.key");
    QVERIFY(voice.startsWith("AIza-fake-nina-voice-"));
    QVERIFY(tasks.startsWith("AIza-fake-nina-tasks-"));
    QVERIFY(!QFileInfo::exists(home.path() + "/.config/nina/youtube.key")); // not chosen
    for (const QString &f : {"/.config/fsttm/gemini.key", "/.config/fsttm/gemini-tasks.key", "/.config/nina/google-token.json"})
      QCOMPARE(QFileInfo(home.path() + f).permissions() & 0x0077, QFileDevice::Permissions{});
    const GoogleToken t = GoogleToken::read(home.path() + "/.config/nina/google-token.json");
    QVERIFY(t.quotaProject.startsWith("nina-tasks-"));
    QCOMPARE(t.projects.value("tasks"), t.quotaProject);
    QVERIFY(t.projects.value("voice").startsWith("nina-voice-"));
    QCOMPARE(t.account, QString("ada@example.org"));
    QVERIFY(s.lines().join("\n").contains("Her tasks' key answers"));
    QSignalSpy restart(&s, &GoogleSetup::restartWanted);
    s.restartHer();
    QCOMPARE(restart.size(), 1);
    QVERIFY(clean(logged));
    // the variants of what QML sees: no secret there either
    const QByteArray seen = QJsonDocument::fromVariant(QVariantMap{{"lines", s.lines()}, {"plan", s.plan()}, {"services", s.services()}}).toJson();
    for (const QString &x : {Secret, Refresh, Access, QString("AIza")}) QVERIFY(!seen.contains(x.toUtf8()));
  }

  // a permission left unticked at Google: said; going on drops that service from her choice
  void aPermissionNotAllowedIsSaid() {
    FakeGoogle g;
    g.grantScopes = "openid " + Auth + "userinfo.email " + Auth + "cloud-platform " + Auth + "tasks"; // no calendar
    QTemporaryDir home;
    QVERIFY(GoogleFiles::writeSecret(home.path() + "/nina/nina-signin-desktop.json", clientJson()));
    GoogleSetup s(nullptr);
    s.setClientId(ClientId);
    s.setBases(GoogleBases::fake(g.base()));
    s.setWaits({0}, 0);
    s.setHome(home.path());
    connect(&s, &GoogleSetup::opened, this, [&](const QString &u) { if (u.startsWith(g.base())) drive(g, QUrl(u)); });
    s.signIn();
    QTRY_COMPARE_WITH_TIMEOUT(s.step(), QString("check"), 5000);
    QCOMPARE(s.missing(), QStringList{"Calendar"});
    s.goOn();
    QCOMPARE(s.step(), QString("projects"));
    QVERIFY(!s.chosen().contains("calendar"));
  }

  // Google Cloud not allowed: no projects can be made; said, with what to tick
  void cloudNotAllowedIsSaid() {
    FakeGoogle g;
    g.grantScopes = "openid " + Auth + "userinfo.email " + Auth + "tasks " + Auth + "calendar.events " + Auth + "calendar.calendarlist.readonly";
    QTemporaryDir home;
    QVERIFY(GoogleFiles::writeSecret(home.path() + "/nina/nina-signin-desktop.json", clientJson()));
    GoogleSetup s(nullptr);
    s.setClientId(ClientId);
    s.setBases(GoogleBases::fake(g.base()));
    s.setHome(home.path());
    connect(&s, &GoogleSetup::opened, this, [&](const QString &u) { if (u.startsWith(g.base())) drive(g, QUrl(u)); });
    s.signIn();
    QTRY_COMPARE_WITH_TIMEOUT(s.step(), QString("check"), 5000);
    QVERIFY(s.problem().contains("Google Cloud"));
    s.goOn(); // CONTROL: no going on without it
    QCOMPARE(s.step(), QString("check"));
  }

  // in her window (a car: no browser): Google's page is what her window shows, the sign-in ends as in a browser, and
  // the page is gone when it ends; Stop takes it away too
  void inHerWindowNoBrowser() {
    FakeGoogle g;
    QTemporaryDir home;
    QVERIFY(GoogleFiles::writeSecret(home.path() + "/nina/nina-signin-desktop.json", clientJson()));
    GoogleSetup s(nullptr);
    s.setClientId(ClientId);
    s.setBases(GoogleBases::fake(g.base()));
    s.setWaits({0, 0, 0}, 0);
    s.setHome(home.path());
    s.setInWindow(true);
    QString shownAtOpen;
    const auto person = connect(&s, &GoogleSetup::opened, this, [&](const QString &u) { shownAtOpen = s.shown(); if (u.startsWith(g.base())) drive(g, QUrl(u)); });
    s.signIn();
    QTRY_COMPARE_WITH_TIMEOUT(s.step(), QString("projects"), 5000);
    QVERIFY(shownAtOpen.isEmpty()); // opened is said first: what is shown follows it
    QVERIFY(s.shown().isEmpty());   // signed in: her setup's step again, Google's page gone
    disconnect(person);             // now nobody signs in: the page stays shown
    s.signIn();
    QCOMPARE(s.step(), QString("signin"));
    QVERIFY2(s.shown().startsWith(g.base()), qPrintable(s.shown())); // the page her window shows, no browser opened
    QCOMPARE(s.shown(), s.page());
    const QString page = s.shown();
    QStringList opened;
    connect(&s, &GoogleSetup::opened, this, [&](const QString &u) { opened << u; });
    s.useBrowser(); // Google turned the view away: the same page in the browser, the same sign-in waiting
    QVERIFY(!s.inWindow());
    QVERIFY(s.shown().isEmpty());
    QCOMPARE(opened, QStringList{page});
    QCOMPARE(s.step(), QString("signin"));
    QVERIFY(s.busy());
    s.cancel();
    QVERIFY(s.shown().isEmpty());
  }

  // a refusal's link (Google's "Enable it by visiting https://…"): pressed, Google's own page is shown where her setup
  // shows pages (her window here); another site's, or one not https, is not opened
  void aRefusalsLinkOpensGooglesPage() {
    QTemporaryDir home;
    QVERIFY(GoogleFiles::writeSecret(home.path() + "/nina/nina-signin-desktop.json", clientJson()));
    GoogleSetup s(nullptr);
    s.setClientId(ClientId);
    s.setHome(home.path());
    s.setInWindow(true);
    s.openLink("https://example.org/enable");
    QVERIFY(s.shown().isEmpty());
    s.openLink("http://console.developers.google.com/apis/api/serviceusage.googleapis.com/overview?project=p");
    QVERIFY(s.shown().isEmpty());
    const QString enable = "https://console.developers.google.com/apis/api/serviceusage.googleapis.com/overview?project=nina-voice-x";
    s.openLink(enable);
    QCOMPARE(s.shown(), enable);
    s.closePage();
    QVERIFY(s.shown().isEmpty());
  }

  // a sign-in kept in the profile: her setup opens at its projects (Make), no sign-in again; Start over: its start
  void aKeptSignInOpensAtItsProjects() {
    QTemporaryDir home;
    QVERIFY(GoogleFiles::writeSecret(home.path() + "/nina/nina-signin-desktop.json", clientJson()));
    GoogleToken t;
    t.clientId = ClientId; t.clientSecret = Secret; t.refreshToken = Refresh; t.account = "ada@example.org";
    QVERIFY(GoogleFiles::writeSecret(home.path() + "/.config/nina/google-token.json", t.json()));
    GoogleSetup s(nullptr);
    s.setClientId(ClientId);
    s.setHome(home.path());
    s.open();
    QCOMPARE(s.step(), QString("projects"));
    QCOMPARE(s.account(), QString("ada@example.org"));
    QVERIFY(s.plan().contains("ada@example.org"));
    s.open(true);
    QCOMPARE(s.step(), QString("choose"));
    QTemporaryDir none; // no sign-in kept: its start
    QVERIFY(GoogleFiles::writeSecret(none.path() + "/nina/nina-signin-desktop.json", clientJson()));
    GoogleSetup n(nullptr);
    n.setClientId(ClientId);
    n.setHome(none.path());
    n.open();
    QCOMPARE(n.step(), QString("choose"));
  }

  void notAvailableWithoutItsClient() {
    QTemporaryDir home;
    GoogleSetup s(nullptr);
    QVERIFY(!s.available());
    s.setHome(home.path());
    QVERIFY(!s.available());
    QVERIFY(s.why().contains("sign-in client"));
  }
};

QTEST_GUILESS_MAIN(TstGoogle)
#include "tst_google.moc"
