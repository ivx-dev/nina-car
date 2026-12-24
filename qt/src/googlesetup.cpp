#include "googlesetup.h"
#include "googlesignin.h"
#include <QDateTime>
#include <QDesktopServices>
#include <QFile>
#include <QJSEngine>
#include <QJsonArray>
#include <QJsonDocument>
#include <QJsonObject>
#include <QNetworkAccessManager>
#include <QPointer>
#include <QThread>
#include <QVariantMap>

namespace {
const QString Auth = QStringLiteral("https://www.googleapis.com/auth/");

struct Service {
  const char *id, *title, *why;
  QStringList scopes, apis; // the sign-in's permissions; the APIs turned on in her tasks' project
  bool warn;                // Google warns: Nina's app is not verified for these yet
  bool deflt;               // chosen at first
};

const QList<Service> &offered() {
  static const QList<Service> s{
      {"calendar", "Calendar", "your calendars and events, and the events she adds",
       {Auth + "calendar.events", Auth + "calendar.calendarlist.readonly"}, {"calendar-json.googleapis.com", "calendarmcp.googleapis.com"}, false, true},
      {"tasks", "Tasks", "your lists and to-dos", {Auth + "tasks"}, {"tasks.googleapis.com", "tasksmcp.googleapis.com"}, false, true},
      {"photos", "Photos", "her albums, and the photos you pick for her screen",
       {Auth + "photoslibrary.readonly.appcreateddata", Auth + "photoslibrary.appendonly", Auth + "photospicker.mediaitems.readonly"},
       {"photoslibrary.googleapis.com", "photospicker.googleapis.com"}, false, false},
      {"youtube", "YouTube", "videos found by search, on her screen (a key of its own)", {}, {}, false, false},
      {"voice", "Her voice (Gemini Live)", "talking with her: a project and key of its own; without it you type to her", {}, {}, false, true},
      {"gmail", "Gmail", "your mail: she reads it and writes drafts, never sends",
       {Auth + "gmail.readonly", Auth + "gmail.compose"}, {"gmail.googleapis.com", "gmailmcp.googleapis.com"}, true, false},
      {"documents", "Drive documents", "your whole Google Drive, only if you choose it: she finds and reads documents, writes new ones",
       {Auth + "drive.readonly", Auth + "documents", Auth + "drive.file"},
       {"drive.googleapis.com", "drivemcp.googleapis.com", "docs.googleapis.com", "docsmcp.googleapis.com"}, true, false},
      {"contacts", "Contacts", "whom to write to: she finds people in your contacts by name; she never changes them",
       {Auth + "contacts.readonly", Auth + "contacts.other.readonly"}, {"people.googleapis.com"}, false, false},
  };
  return s;
}

const Service *serviceOf(const QString &id) {
  for (const Service &s : offered())
    if (id == s.id) return &s;
  return nullptr;
}

const QString CloudPlatform = Auth + "cloud-platform";
QPointer<GoogleSetup> instance;
} // namespace

GoogleSetup::GoogleSetup(QObject *parent)
    : QObject(parent), nam_(new QNetworkAccessManager(this)), signin_(new GoogleSignIn(nam_, this)) {
  for (const Service &s : offered())
    if (s.deflt) chosen_ << s.id;
  connect(signin_, &GoogleSignIn::browse, this, [this](const QUrl &u) { browse(u.toString()); emit changed(); });
  connect(signin_, &GoogleSignIn::signedIn, this, &GoogleSetup::granted);
  connect(signin_, &GoogleSignIn::failed, this, [this](const QString &w) {
    fail(w, "Press Sign in to try again.");
  });
}

GoogleSetup::~GoogleSetup() {
  stop_ = true;
  if (worker_) { worker_->wait(10000); }
}

void GoogleSetup::setInstance(GoogleSetup *s) { instance = s; }

GoogleSetup *GoogleSetup::create(QQmlEngine *, QJSEngine *) {
  if (!instance) instance = new GoogleSetup(nullptr); // none made (the car's build, a test): one that is not available
  QJSEngine::setObjectOwnership(instance, QJSEngine::CppOwnership);
  return instance;
}

void GoogleSetup::setHome(const QString &home) {
  files_.home = home;
  QFile f(files_.choice());
  if (f.open(QIODevice::ReadOnly)) { // the person's choice as kept (nina-live's file: either setup reads it)
    const QJsonArray kept = QJsonDocument::fromJson(f.readAll()).object().value("services").toArray();
    if (!kept.isEmpty()) {
      chosen_.clear();
      for (const QJsonValue &v : kept)
        if (serviceOf(v.toString())) chosen_ << v.toString();
    }
  }
  const GoogleToken t = GoogleToken::read(files_.token());
  account_ = t.account;
  emit changed();
}

