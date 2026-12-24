// nina-qt: her screens as a Qt/QML view of her panel (panel.v1 over gRPC). nina-live docs/design/qt-view.md.
//   nina-qt [--core PATH] [--prepare CMD]     her profiles: a picker of them and "Add" (a browser's profiles)
//   nina-qt --profile ID [--core PATH]        a profile's window: its core (nina-local -home DIR); open: to the front
//   nina-qt --core PATH [--config FILE]       her core started by the app, on a socket of its own
//   nina-qt --panel ADDR [--token T]          a core already running (the car's, a test's bridge)
//   [--assets DIR] [--size 450x800] [--stay SECONDS]
// --core (or NINA_CORE): the nina binary, started with --config (or NINA_CONFIG), her gRPC on this app's own Unix socket
// and her web on a random port (her settings show it): as many apps as wanted, each with her core of its own, no fixed
// port. --panel (or NINA_GRPC): her panel's gRPC address, host:port (h2c) or unix:/path; --token (or NINA_TOKEN): her
// panel's token, sent as the call's authorization. --assets (or NINA_ASSETS): her screens' www (scenes/, personas/,
// nina-icons.js). --stay: seconds a page stays over her face (600). --fake: a panel faked in the process, for a look
// at the view while developing it (the suite runs the gRPC port).
// Her profiles (Profiles: nina-live docs/design/qt-view.md step 7b): --profile ID (or the picker's choice) is her core
// with -home its folder and its own stable socket. One window per profile: launched again, its open window comes to
// the front and the launch ends (Instance). One profile hears at a time: the one whose window was activated last
// (Front: the others aside).
// --prepare (or NINA_QT_PREPARE): what prepares a new profile's folder (CMD prepare DIR). Its window's desktop file name
// is nina-<id> (its GNOME launcher's StartupWMClass): its windows grouped apart.
#include "fakeport.h"
#include "icons.h"
#ifdef NINA_QT_WEBENGINE
#include <QtWebEngineQuick/qtwebenginequickglobal.h>
#endif
#include "presenter.h"
#include "instance.h"
#include "senses.h"
#include "profiles.h"
#include <QFileInfo>
#ifdef NINA_QT_GRPC
#include "core.h"
#ifdef NINA_QT_WEBENGINE
#include "pagehost.h"
#endif
#include "grpcport.h"
#endif
#ifdef NINA_QT_GOOGLE
#include "googlesetup.h"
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
#include <QQmlContext>
#include <QQmlExtensionPlugin>
#include <QQuickStyle>
#include <QQuickWindow>
#include <QSocketNotifier>
#include <QSurfaceFormat>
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
  // this launch's activation token (GNOME's, for the app it launched): given to the window it raises, if one is open;
  // read before Qt does (its Wayland plugin takes it at the first activation)
  const QString token = qEnvironmentVariable("XDG_ACTIVATION_TOKEN", qEnvironmentVariable("DESKTOP_STARTUP_ID"));
  // Eight bits a colour: Qt takes the first that EGL offers, on a virtual or embedded GPU 5-6-5, and dark areas turn
  // green. The other fields stay as they are by default.
  QSurfaceFormat format = QSurfaceFormat::defaultFormat();
  format.setRedBufferSize(8);
  format.setGreenBufferSize(8);
  format.setBlueBufferSize(8);
  QSurfaceFormat::setDefaultFormat(format);
#ifdef NINA_QT_WEBENGINE
  QtWebEngineQuick::initialize(); // Google's pages in her window: before the application, as WebEngine asks
#ifdef NINA_QT_GRPC
  PageHost::registerScheme(); // her car pages (ivx-card://), where her core is the car's
