// nina-car: her car panel (CarPanel.qml) by itself, as a car's System UI hosts it (ivx; the owner, 2026-12-23: 370×400):
// her own window, in a plain view here for a look and for a render to compare with the System UI's.
//   nina-car --panel ADDR [--token T]           her panel's gRPC (host:port or unix:/path; or NINA_GRPC)
//   nina-car --fake DIR [--talk] [--card]       her panel faked from DIR's *.protojson.json (the tests' fixtures), and a
//                                               host that takes her asks (said on stderr); --talk:
//                                               a short conversation in it, her reply as she says it; --card: her
//                                               tools' card open over her face
//   [--size 370x400] [--assets DIR] [--shot FILE.png [--after MS]]: the view drawn into FILE after MS (1500), then done
//   --ivx-control [--app-id ivx-nina]: the IVX System UI's persona component (contract ivx.persona/1, ivxcontrol.h):
//                                               her own frameless window, placed and shown by the System UI's lines
//                                               on stdin, reported on stdout; stdin closed: she ends
// Installed (the car build): her www and the module Nina are found beside her (../share/nina/www, the QML dir).
// Offscreen: QT_QPA_PLATFORM=offscreen; her face's shader needs QT_QUICK_BACKEND=rhi there (the software renderer draws
// her plain frames).
#include "fakeport.h"
#include "ivxcontrol.h"
#include "presenter.h"
#ifdef NINA_QT_PROBE
#include "probe.h"
#endif
#ifdef NINA_QT_GRPC
#include "grpcport.h"
#endif
#include <QCommandLineParser>
#include <QDir>
#include <QFile>
#include <QGuiApplication>
#include <QJsonDocument>
#include <QQmlEngine>
#include <QQmlExtensionPlugin>
#include <QQuickStyle>
#include <QQuickView>
#include <QTimer>
#include <chrono>
#include <cstdio>
#include <thread>
#include <unistd.h>

#ifndef NINA_QT_SHARED_MODULE
Q_IMPORT_QML_PLUGIN(NinaPlugin) // the module linked in (the desktop build); shared (the car's): found on the import path
#endif

static QJsonObject fixture(const QString &dir, const QString &name) {
  QFile f(dir + "/" + name);
  return f.open(QIODevice::ReadOnly) ? QJsonDocument::fromJson(f.readAll()).object() : QJsonObject{};
}

// a path relative to her binary (the car build's installed layout), if it is there
static QString besideHer(const char *rel) {
  const QString d = QDir(QCoreApplication::applicationDirPath()).absoluteFilePath(QString::fromUtf8(rel));
  return *rel && QDir(d).exists() ? QDir::cleanPath(d) : QString();
}