bool GoogleSetup::available() const { return why().isEmpty(); }

QString GoogleSetup::why() const {
  if (files_.home.isEmpty()) return QStringLiteral("her setup is a profile's: this window has no profile");
  if (!GoogleClient::find(files_.clientFiles(), clientId_).ok())
    return QStringLiteral("Nina's sign-in client is not in this profile (nina/nina-signin-desktop.json)");
  return {};
}

QString GoogleSetup::page() const { return signin_->page().toString(); }

QVariantList GoogleSetup::services() const {
  QVariantList out;
  for (const Service &s : offered())
    out << QVariantMap{{"id", s.id}, {"title", s.title}, {"why", s.why}, {"chosen", chosen_.contains(s.id)}, {"warn", s.warn}};
  return out;
}

QString GoogleSetup::title(const QString &id) const {
  const Service *s = serviceOf(id);
  return s ? QString(s->title) : id;
}

QStringList GoogleSetup::scopesAsked() const {
  QStringList out{"openid", "email", CloudPlatform};
  for (const QString &id : chosen_)
    if (const Service *s = serviceOf(id)) out << s->scopes;
  out.removeDuplicates();
  return out;
}

QString GoogleSetup::plan() const {
  QStringList apis;
  for (const QString &id : chosen_)
    if (const Service *s = serviceOf(id); s && !s->apis.isEmpty()) apis << s->title;
  QString where = account_.isEmpty() ? QStringLiteral("your Google account") : account_;
  QString p = "In " + where + ", Nina makes (or finds again, when made before):\n";
  if (chosen_.contains("voice")) p += "• a project \"Nina voice\" with a Gemini key, for talking with her\n";
  p += "• a project \"Nina tasks\" with a Gemini key";
  if (!apis.isEmpty()) p += ", and " + apis.join(", ") + " turned on there";
  if (chosen_.contains("youtube")) p += ", and a YouTube key";
  p += "\nEach key works only for its own service, and their use counts on your own free quota.";
  return p;
}

void GoogleSetup::go(const QString &step) {
  step_ = step;
  if (step != "signin") shown_.clear(); // Google's page done with: her setup's step again
  emit changed();
}

void GoogleSetup::fail(const QString &problem, const QString &hint, bool terms) {
  busy_ = false;
  if (step_ == "signin") shown_.clear(); // the sign-in refused: its words on her setup's page, not under Google's
  problem_ = problem;
  hint_ = hint;
  terms_ = terms;
  emit changed();
}

void GoogleSetup::browse(const QString &url) {
  emit opened(url);
  if (inWindow_) { shown_ = url; emit changed(); return; } // her window shows it: no browser (a car has none)
  if (qEnvironmentVariableIsSet("NINA_QT_OPEN_LOG")) qInfo("open: %s", qPrintable(url)); // a spec's: no browser
  else QDesktopServices::openUrl(QUrl(url));
}

void GoogleSetup::keepChoice() {
  const QByteArray kept = QJsonDocument(QJsonObject{{"services", QJsonArray::fromStringList(chosen_)}}).toJson(QJsonDocument::Compact);
  QString err;
  if (!GoogleFiles::writeSecret(files_.choice(), kept + "\n", &err)) qWarning("google setup: %s", qPrintable(err));
}

void GoogleSetup::open(bool fromStart) {
  cancel();
  problem_.clear();
  hint_.clear();
  terms_ = false;
  lines_.clear();
  missing_.clear();
  const GoogleToken t = GoogleToken::read(files_.token());
  if (!fromStart && t.ok()) { account_ = t.account; go("projects"); return; } // signed in before: what it makes, then Make
  go("choose");
}

void GoogleSetup::choose(const QString &id, bool on) {
  if (!serviceOf(id) || busy_) return;
  if (on && !chosen_.contains(id)) chosen_ << id;
  if (!on) chosen_.removeAll(id);
  emit changed();
}

void GoogleSetup::signIn() {
  if (!available()) { fail(why(), "Set her profile up again from the profile picker."); return; }
  const GoogleClient c = GoogleClient::find(files_.clientFiles(), clientId_);
  keepChoice();
  problem_.clear();
  hint_.clear();
  terms_ = false;
  busy_ = true;
  go("signin");
  signin_->start(c, scopesAsked(), bases_);
}

void GoogleSetup::openPage() {
  if (signin_->running() && !signin_->page().isEmpty()) browse(signin_->page().toString());
}

void GoogleSetup::openLink(const QString &url) {
  const QUrl u(url);
  if (u.scheme() != "https" || !(u.host() == "google.com" || u.host().endsWith(".google.com"))) return; // Google's own pages only
  browse(u.toString());
}

