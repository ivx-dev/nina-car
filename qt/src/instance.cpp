#include "instance.h"
#include "profiles.h"
#include <QDir>
#include <QEventLoop>
#include <QFile>
#include <QFileInfo>
#include <QJsonDocument>
#include <QJsonObject>
#include <QLocalSocket>
#include <QNetworkReply>
#include <QNetworkRequest>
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

void Front::release() {
  if (front() != id_) return;
  QSaveFile f(file_);
  if (f.open(QIODevice::WriteOnly)) { f.write(""); f.commit(); }
  look();
  emit released();
}

// look: aside when another profile is in front (none yet: hers, as a window alone is); shared: aside unless in front
void Front::look() {
  const QString f = front();
  const bool in = f == id_;
  if (in != inFront_) { inFront_ = in; emit inFrontChanged(in); }
  const bool aside = shared_ ? !in : !f.isEmpty() && !in;
  if (told_ && aside == aside_) return;
  told_ = true;
  aside_ = aside;
  emit asideChanged(aside);
}

House::House(const QUrl &panel, QObject *parent)
    : QObject(parent), url_(panel.resolved(QUrl("/api/do"))), state_(panel.resolved(QUrl("/api/state"))) {
  renew_.setInterval(8000);
  connect(&renew_, &QTimer::timeout, this, [this] { tell("for:20s"); });
  connect(&look_, &QTimer::timeout, this, &House::read);
}

void House::watch(int everyMs) {
  look_.setInterval(everyMs);
  look_.start();
  read();
}

// read: her state; she hears when she answers and her microphone is on
void House::read() {
  QNetworkRequest q(state_);
  q.setTransferTimeout(3000);
  QNetworkReply *r = net_.get(q);
  connect(r, &QNetworkReply::finished, this, [this, r] {
    bool on = false;
    if (r->error() == QNetworkReply::NoError)
      on = QJsonDocument::fromJson(r->readAll()).object().value("prefs").toObject().value("mic").toBool();
    r->deleteLater();
    if (on != hears_) { hears_ = on; emit hearsChanged(on); }
  });
}

void House::inFront(bool on) {
  if (!on) { renew_.stop(); return; }
  tell("for:20s");
  renew_.start();
}

void House::free() {
  renew_.stop();
  tell("off");
}

void House::tell(const QString &arg) {
  QNetworkRequest q(url_);
  q.setHeader(QNetworkRequest::ContentTypeHeader, "application/json");
  q.setTransferTimeout(4000);
  ++told_;
  QNetworkReply *r = net_.post(q, QJsonDocument(QJsonObject{{"action", "aside"}, {"arg", arg}}).toJson(QJsonDocument::Compact));
  connect(r, &QNetworkReply::finished, this, [this, r, arg] {
    const bool ok = r->error() == QNetworkReply::NoError;
    if (!ok) qWarning("nina-qt: the house's Nina, aside %s: %s", qPrintable(arg), qPrintable(r->errorString()));
    emit answered(arg, ok);
    r->deleteLater();
  });
  if (quitting_) {
    QEventLoop wait;
    connect(r, &QNetworkReply::finished, &wait, &QEventLoop::quit);
    QTimer::singleShot(1500, &wait, &QEventLoop::quit);
    wait.exec();
  }
}
