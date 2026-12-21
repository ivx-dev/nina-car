// nina-qt: her screens as a Qt/QML view of her panel (panel.v1 over gRPC). nina-live docs/design/qt-view.md.
//   nina-qt --core PATH [--config FILE]       her core started by the app, on a socket of its own
//   nina-qt --panel ADDR [--token T]          a core already running (the car's, a test's bridge)
//   [--assets DIR] [--size 450x800] [--stay SECONDS]
// --core (or NINA_CORE): the nina binary, started with --config (or NINA_CONFIG), her gRPC on this app's own Unix socket
// and her web on a random port (her settings show it): as many apps as wanted, each with her core of its own, no fixed
// port. --panel (or NINA_GRPC): her panel's gRPC address, host:port (h2c) or unix:/path; --token (or NINA_TOKEN): her
// panel's token, sent as the call's authorization. --assets (or NINA_ASSETS): her screens' www (scenes/, personas/,
// nina-icons.js). --stay: seconds a page stays over her face (600). --fake: a panel faked in the process, for a look
// at the view while developing it (the suite runs the gRPC port).
#include "fakeport.h"
#include "icons.h"
#include "presenter.h"
#ifdef NINA_QT_GRPC
#include "core.h"
#include "grpcport.h"
#endif
#ifdef NINA_QT_PROBE
#include "probe.h"
#endif
#include <QCommandLineParser>
#include <QDir>
#include <QFile>
#include <QGuiApplication>
#include <QJsonDocument>
#include <QQmlApplicationEngine>
#include <QQmlExtensionPlugin>
#include <QQuickStyle>
#include <QQuickWindow>
#include <QSocketNotifier>
#include <csignal>
#include <sys/socket.h>
#include <unistd.h>

// quitOnSignal: SIGTERM and SIGINT end the app as its window closing does (her core stopped with it), told through a
// socket pair: nothing but a write in the handler
static int sigFd[2];
static void quitOnSignal(QCoreApplication *app) {
  if (::socketpair(AF_UNIX, SOCK_STREAM, 0, sigFd) != 0) return;
  auto *n = new QSocketNotifier(sigFd[1], QSocketNotifier::Read, app);
  QObject::connect(n, &QSocketNotifier::activated, app, [app] { char c; (void)::read(sigFd[1], &c, 1); app->quit(); });
  struct sigaction sa = {};
  sa.sa_handler = [](int) { char c = 1; (void)::write(sigFd[0], &c, 1); };
  sigemptyset(&sa.sa_mask);
  sa.sa_flags = SA_RESTART;
  ::sigaction(SIGTERM, &sa, nullptr);
  ::sigaction(SIGINT, &sa, nullptr);
}

Q_IMPORT_QML_PLUGIN(NinaPlugin)

static QJsonObject fixture(const QString &dir, const QString &name) {
  QFile f(dir + "/" + name);
  return f.open(QIODevice::ReadOnly) ? QJsonDocument::fromJson(f.readAll()).object() : QJsonObject{};
}

int main(int argc, char **argv) {
  QGuiApplication app(argc, argv);
  QGuiApplication::setApplicationName("nina");
  QGuiApplication::setDesktopFileName("nina"); // the Wayland app_id
  QQuickStyle::setStyle("Basic");               // her own look on top of the plainest style

  QCommandLineParser cl;
  cl.setApplicationDescription("Nina's screens, a Qt view of her panel (panel.v1)");
  cl.addHelpOption();
  cl.addOption({"core", "her core (the nina binary), started on a socket of this app's own", "path", qEnvironmentVariable("NINA_CORE")});
  cl.addOption({"config", "her core's config", "file", qEnvironmentVariable("NINA_CONFIG")});
  cl.addOption({"panel", "her panel's gRPC address (host:port or unix:/path)", "addr", qEnvironmentVariable("NINA_GRPC")});
  cl.addOption({"token", "her panel's token", "token", qEnvironmentVariable("NINA_TOKEN")});
  cl.addOption({"assets", "her screens' www", "dir",
                qEnvironmentVariable("NINA_ASSETS", QString::fromUtf8(NINA_ASSETS_DIR))});
  cl.addOption({"size", "the window's size", "WxH", "450x800"});
  cl.addOption({"stay", "seconds a page stays over her face", "seconds", qEnvironmentVariable("NINA_QT_STAY", "600")});
  cl.addOption({"fake", "a panel faked in the process, from DIR's *.protojson.json (development only)", "dir"});
  cl.process(app);
  quitOnSignal(&app);

  const QString assets = QDir(cl.value("assets")).absolutePath();
  Port *port = nullptr;
#ifdef NINA_QT_GRPC
  Core *core = nullptr;
#endif
  if (cl.isSet("fake")) {
    auto *f = new FakePort(&app);
    const QString d = cl.value("fake");
    f->setState(fixture(d, "state.protojson.json"));
    f->setCard("host", fixture(d, "host-card.protojson.json").value("uiCard").toObject().value("card").toObject());
    f->write(fixture(d, "ascreen.protojson.json"));
    port = f;
  } else {
#ifdef NINA_QT_GRPC
    if (!cl.value("core").isEmpty()) {
      core = new Core(&app);
      if (!cl.value("panel").isEmpty()) qWarning("nina-qt: --core given: --panel not used");
      // her socket's address is known before she starts: the port made now, started when her socket is there
      const QString sock = core->socketPathFor();
      port = new GrpcPort("unix://" + sock, cl.value("token"), &app);
    } else {
      if (cl.value("panel").isEmpty()) { qCritical("nina-qt: --core PATH (her core, started here) or --panel ADDR (one running)"); return 2; }
      port = new GrpcPort(cl.value("panel"), cl.value("token"), &app);
    }
#else
    qCritical("nina-qt: built without the gRPC port (QtGrpc): only --fake");
    return 2;
#endif
  }

  auto *p = new Presenter(port, QUrl::fromLocalFile(assets + "/"), &app);
  Presenter::setInstance(p);
  QQmlApplicationEngine engine;
  engine.addImageProvider("icon", new Icons(assets));
  const QStringList wh = cl.value("size").split('x');
  engine.setInitialProperties({{"width", wh.value(0).toInt()}, {"height", wh.value(1).toInt()}, {"stay", cl.value("stay").toInt()}});
  engine.loadFromModule("Nina", "Main");
  if (engine.rootObjects().isEmpty()) return 1;
#ifdef NINA_QT_PROBE
  Probe::start(qobject_cast<QQuickWindow *>(engine.rootObjects().first()), &app);
#endif
#ifdef NINA_QT_GRPC
  if (core) {
    QObject::connect(core, &Core::ready, p, [p] { p->setFault(""); p->start(); });
    QObject::connect(core, &Core::failed, p, [p](const QString &w) { qWarning("nina-qt: %s", qPrintable(w)); p->setFault(w); });
    QObject::connect(&app, &QCoreApplication::aboutToQuit, core, &Core::stop);
    core->start(cl.value("core"), cl.value("config"));
  } else
#endif
    p->start();
  return app.exec();
}
