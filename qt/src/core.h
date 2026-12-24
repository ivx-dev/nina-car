// core.h: her core started by the app (the user, 2026-12-21: "the app open Nina core on Unix socket transport unique
// endpoint, and I can basically start as many Nina app Qt UI as I want"): the nina binary with the app's config, her
// gRPC on a socket of this app's own ($XDG_RUNTIME_DIR/nina-qt/<pid>-<random>.sock) and her web on a random port (her
// settings show which). She dies with the app (PR_SET_PDEATHSIG) and is stopped with it (SIGTERM, then waited for).
// ready(addr): her socket is there (addr: the gRPC address, unix:///…); failed(words): she stopped, or never opened
// her socket, with her last words on stderr.
#pragma once
#include <QObject>
#include <QProcess>
#include <QStringList>
#include <QTimer>

class Core : public QObject {
  Q_OBJECT
public:
  explicit Core(QObject *parent = nullptr);
  ~Core() override;
  // socketPathFor: her socket's path, chosen now (before start: the port is made with its address)
  QString socketPathFor();
  // start: BIN -config CONFIG -web 127.0.0.1:0 -grpc unix:SOCK; false (failed told) when it can't be started
  bool start(const QString &bin, const QString &config);
  // startHome: a profile's core, BIN -home DIR -web 127.0.0.1:0 -grpc unix:SOCK (setSocket: its own, stable)
  bool startHome(const QString &bin, const QString &home);
  void setSocket(const QString &path) { sock_ = path; }
  // live: a core answers on PATH now (a stale socket is taken away before a core starts)
  static bool live(const QString &path);

  void stop();
  bool restart(); // stopped and started again as before (her setup done: her new keys read at her start)
  QString socket() const { return sock_; }
  // her core is the car's (nina-car-core, by its name): her panel on gRPC alone, no web; her pages at a door of their
  // own (pagesSocket), which Nina Qt's web view reaches (pagehost.h). extra: arguments of the car's core (-rules DIR, -sound)
  static bool isCar(const QString &bin);
  QString pagesSocket() const { return pages_; }
  void setExtra(const QStringList &extra) { extra_ = extra; }
  // socketPath: a socket of this app's own, under DIR (its folder made 0700)
  static QString socketPath(const QString &dir);

signals:
  void ready(const QString &addr);
  void failed(const QString &words);

private:
  QProcess proc_;
  QTimer wait_;
  QString sock_, pages_;
  QStringList extra_;
  QStringList last_;      // her last lines on stderr
  bool up_ = false;
  bool quiet_ = false;     // stopping to start again: her exit is not told
  QString program_;        // as she was started (restart)
  QStringList args_;
  int tries_ = 0;
  QString lastWords() const;
  bool run(const QString &bin, QStringList args);
};
