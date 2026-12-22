#include "googlefiles.h"
#include <QDir>
#include <QFile>
#include <QFileInfo>
#include <QJsonArray>
#include <QJsonDocument>
#include <QSaveFile>

namespace {
constexpr QFileDevice::Permissions Owner = QFileDevice::ReadOwner | QFileDevice::WriteOwner;
constexpr QFileDevice::Permissions OwnerDir = Owner | QFileDevice::ExeOwner;

// folders: PATH's folder and those above it up to an existing one, made 0700
bool folders(const QString &path) {
  const QString dir = QFileInfo(path).absolutePath();
  if (QFileInfo::exists(dir)) return true;
  QStringList made;
  for (QString d = dir; !d.isEmpty() && !QFileInfo::exists(d); d = QFileInfo(d).absolutePath()) made.prepend(d);
  for (const QString &d : made) {
    if (!QDir().mkdir(d)) return false;
    QFile::setPermissions(d, OwnerDir);
  }
  return true;
}

bool put(const QString &path, const QByteArray &data, QString *err) {
  QSaveFile f(path);
  if (!f.open(QIODevice::WriteOnly)) { if (err) *err = path + ": " + f.errorString(); return false; }
  f.setPermissions(Owner); // before a byte is written: never readable by others, even for a moment
  f.write(data);
  if (!f.commit()) { if (err) *err = path + ": " + f.errorString(); return false; }
  QFile::setPermissions(path, Owner);
  return true;
}
} // namespace

bool GoogleFiles::writeSecret(const QString &path, const QByteArray &data, QString *err) {
  if (!folders(path)) { if (err) *err = QFileInfo(path).absolutePath() + ": its folder could not be made"; return false; }
  QFile old(path);
  if (old.open(QIODevice::ReadOnly)) {
    const QByteArray was = old.readAll();
    old.close();
    if (was == data) { QFile::setPermissions(path, Owner); return true; }
    if (!was.isEmpty() && !put(path + ".prev", was, err)) return false;
  }
  return put(path, data, err);
}

QString GoogleFiles::readKey(const QString &path) {
  QFile f(path);
  if (!f.open(QIODevice::ReadOnly)) return {};
  for (QString l : QString::fromUtf8(f.readAll()).split('\n')) {
    l = l.trimmed();
    if (l.isEmpty() || l.startsWith('#')) continue;
    const int eq = l.indexOf('=');
    if (eq > 0 && !l.left(eq).contains(' ') && !l.left(eq).contains('\t')) {
      QString v = l.mid(eq + 1).trimmed();
      if (v.size() >= 2 && (v.front() == '"' || v.front() == '\'') && v.back() == v.front()) v = v.mid(1, v.size() - 2);
      return v;
    }
    return l;
  }
  return {};
}

GoogleClient GoogleClient::parse(const QByteArray &json) {
  const QJsonObject o = QJsonDocument::fromJson(json).object().value("installed").toObject();
  return {o.value("client_id").toString(), o.value("client_secret").toString()};
}

GoogleClient GoogleClient::find(const QStringList &files, const QString &want) {
  for (const QString &p : files) {
    QFile f(p);
    if (!f.open(QIODevice::ReadOnly)) continue;
    const GoogleClient c = parse(f.readAll());
    if (c.ok() && (want.isEmpty() || c.id == want)) return c;
  }
  return {};
}

GoogleToken GoogleToken::read(const QString &path) {
  GoogleToken t;
  QFile f(path);
  if (!f.open(QIODevice::ReadOnly)) return t;
  const QJsonObject o = QJsonDocument::fromJson(f.readAll()).object();
  t.rest = o;
  t.clientId = o.value("client_id").toString();
  t.clientSecret = o.value("client_secret").toString();
  t.refreshToken = o.value("refresh_token").toString();
  t.account = o.value("account").toString();
  t.quotaProject = o.value("quota_project").toString();
  for (const QJsonValue &s : o.value("scopes").toArray()) t.scopes << s.toString();
  t.granted = QDateTime::fromString(o.value("granted").toString(), Qt::ISODateWithMs);
  const QJsonObject ps = o.value("projects").toObject();
  for (auto i = ps.begin(); i != ps.end(); ++i) t.projects.insert(i.key(), i.value().toString());
  return t;
}

QByteArray GoogleToken::json() const {
  QJsonObject o = rest;
  const auto set = [&o](const char *k, const QString &v) { if (v.isEmpty()) o.remove(k); else o.insert(k, v); };
  set("client_id", clientId);
  set("client_secret", clientSecret);
  set("refresh_token", refreshToken);
  set("account", account);
  set("quota_project", quotaProject);
  if (scopes.isEmpty()) o.remove("scopes"); else o.insert("scopes", QJsonArray::fromStringList(scopes));
  if (granted.isValid()) o.insert("granted", granted.toUTC().toString(Qt::ISODate)); else o.remove("granted");
  QJsonObject ps;
  for (auto i = projects.begin(); i != projects.end(); ++i) ps.insert(i.key(), i.value());
  if (ps.isEmpty()) o.remove("projects"); else o.insert("projects", ps);
  return QJsonDocument(o).toJson(QJsonDocument::Indented);
}
