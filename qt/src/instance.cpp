#include "instance.h"
#include "profiles.h"
#include <QDir>
#include <QFile>
#include <QFileInfo>
#include <QLocalSocket>
#include <QSaveFile>
#include <QTimer>

QString Instance::path(const QString &id) { return Profiles::runtime() + "/" + id + ".app"; }

bool Instance::tell(const QString &id, const QString &token) {
  QLocalSocket s;
  s.connectToServer(path(id));
  if (!s.waitForConnected(1000)) return false;
  s.write(("raise " + token + "\n").toUtf8());
  s.waitForBytesWritten(1000);
  s.waitForReadyRead(1000); // its "ok": told
  s.disconnectFromServer();
  return true;
}

bool Instance::listen() {
  const QString p = path(id_);
  if (QFileInfo::exists(p)) {
    QLocalSocket s;
    s.connectToServer(p);
    if (s.waitForConnected(500)) return false; // its window answers
    QLocalServer::removeServer(p);              // a window gone (killed): its socket stale
  }
  server_.setSocketOptions(QLocalServer::UserAccessOption);
  if (!server_.listen(p)) return false;
  connect(&server_, &QLocalServer::newConnection, this, [this] {
    while (QLocalSocket *c = server_.nextPendingConnection()) {
      connect(c, &QLocalSocket::disconnected, c, &QObject::deleteLater);
      connect(c, &QLocalSocket::readyRead, this, [this, c] {
        if (!c->canReadLine()) return;
        const QString line = QString::fromUtf8(c->readLine()).trimmed();
        if (line == "raise" || line.startsWith("raise ")) {
          c->write("ok\n");
          emit raise(line.mid(6).trimmed());
        }
      });
    }
  });
  return true;
}

Front::Front(const QString &id, const QString &file, QObject *parent) : QObject(parent), id_(id), file_(file) {
  const QString dir = QFileInfo(file_).absolutePath();
  QDir().mkpath(dir);
  watch_.addPath(dir); // the file is replaced (written whole): its folder says so
  if (QFileInfo::exists(file_)) watch_.addPath(file_);
  connect(&watch_, &QFileSystemWatcher::directoryChanged, this, [this] {
    if (QFileInfo::exists(file_) && !watch_.files().contains(file_)) watch_.addPath(file_);
    look();
  });
  connect(&watch_, &QFileSystemWatcher::fileChanged, this, [this] {
    if (QFileInfo::exists(file_) && !watch_.files().contains(file_)) watch_.addPath(file_);
    look();
  });
  QTimer::singleShot(0, this, &Front::look);
}

QString Front::path() { return Profiles::runtime() + "/front"; }

QString Front::front() const {
  QFile f(file_);
  return f.open(QIODevice::ReadOnly) ? QString::fromUtf8(f.readAll()).trimmed() : QString();
}

void Front::take() {
  if (front() == id_) return;
  QSaveFile f(file_);
  if (f.open(QIODevice::WriteOnly)) { f.write(id_.toUtf8() + "\n"); f.commit(); }
  look();
}

// look: aside when another profile is in front (none yet: hers, as a window alone is)
void Front::look() {
  const QString f = front();
  const bool aside = !f.isEmpty() && f != id_;
  if (told_ && aside == aside_) return;
  told_ = true;
  aside_ = aside;
  emit asideChanged(aside);
}