void GoogleSetup::useBrowser() {
  if (!inWindow_ || !browserKnown_) return;
  const QString url = shown_;
  inWindow_ = false;
  shown_.clear();
  emit changed();
  if (!url.isEmpty()) browse(url); // the same page, the same sign-in waiting on her loopback
}

void GoogleSetup::closePage() {
  if (shown_.isEmpty()) return;
  shown_.clear();
  emit changed();
}

void GoogleSetup::cancel() {
  shown_.clear();
  signin_->cancel();
  stop_ = true;
  if (busy_) { busy_ = false; problem_ = "stopped"; hint_.clear(); emit changed(); }
}

void GoogleSetup::granted(const GoogleGranted &g) {
  busy_ = false;
  const GoogleClient c = GoogleClient::find(files_.clientFiles(), clientId_);
  GoogleToken t = GoogleToken::read(files_.token()); // projects and fields kept: a sign-in again changes only its own
  if (!g.account.isEmpty() && !t.account.isEmpty() && g.account != t.account) t.projects.clear(); // another account's
  t.clientId = c.id;
  t.clientSecret = c.secret;
  t.refreshToken = g.refresh;
  t.scopes = g.scopes;
  t.account = g.account;
  t.granted = QDateTime::currentDateTimeUtc();
  QString err;
  if (!GoogleFiles::writeSecret(files_.token(), t.json(), &err)) { fail("her sign-in could not be kept: " + err, "Press Sign in to try again."); return; }
  access_ = g.access;
  granted_ = g.scopes;
  account_ = g.account;
  lines_ << (g.account.isEmpty() ? QStringLiteral("Signed in to Google") : "Signed in to Google as " + g.account);
  missing_.clear();
  for (const QString &id : chosen_)
    if (const Service *s = serviceOf(id))
      for (const QString &sc : s->scopes)
        if (!g.scopes.contains(sc)) { missing_ << s->title; break; }
  const bool cloud = g.scopes.contains(CloudPlatform);
  if (!cloud) {
    go("check");
    fail("Google did not allow Nina to make her projects and keys in your account (Google Cloud)",
         "Sign in again and leave \"See, edit, configure and delete your Google Cloud data\" ticked.");
    return;
  }
  if (!missing_.isEmpty()) { go("check"); emit changed(); return; }
  go("projects");
}

void GoogleSetup::goOn() {
  if (step_ != "check" || !granted_.contains(CloudPlatform)) return;
  for (const QString &t : missing_)
    for (const Service &s : offered())
      if (t == s.title) chosen_.removeAll(s.id);
  keepChoice();
  missing_.clear();
  go("projects");
}

void GoogleSetup::make() {
  if (busy_ || worker_) return;
  const GoogleToken t = GoogleToken::read(files_.token());
  if (!t.ok()) { go("choose"); fail("you are not signed in", "Press Sign in."); return; }
  ProvisionAsk ask;
  ask.voice = chosen_.contains("voice");
  ask.youtube = chosen_.contains("youtube");
  for (const QString &id : chosen_)
    if (const Service *s = serviceOf(id)) ask.tasksApis << s->apis;
  ask.known = t.projects;
  problem_.clear();
  hint_.clear();
  terms_ = false;
  busy_ = true;
  stop_ = false;
  go("projects");
  const GoogleBases bases = bases_;
  const QList<int> waits = waits_;
  const int poll = poll_;
  const QString access = access_;
  QPointer<GoogleSetup> self(this);
  worker_ = QThread::create([=, this] {
    QNetworkAccessManager nam;
    GoogleCloud cloud(&nam, bases, &stop_);
    cloud.waits = waits;
    cloud.poll = poll;
    cloud.progress = [self](const QString &line) {
      QMetaObject::invokeMethod(self, [self, line] { if (self) { self->lines_ << line; emit self->changed(); } }, Qt::QueuedConnection);
    };
    cloud.remember = [self](const QString &role, const QString &id) { // kept at once: a run stopped later finds it by id
      QMetaObject::invokeMethod(self, [self, role, id] {
        if (!self) return;
        GoogleToken k = GoogleToken::read(self->files_.token());
        if (k.projects.value(role) == id) return;
        k.projects.insert(role, id);
        GoogleFiles::writeSecret(self->files_.token(), k.json());
      }, Qt::QueuedConnection);
    };
    ProvisionAsk a = ask;
    a.accessToken = access;
    GoogleError e;
    Provisioned p;
    bool ok = true;
    if (a.accessToken.isEmpty()) ok = cloud.refresh(t.clientId, t.clientSecret, t.refreshToken, &a.accessToken, &e);
    if (ok) ok = cloud.run(a, &p, &e);
    const QString fresh = a.accessToken;
    QMetaObject::invokeMethod(self, [self, ok, p, e, fresh] { if (self) self->provisioned(ok, p, e, fresh); }, Qt::QueuedConnection);
  });
  connect(worker_, &QThread::finished, worker_, &QObject::deleteLater);
  connect(worker_, &QThread::finished, this, [this, w = worker_] { if (worker_ == w) worker_ = nullptr; });
  worker_->start();
}

