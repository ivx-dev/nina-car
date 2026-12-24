#include "core.h"
#include <QCoreApplication>
#include <QDir>
#include <QFile>
#include <QFileInfo>
#include <QLocalSocket>
#include <QRandomGenerator>
#include <QStandardPaths>
#include <csignal>
#include <cstdio>
#include <sys/prctl.h>
#include <unistd.h>

Core::Core(QObject *parent) : QObject(parent) {
  wait_.setInterval(100);
  connect(&wait_, &QTimer::timeout, this, [this] {
    if (QFileInfo::exists(sock_)) { wait_.stop(); up_ = true; emit ready("unix://" + sock_); return; }
    if (++tries_ > 300) { wait_.stop(); emit failed("her core did not open her socket in 30 s" + lastWords()); }
  });
  connect(&proc_, &QProcess::readyReadStandardError, this, [this] {
    const QByteArray b = proc_.readAllStandardError();
    fwrite(b.constData(), 1, size_t(b.size()), stderr); // her log, as she writes it
    for (const QByteArray &l : b.split('\n'))
      if (!l.trimmed().isEmpty()) last_.append(QString::fromUtf8(l));
    while (last_.size() > 8) last_.removeFirst();
  });
  connect(&proc_, &QProcess::finished, this, [this](int code, QProcess::ExitStatus st) {
    wait_.stop();
    if (quiet_) return; // stopped to start again (restart): not a failure
    const QString how = st == QProcess::CrashExit ? QString("crashed") : QString("exited (%1)").arg(code);
    emit failed((up_ ? "her core stopped: " : "her core could not start: ") + how + lastWords());
    up_ = false;
  });
  connect(&proc_, &QProcess::errorOccurred, this, [this](QProcess::ProcessError e) {
    if (e == QProcess::FailedToStart) { wait_.stop(); emit failed("her core could not be started: " + proc_.errorString()); }
  });
}

Core::~Core() { stop(); }

bool Core::live(const QString &path) {
  if (!QFileInfo::exists(path)) return false;
  QLocalSocket s;
  s.connectToServer(path);
  const bool up = s.waitForConnected(500);
  s.abort();
  return up;
}


QString Core::lastWords() const { return last_.isEmpty() ? QString() : "\n" + last_.join('\n'); }

QString Core::socketPath(const QString &dir) {
  QDir().mkpath(dir);
  QFile::setPermissions(dir, QFileDevice::ReadOwner | QFileDevice::WriteOwner | QFileDevice::ExeOwner);
  const QString r = QString::number(QRandomGenerator::system()->generate64(), 36);
  return QDir(dir).absoluteFilePath(QString("%1-%2.sock").arg(QCoreApplication::applicationPid()).arg(r));
}

QString Core::socketPathFor() {
  if (!sock_.isEmpty()) return sock_;
  QString run = qEnvironmentVariable("XDG_RUNTIME_DIR");
  if (run.isEmpty()) run = QDir::tempPath() + QString("/nina-qt-%1").arg(getuid());
  sock_ = socketPath(run + "/nina-qt");
  return sock_;
}

bool Core::start(const QString &bin, const QString &config) {
  QStringList args;
  if (!config.isEmpty()) args << "-config" << config;
  return run(bin, args);
}

bool Core::isCar(const QString &bin) { return QFileInfo(bin).fileName().startsWith("nina-car-core"); }

bool Core::startHome(const QString &bin, const QString &home) { return run(bin, {"-home", home}); }

// restart: her core stopped and started again as it was started (her setup done: she reads her new keys at her start)
bool Core::restart() {
  if (program_.isEmpty()) return false;
  wait_.stop();
  if (proc_.state() != QProcess::NotRunning) {
    quiet_ = true;
    proc_.terminate();
    if (!proc_.waitForFinished(5000)) { proc_.kill(); proc_.waitForFinished(2000); }
    quiet_ = false;
  }
  return run(program_, args_);
}

bool Core::run(const QString &bin, QStringList args) {
  program_ = bin;
  args_ = args;
  socketPathFor();
  if (QFileInfo::exists(sock_) && !live(sock_)) QFile::remove(sock_); // a stale socket (a core killed): not hers
  if (isCar(bin)) { // the car's core: no web; her pages at their own door
    if (pages_.isEmpty()) pages_ = QFileInfo(sock_).absolutePath() + "/" + QFileInfo(sock_).completeBaseName() + "-pages.sock";
    if (QFileInfo::exists(pages_) && !live(pages_)) QFile::remove(pages_);
    args << "-grpc" << "unix:" + sock_ << "-pages" << "unix:" + pages_ << extra_;
  } else {
    args << "-web" << "127.0.0.1:0" << "-grpc" << "unix:" + sock_;
  }
  proc_.setProgram(bin);
  proc_.setArguments(args);
  proc_.setProcessChannelMode(QProcess::SeparateChannels);
  proc_.setStandardOutputFile(QProcess::nullDevice());
  proc_.setChildProcessModifier([] { ::prctl(PR_SET_PDEATHSIG, SIGTERM); }); // she dies with the app, whatever kills it
  up_ = false;
  tries_ = 0;
  last_.clear();
  proc_.start();
  if (!proc_.waitForStarted(5000)) return false; // errorOccurred told
  wait_.start();
  return true;
}

void Core::stop() {
  wait_.stop();
  if (proc_.state() == QProcess::NotRunning) return;
  proc_.disconnect(this); // her stop is the app's: not a failure to show
  proc_.terminate();
  if (!proc_.waitForFinished(5000)) { proc_.kill(); proc_.waitForFinished(2000); }
}