#endif
#endif
  QGuiApplication app(argc, argv);
  QGuiApplication::setApplicationName("nina");
  QGuiApplication::setDesktopFileName("nina"); // the Wayland app_id
  QQuickStyle::setStyle("Basic");               // her own look on top of the plainest style

  QCommandLineParser cl;
  cl.setApplicationDescription("Nina's screens, a Qt view of her panel (panel.v1)");
  cl.addHelpOption();
  cl.addOption({"profile", "her profile (its folder her core's home)", "id"});
  cl.addOption({"prepare", "what prepares a new profile's folder (CMD prepare DIR)", "cmd", qEnvironmentVariable("NINA_QT_PREPARE")});
  cl.addOption({"core", "her core (nina, or nina-local for profiles), started on a socket of this app's own", "path", qEnvironmentVariable("NINA_CORE")});
  cl.addOption({"config", "her core's config", "file", qEnvironmentVariable("NINA_CONFIG")});
  cl.addOption({"core-args", "more arguments of her core, space separated (the car's: -rules DIR -sound)", "args", qEnvironmentVariable("NINA_CORE_ARGS")});
  cl.addOption({"pages", "her car pages, where her core is the car's: an ivx-hmi checkout (plugins/NAME/web, ivi-core/web)", "dir", qEnvironmentVariable("NINA_QT_PAGES")});
  cl.addOption({"panel", "her panel's gRPC address (host:port or unix:/path)", "addr", qEnvironmentVariable("NINA_GRPC")});
  cl.addOption({"token", "her panel's token", "token", qEnvironmentVariable("NINA_TOKEN")});
  cl.addOption({"assets", "her screens' www", "dir",
                qEnvironmentVariable("NINA_ASSETS", QString::fromUtf8(NINA_ASSETS_DIR))});
  cl.addOption({"size", "the window's size", "WxH", "450x800"});
  cl.addOption({"stay", "seconds a page stays over her face", "seconds", qEnvironmentVariable("NINA_QT_STAY", "600")});
  cl.addOption({"house", "another Nina on this machine (her panel's URL, e.g. http://127.0.0.1:8770): aside while a profile's "
                         "window is in front, and the microphone the window's only while it is", "url", qEnvironmentVariable("NINA_QT_HOUSE")});
  cl.addOption({"fake", "a panel faked in the process, from DIR's *.protojson.json (development only)", "dir"});
  cl.process(app);
  quitOnSignal(&app);

  const QString assets = QDir(cl.value("assets")).absolutePath();
  const QStringList wh = cl.value("size").split('x');
  QQmlApplicationEngine engine;
  // her face's senses (senses.h): this machine's sound, read while she speaks or listens; not offscreen (the tests'):
  // NINA_QT_MIC another source than the default; NINA_QT_GAZE_FLIP=1 the microphone's channels the other way round
  if (QGuiApplication::platformName() != "offscreen" && Senses::available()) {
    auto *senses = new Senses(&app);
    senses->setMic(qEnvironmentVariable("NINA_QT_MIC"), qEnvironmentVariable("NINA_QT_GAZE_FLIP") == "1" ? -8 : 8);
    engine.rootContext()->setContextProperty("Senses", senses);
  }
  engine.addImageProvider("icon", new Icons(assets));
  auto *profiles = new Profiles(QCoreApplication::applicationFilePath(), cl.value("core").isEmpty() ? QString() : QFileInfo(cl.value("core")).absoluteFilePath(), cl.value("prepare"), &app);
  profiles->setHouse(cl.value("house"));
  Profiles::setInstance(profiles);
#ifdef NINA_QT_PROBE
  Probe *probe = nullptr;
#endif
  // show: a window of the module (Main, Picker), the probe on it
  const auto show = [&](const char *which, const QVariantMap &props) -> QQuickWindow * {
    QVariantMap all = props;
    all.insert("width", wh.value(0).toInt());
    all.insert("height", wh.value(1).toInt());
    engine.setInitialProperties(all);
    engine.loadFromModule("Nina", which);
    auto *w = engine.rootObjects().isEmpty() ? nullptr : qobject_cast<QQuickWindow *>(engine.rootObjects().last());
#ifdef NINA_QT_PROBE
    if (w && !probe) probe = Probe::start(w, &app);
    else if (w) probe->setWindow(w);
#endif
    return w;
  };

  // view: her screen on a port; started when her core is (core: started here or attached), else at once
  Presenter *p = nullptr;
  const auto view = [&](Port *port, const QString &profile, bool fresh) -> bool {
    p = new Presenter(port, QUrl::fromLocalFile(assets + "/"), &app);
    Presenter::setInstance(p);
    p->setProfile(profile, fresh);
    if (!profile.isEmpty())
      QObject::connect(p, &Presenter::stateChanged, profiles, [p, profiles, profile] { profiles->setAccount(profile, p->account()); });
    return show("Main", {{"stay", cl.value("stay").toInt()}}) != nullptr;
  };

