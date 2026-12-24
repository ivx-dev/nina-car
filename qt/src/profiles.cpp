#include "profiles.h"
#include <QDateTime>
#include <QDir>
#include <QFile>
#include <QFileInfo>
#include <QJsonDocument>
#include <QJsonObject>
#include <QRandomGenerator>
#include <QRegularExpression>
#include <QSaveFile>
#include <unistd.h>

Profiles *Profiles::s_instance = nullptr;

Profiles *Profiles::create(QQmlEngine *, QJSEngine *) { return s_instance; }

Profiles::Profiles(const QString &app, const QString &core, const QString &prepare, QObject *parent)
    : QObject(parent), app_(app), core_(core), prepare_(prepare) {
  prep_.setProcessChannelMode(QProcess::MergedChannels);
}

QString Profiles::dataHome() {
  const QString x = qEnvironmentVariable("XDG_DATA_HOME");
  return x.isEmpty() ? QDir::homePath() + "/.local/share" : x;
}
QString Profiles::configHome() {
  const QString x = qEnvironmentVariable("XDG_CONFIG_HOME");
  return x.isEmpty() ? QDir::homePath() + "/.config" : x;
}
// the user, 2026-12-24: "move store dir for nina-qt in ~/.config/nina-qt": a new place, so the profiles made before
// (under the data home) are left as they are and not listed; the launchers stay in the data home, where GNOME reads them
QString Profiles::root() { return configHome() + "/nina-qt/profiles"; }
QString Profiles::dir(const QString &id) { return root() + "/" + id; }
QString Profiles::runtime() {
  QString r = qEnvironmentVariable("XDG_RUNTIME_DIR");
  if (r.isEmpty()) r = QDir::tempPath() + QString("/nina-qt-%1").arg(getuid());
  r += "/nina-qt";
  QDir().mkpath(r);
  QFile::setPermissions(r, QFileDevice::ReadOwner | QFileDevice::WriteOwner | QFileDevice::ExeOwner);
  return r;
}
QString Profiles::socketFor(const QString &id) { return runtime() + "/" + id + ".sock"; }
QString Profiles::launcherPath(const QString &id) { return dataHome() + "/applications/nina-" + id + ".desktop"; }
bool Profiles::validId(const QString &id) { return QRegularExpression("^[a-z0-9]{4,32}$").match(id).hasMatch(); }

QVariantList Profiles::list() const {
  QList<QPair<qint64, QVariantMap>> ps;
  for (const QFileInfo &f : QDir(root()).entryInfoList(QDir::Dirs | QDir::NoDotAndDotDot)) {
    if (!validId(f.fileName())) continue;
    QFile j(f.filePath() + "/profile.json");
    const QJsonObject o = j.open(QIODevice::ReadOnly) ? QJsonDocument::fromJson(j.readAll()).object() : QJsonObject{};
    const QString account = o.value("account").toString();
    ps.append({o.value("made").toInteger(f.birthTime().toMSecsSinceEpoch()),
               QVariantMap{{"id", f.fileName()}, {"account", account}, {"title", titleOf(account)}}});
  }
  std::sort(ps.begin(), ps.end(), [](const auto &a, const auto &b) { return a.first < b.first; });
  QVariantList out;
  for (const auto &p : ps) out.append(p.second);
  return out;
}

QString Profiles::account(const QString &id) const {
  QFile j(dir(id) + "/profile.json");
  return j.open(QIODevice::ReadOnly) ? QJsonDocument::fromJson(j.readAll()).object().value("account").toString() : QString();
}

bool Profiles::writeProfile(const QString &id, const QString &account) const {
  QFile old(dir(id) + "/profile.json");
  QJsonObject o = old.open(QIODevice::ReadOnly) ? QJsonDocument::fromJson(old.readAll()).object() : QJsonObject{};
  old.close();
  o["id"] = id;
  o["account"] = account;
  if (!o.contains("made")) o["made"] = QDateTime::currentMSecsSinceEpoch();
  QSaveFile f(dir(id) + "/profile.json");
  if (!f.open(QIODevice::WriteOnly)) return false;
  f.write(QJsonDocument(o).toJson());
  return f.commit();
}

// writeLauncher: its GNOME launcher, named by its account; its windows grouped apart (StartupWMClass, the app's
// desktop file name nina-<id>)
bool Profiles::writeLauncher(const QString &id) const {
  QDir().mkpath(dataHome() + "/applications");
  const QString name = titleOf(account(id));
  QSaveFile f(launcherPath(id));
  if (!f.open(QIODevice::WriteOnly)) return false;
  f.write(QString("[Desktop Entry]\nType=Application\nName=%1\nComment=Nina, her profile %2\n"
                  "Exec=\"%3\" --profile %2%4\nIcon=nina\nTerminal=false\nCategories=Utility;\nStartupWMClass=nina-%2\n")
              .arg(name, id, app_, (core_.isEmpty() ? QString() : " --core \"" + core_ + "\"")
                                       + (house_.isEmpty() ? QString() : " --house \"" + house_ + "\"")).toUtf8());
  return f.commit();
}

bool Profiles::setAccount(const QString &id, const QString &account) {
  if (account.isEmpty() || account == this->account(id)) return false;
  writeProfile(id, account);
  writeLauncher(id);
  emit changed();
  return true;
}

void Profiles::add() {
  if (!busy_.isEmpty()) return;
  QString id;
  do id = QString::number(QRandomGenerator::system()->generate64() & 0xffffffffffULL, 16).rightJustified(10, '0');
  while (QFileInfo::exists(dir(id)));
  QDir().mkpath(dir(id));
  QFile::setPermissions(dir(id), QFileDevice::ReadOwner | QFileDevice::WriteOwner | QFileDevice::ExeOwner);
  const auto made = [this, id] {
    busy_.clear();
    fault_.clear();
    writeProfile(id, "");
    writeLauncher(id);
    emit changed();
    emit chosen(id, true);
  };
  if (prepare_.isEmpty()) { made(); return; } // nothing to prepare: her core makes what it needs
  busy_ = "Preparing her new profile…";
  fault_.clear();
  emit changed();
  prep_.disconnect(this);
  connect(&prep_, &QProcess::finished, this, [this, id, made](int code, QProcess::ExitStatus st) {
    if (st == QProcess::NormalExit && code == 0) { made(); return; }
    const QString out = QString::fromUtf8(prep_.readAll()).trimmed().split('\n').mid(-6).join('\n');
    busy_.clear();
    fault_ = QString("her new profile could not be prepared (%1)%2").arg(code).arg(out.isEmpty() ? "" : "\n" + out);
    QDir(dir(id)).removeRecursively();
    emit changed();
  }, Qt::SingleShotConnection);
  connect(&prep_, &QProcess::errorOccurred, this, [this, id](QProcess::ProcessError e) {
    if (e != QProcess::FailedToStart) return;
    busy_.clear();
    fault_ = "her new profile could not be prepared: " + prep_.errorString();
    QDir(dir(id)).removeRecursively();
    emit changed();
  }, Qt::SingleShotConnection);
  prep_.start(prepare_, {"prepare", dir(id)});
}
