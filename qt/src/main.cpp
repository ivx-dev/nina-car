// nina-qt: her screens as a Qt/QML view of her panel (panel.v1 over gRPC). nina-live docs/design/qt-view.md.
//   nina-qt --panel 127.0.0.1:8771 [--token T] [--assets DIR] [--size 1280x400]
// --panel (or NINA_GRPC): her panel's gRPC address (h2c); --token (or NINA_TOKEN): her panel's token, sent as the
// call's authorization; --assets (or NINA_ASSETS): her screens' www (scenes/, nina-icons.js). --fake: a panel faked in
// the process, for a look at the view while developing it (the suite runs the gRPC port).
#include "fakeport.h"
#include "icons.h"
#include "presenter.h"
#ifdef NINA_QT_GRPC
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
  cl.addOption({"panel", "her panel's gRPC address (host:port)", "addr", qEnvironmentVariable("NINA_GRPC")});
  cl.addOption({"token", "her panel's token", "token", qEnvironmentVariable("NINA_TOKEN")});
  cl.addOption({"assets", "her screens' www", "dir",
                qEnvironmentVariable("NINA_ASSETS", QString::fromUtf8(NINA_ASSETS_DIR))});
  cl.addOption({"size", "the window's size", "WxH", "1280x400"});
  cl.addOption({"fake", "a panel faked in the process, from DIR's *.protojson.json (development only)", "dir"});
  cl.process(app);

  const QString assets = QDir(cl.value("assets")).absolutePath();
  Port *port = nullptr;
  if (cl.isSet("fake")) {
    auto *f = new FakePort(&app);
    const QString d = cl.value("fake");
    f->setState(fixture(d, "state.protojson.json"));
    f->setCard("host", fixture(d, "host-card.protojson.json").value("uiCard").toObject().value("card").toObject());
    f->write(fixture(d, "ascreen.protojson.json"));
    port = f;
  } else {
#ifdef NINA_QT_GRPC
    if (cl.value("panel").isEmpty()) { qCritical("nina-qt: --panel (or NINA_GRPC): her panel's gRPC address"); return 2; }
    port = new GrpcPort(cl.value("panel"), cl.value("token"), &app);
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
  engine.setInitialProperties({{"width", wh.value(0).toInt()}, {"height", wh.value(1).toInt()}});
  engine.loadFromModule("Nina", "Main");
  if (engine.rootObjects().isEmpty()) return 1;
#ifdef NINA_QT_PROBE
  Probe::start(qobject_cast<QQuickWindow *>(engine.rootObjects().first()), &app);
#endif
  p->start();
  return app.exec();
}