#ifdef NINA_QT_GRPC
  // profile: its window, its core started on its folder or attached to the one answering on its socket
  // profile: its window here (Opened), or its window already open told to come to the front (Raised: this launch
  // ends), or not (Failed)
  enum Opened { Failed, Raised, Opened_ };
  const auto profile = [&](const QString &id, bool fresh) -> int {
    if (!Profiles::validId(id) || !QFileInfo::exists(Profiles::dir(id))) { qCritical("nina-qt: no profile %s", qPrintable(id)); return Failed; }
    if (Instance::tell(id, token)) { qInfo("nina-qt: her profile %s is open: brought to the front", qPrintable(id)); return Raised; }
    if (cl.value("core").isEmpty()) { qCritical("nina-qt: --core PATH (nina-local): her profile's core"); return Failed; }
    auto *instance = new Instance(id, &app);
    if (!instance->listen()) { // opened meanwhile (two launches at once): that one's
      delete instance;
      return Instance::tell(id, token) ? Raised : Failed;
    }
    QGuiApplication::setDesktopFileName("nina-" + id);
    const QString sock = Profiles::socketFor(id);
    auto *core = new Core(&app);
    core->setSocket(sock);
#ifdef NINA_QT_GOOGLE
    // her Google setup in her window (the user, 2026-12-22): its files in her profile's folder, her core's HOME; done,
    // her core started again to read her keys
    auto *setup = new GoogleSetup(&app);
    setup->setHome(Profiles::dir(id));
    GoogleSetup::setInstance(setup);
#ifdef NINA_QT_WEBENGINE
    setup->setInWindow(qEnvironmentVariable("NINA_QT_SIGNIN") != "browser"); // Google's pages in her window (a car has no browser); NINA_QT_SIGNIN=browser: the browser
#endif
    QObject::connect(setup, &GoogleSetup::restartWanted, core, [core] { core->restart(); });
#endif
    if (!view(new GrpcPort("unix://" + sock, cl.value("token"), &app), id, fresh)) return false;
#ifdef NINA_QT_GOOGLE
    p->setNativeSetup(setup->available()); // no client in the profile: her panel's page, as before
#endif
#ifdef NINA_QT_WEBENGINE
    p->setWebPages(qEnvironmentVariable("NINA_QT_SETTINGS") != "qt"); // her settings: Live's cards in her window; NINA_QT_SETTINGS=qt: her Qt cards
#endif
    QObject::connect(core, &Core::ready, p, [pr = p] { pr->setFault(""); pr->start(); });
    QObject::connect(core, &Core::failed, p, [pr = p](const QString &w) { qWarning("nina-qt: %s", qPrintable(w)); pr->setFault(w); });
    QObject::connect(&app, &QCoreApplication::aboutToQuit, core, &Core::stop);
    // one profile hears at a time: the one whose window was activated last (Front)
    auto *front = new Front(id, Front::path(), &app);
    QObject::connect(front, &Front::asideChanged, p, [pr = p](bool aside) { pr->setAside(aside); });
    auto *win = qobject_cast<QQuickWindow *>(engine.rootObjects().last());
    QObject::connect(win, &QWindow::activeChanged, front, [front, win] { if (win->isActive()) front->take(); });
    if (win->isActive()) front->take();
    // another Nina on this machine (the house's): the microphone this window's only while it is in front; she aside
    // meanwhile (House), and hearing again when no profile's window is in front
    if (const QUrl house(cl.value("house")); house.isValid() && !house.isEmpty()) {
      auto *h = new House(house, &app);
      QObject::connect(front, &Front::inFrontChanged, h, &House::inFront);
      QObject::connect(front, &Front::released, h, &House::free);
      // shared only while she hears (her mic on, her panel answering): else this window hears in front or behind
      QObject::connect(h, &House::hearsChanged, front, &Front::setShared);
      h->watch();
      if (front->inFront()) h->inFront(true);
      // behind (another app in front, the window closed): the front given up, unless another window of hers took it
      QObject::connect(win, &QWindow::activeChanged, front, [front, win] {
        if (!win->isActive()) QTimer::singleShot(400, front, [front, win] { if (!win->isActive()) front->release(); });
      });
      QObject::connect(&app, &QCoreApplication::aboutToQuit, h, &House::quitting);
      QObject::connect(&app, &QCoreApplication::aboutToQuit, front, &Front::release);
    }
    // a second launch of this profile: this window to the front (Wayland: with that launch's activation token)
    QObject::connect(instance, &Instance::raise, win, [win, pr = p](const QString &t) {
      if (!t.isEmpty()) qputenv("XDG_ACTIVATION_TOKEN", t.toUtf8());
      win->show();
      win->raise();
      win->requestActivate();
      pr->countRaise();
    });
    // her setup done in the browser (her core back from its restart): her window to the front again
    QObject::connect(p, &Presenter::setupDone, win, [win] { win->show(); win->raise(); win->requestActivate(); });
    core->setExtra(cl.value("core-args").split(' ', Qt::SkipEmptyParts));
    core->startHome(cl.value("core"), Profiles::dir(id));
#ifdef NINA_QT_WEBENGINE
    // her core the car's: her settings are the car's page, its calls at her pages' own door (pagehost.h)
    if (Core::isCar(cl.value("core")) && !cl.value("pages").isEmpty())
      p->setPageHost(new PageHost(QDir(cl.value("pages")).absolutePath(), "unix:" + core->pagesSocket(), &app));
#endif
    return Opened_;
  };