void GoogleSetup::provisioned(bool ok, const Provisioned &p, const GoogleError &e, const QString &access) {
  access_ = access;
  if (!ok) {
    if (e.cancelled) { fail("stopped", "Press Make to go on: what was made is found again."); return; }
    if (e.terms())
      fail(e.words(), "Your Google account has not accepted Google Cloud's terms yet. Press Open Google Cloud, accept "
                      "them there, then press Try again.", true);
    else if (e.code == "invalid_grant")
      fail(e.words(), "Your sign-in has run out. Press Sign in again.");
    else
      fail(e.words(), "Press Try again: what was made already is found again, nothing is made twice.");
    return;
  }
  QString err;
  bool kept = true;
  const auto keep = [&](const QString &path, const QString &key) {
    if (!key.isEmpty() && kept) kept = GoogleFiles::writeSecret(path, key.toUtf8() + "\n", &err);
  };
  keep(files_.voiceKey(), p.voiceKey);
  keep(files_.tasksKey(), p.tasksKey);
  keep(files_.youtubeKey(), p.youtubeKey);
  GoogleToken t = GoogleToken::read(files_.token());
  if (!p.voiceProject.isEmpty()) t.projects.insert("voice", p.voiceProject);
  t.projects.insert("tasks", p.tasksProject);
  t.quotaProject = p.tasksProject; // her Google calls count on her tasks' project
  if (kept) kept = GoogleFiles::writeSecret(files_.token(), t.json(), &err);
  if (!kept) { fail("her keys could not be kept: " + err, "Press Try again."); return; }
  lines_ << (p.made.isEmpty() ? QStringLiteral("Her projects and keys were there already: kept")
                              : QString("Made %1 project%2 in your account").arg(p.made.size()).arg(p.made.size() > 1 ? "s" : ""));
  checkKeys();
}

void GoogleSetup::checkKeys() {
  if (worker_) { worker_->wait(); worker_ = nullptr; } // the provisioning's thread, ending (it told us as its last act)
  busy_ = true;
  go("keys");
  struct K { QString service, path, words; };
  QList<K> keys;
  if (chosen_.contains("voice")) keys << K{GoogleCloud::Gemini, files_.voiceKey(), "Her voice's key answers"};
  keys << K{GoogleCloud::Gemini, files_.tasksKey(), "Her tasks' key answers"};
  if (chosen_.contains("youtube")) keys << K{GoogleCloud::YouTube, files_.youtubeKey(), "Her YouTube key answers"};
  QList<QPair<QString, QString>> toCheck; // service, key (read from the files written: what her core will read)
  QStringList words;
  for (const K &k : keys) { toCheck.append({k.service, GoogleFiles::readKey(k.path)}); words << k.words; }
  const GoogleBases bases = bases_;
  const QList<int> waits = waits_;
  stop_ = false;
  QPointer<GoogleSetup> self(this);
  worker_ = QThread::create([=, this] {
    QNetworkAccessManager nam;
    GoogleCloud cloud(&nam, bases, &stop_);
    cloud.waits = waits;
    QString problem;
    for (qsizetype i = 0; i < toCheck.size() && problem.isEmpty(); ++i) {
      GoogleError e;
      if (toCheck[i].second.isEmpty()) problem = words[i].section(' ', 0, 2) + " is missing";
      else if (cloud.checkKey(toCheck[i].first, toCheck[i].second, &e)) {
        const QString line = words[i];
        QMetaObject::invokeMethod(self, [self, line] { if (self) { self->lines_ << line; emit self->changed(); } }, Qt::QueuedConnection);
      } else problem = e.words();
    }
    QMetaObject::invokeMethod(self, [self, problem] { if (self) self->keysChecked(problem); }, Qt::QueuedConnection);
  });
  connect(worker_, &QThread::finished, worker_, &QObject::deleteLater);
  connect(worker_, &QThread::finished, this, [this, w = worker_] { if (worker_ == w) worker_ = nullptr; });
  worker_->start();
}

void GoogleSetup::keysChecked(const QString &problem) {
  if (!problem.isEmpty()) { fail(problem, "Press Try again: a key made a moment ago can take a minute to work."); return; }
  busy_ = false;
  go("done");
}

void GoogleSetup::openTerms() { browse(QStringLiteral("https://console.cloud.google.com/")); }

void GoogleSetup::restartHer() {
  if (step_ != "done") return;
  lines_ << QStringLiteral("Nina starts again with her keys");
  emit changed();
  emit restartWanted();
}