int main(int argc, char **argv) {
  QGuiApplication app(argc, argv);
  QGuiApplication::setApplicationName("nina-car");
  QQuickStyle::setStyle("Basic");
  QCommandLineParser cl;
  cl.setApplicationDescription("Nina's car panel (CarPanel), by itself");
  cl.addHelpOption();
  cl.addOption({"panel", "her panel's gRPC address", "addr", qEnvironmentVariable("NINA_GRPC")});
  cl.addOption({"token", "her panel's token", "token", qEnvironmentVariable("NINA_TOKEN")});
  cl.addOption({"fake", "her panel faked from DIR's fixtures", "dir"});
  cl.addOption({"talk", "with --fake: a short conversation"});
  cl.addOption({"card", "with --fake: her tools' card open (the fixtures' screen record)"});
  QString www = besideHer(NINA_ASSETS_REL);
  if (www.isEmpty()) www = QString::fromUtf8(NINA_ASSETS_DIR);
  cl.addOption({"assets", "her screens' www", "dir", qEnvironmentVariable("NINA_ASSETS", www)});
  cl.addOption({"size", "the panel's size", "WxH", "370x400"});
  cl.addOption({"shot", "draw the view into FILE.png and end", "file"});
  cl.addOption({"after", "the shot after MS", "ms", "1500"});
  cl.addOption({"ivx-control", "the IVX System UI's persona component (ivx.persona/1 on stdin/stdout)"});
  cl.addOption({"app-id", "with --ivx-control: her window's app id (Wayland app_id)", "id", "ivx-nina"});
  cl.process(app);
  const bool ivx = cl.isSet("ivx-control");
  if (ivx) QGuiApplication::setDesktopFileName(cl.value("app-id")); // before her window: agl-shell places her by it

  Port *port = nullptr;
  FakePort *fake = nullptr;
  if (cl.isSet("fake")) {
    fake = new FakePort(&app);
    const QString d = cl.value("fake");
    fake->setState(fixture(d, "state.protojson.json"));
    if (cl.isSet("card")) { // a card of her tools open over her face (the fixtures' screen record)
      fake->setCard("host", fixture(d, "host-card.protojson.json").value("uiCard").toObject().value("card").toObject());
      fake->write(fixture(d, "ascreen.protojson.json"), false);
    }
    port = fake;
  }
#ifdef NINA_QT_GRPC
  else if (!cl.value("panel").isEmpty()) port = new GrpcPort(cl.value("panel"), cl.value("token"), &app);
#endif
  if (!port) { qCritical("nina-car: --panel ADDR (or NINA_GRPC), or --fake DIR"); return 2; }
  auto *p = new Presenter(port, QUrl::fromLocalFile(QDir(cl.value("assets")).absolutePath() + "/"), &app);
  Presenter::setInstance(p);
  p->start();
  if (fake) { // a look as a car shows her: a host that takes her two asks, here only told on stderr
    p->setHostAsks(true);
    QObject::connect(p, &Presenter::hostAsk, &app, [](const QString &what) { qInfo("nina-car: asked of her host: %s", qPrintable(what)); });
  }
  if (fake && cl.isSet("talk")) { // a person's turn, her reply as she says it, and the next turn of theirs
    QTimer::singleShot(300, fake, [fake] {
      fake->push({{"turn", QJsonObject{{"text", "How long to the office?"}}}});
      fake->push({{"said", QJsonObject{{"text", "Twenty-four minutes, "}}}});
      fake->push({{"said", QJsonObject{{"text", "with light traffic on the ring road."}}}});
      fake->push({{"replyDone", QJsonObject{{"said", "Twenty-four minutes, with light traffic on the ring road."}}}});
      fake->push({{"turn", QJsonObject{{"text", "Will it rain when I get there?"}}}}); // read-only: the car acts on nothing
      fake->push({{"said", QJsonObject{{"text", "Not before evening: dry until nine."}}}});
    });
  }

  const QStringList wh = cl.value("size").split('x');
  QQuickView view;
  view.setResizeMode(QQuickView::SizeRootObjectToView);
  view.setColor(Qt::black);
  view.resize(wh.value(0).toInt(), wh.value(1).toInt());
  if (const QString qml = besideHer(NINA_QML_REL); !qml.isEmpty()) view.engine()->addImportPath(qml);
  view.loadFromModule("Nina", "CarPanel");
  if (view.status() == QQuickView::Error) return 1;
  if (ivx) { // her window exists, hidden until the System UI places it
    view.setFlags(Qt::Window | Qt::FramelessWindowHint);
    view.setTitle(cl.value("app-id"));
    view.create();
    auto *control = new IvxControl(&view, STDIN_FILENO, stdout, [&app] {
      std::thread([] { // ended within 1 s, whatever her shutdown does
        std::this_thread::sleep_for(std::chrono::milliseconds(900));
        ::_exit(0);
      }).detach();
      app.quit();
    }, IvxControl::nopos(QGuiApplication::platformName()), &app);
    // contract 2: what stands for her in the System UI's bar shows her mood, and her picture's home and "small"
    // buttons are its doing (shown by the view only while it takes them)
    control->state(p->mood().toLatin1());
    QObject::connect(p, &Presenter::moodChanged, control, [p, control] { control->state(p->mood().toLatin1()); });
    QObject::connect(control, &IvxControl::asksChanged, p, [p, control] { p->setHostAsks(control->asks()); });
    QObject::connect(p, &Presenter::hostAsk, control, [control](const QString &what) { control->ask(what); });
    control->ready(cl.value("app-id"));
    return app.exec();
  }
  view.show();
#ifdef NINA_QT_PROBE
  Probe::start(&view, &app); // the test probe (desktop build; on only with NINA_QT_PROBE=127.0.0.1:PORT)
#endif
  if (cl.isSet("shot")) {
    const QString file = cl.value("shot");
    QTimer::singleShot(cl.value("after").toInt(), &app, [&view, &app, file] {
      const bool ok = view.grabWindow().save(file);
      if (!ok) qCritical("nina-car: %s not written", qPrintable(file));
      app.exit(ok ? 0 : 1);
    });
  }
  return app.exec();
}