#endif

  if (cl.isSet("fake")) {
    auto *f = new FakePort(&app);
    const QString d = cl.value("fake");
    f->setState(fixture(d, "state.protojson.json"));
    f->setCard("host", fixture(d, "host-card.protojson.json").value("uiCard").toObject().value("card").toObject());
    f->write(fixture(d, "ascreen.protojson.json"));
    if (!view(f, "", false)) return 1;
    p->start();
    return app.exec();
  }
#ifdef NINA_QT_GRPC
  if (cl.isSet("profile")) {
    const int r = profile(cl.value("profile"), false);
    if (r == Failed) return 2;
    if (r == Raised) return 0;
    return app.exec();
  }
  if (!cl.value("panel").isEmpty()) {
    if (!view(new GrpcPort(cl.value("panel"), cl.value("token"), &app), "", false)) return 1;
    p->start();
    return app.exec();
  }
  if (!cl.value("config").isEmpty()) { // one core of this window's own, on its config (no profile)
    if (cl.value("core").isEmpty()) { qCritical("nina-qt: --config needs --core PATH"); return 2; }
    auto *core = new Core(&app);
    const QString sock = core->socketPathFor();
    if (!view(new GrpcPort("unix://" + sock, cl.value("token"), &app), "", false)) return 1;
    QObject::connect(core, &Core::ready, p, [pr = p] { pr->setFault(""); pr->start(); });
    QObject::connect(core, &Core::failed, p, [pr = p](const QString &w) { qWarning("nina-qt: %s", qPrintable(w)); pr->setFault(w); });
    QObject::connect(&app, &QCoreApplication::aboutToQuit, core, &Core::stop);
    core->start(cl.value("core"), cl.value("config"));
    return app.exec();
  }
  // her profiles: the picker; the one chosen (or added) becomes this process's window
  QQuickWindow *picker = show("Picker", {});
  if (!picker) return 1;
  QObject::connect(profiles, &Profiles::chosen, &app, [&, picker](const QString &id, bool fresh) {
    const int r = profile(id, fresh);
    if (r == Failed) return;
    if (r == Raised) { app.quit(); return; } // its window, open: to the front; the picker done
    picker->close();
    picker->deleteLater();
  }, Qt::QueuedConnection);
  return app.exec();
#else
  qCritical("nina-qt: built without the gRPC port (QtGrpc): only --fake");
  return 2;
#endif
}
