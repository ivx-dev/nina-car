// nina-car: her car panel (CarPanel.qml) by itself, as a car's System UI hosts it (ivx, 2026-12-21): a 370×336 item, no
// top bar of its own, in a plain view here for a look and for a render to compare with the System UI's placeholder.
//   nina-car --panel ADDR [--token T]           her panel's gRPC (host:port or unix:/path; or NINA_GRPC)
//   nina-car --fake DIR [--talk] [--card]       her panel faked from DIR's *.protojson.json (the tests' fixtures); --talk:
//                                               a short conversation in it, her reply as she says it; --card: her
//                                               tools' card open over her face
//   [--size 370x336] [--assets DIR] [--shot FILE.png [--after MS]]: the view drawn into FILE after MS (1500), then done
// Offscreen: QT_QPA_PLATFORM=offscreen; her face's shader needs QT_QUICK_BACKEND=rhi there (the software renderer draws
// her plain frames).
#include "fakeport.h"
#include "presenter.h"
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

#ifndef NINA_QT_SHARED_MODULE
Q_IMPORT_QML_PLUGIN(NinaPlugin) // the module linked in (the desktop build); shared (the car's): found on the import path
#endif

static QJsonObject fixture(const QString &dir, const QString &name) {
  QFile f(dir + "/" + name);
  return f.open(QIODevice::ReadOnly) ? QJsonDocument::fromJson(f.readAll()).object() : QJsonObject{};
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
  cl.addOption({"assets", "her screens' www", "dir", qEnvironmentVariable("NINA_ASSETS", QString::fromUtf8(NINA_ASSETS_DIR))});
  cl.addOption({"size", "the panel's size", "WxH", "370x336"});
  cl.addOption({"shot", "draw the view into FILE.png and end", "file"});
  cl.addOption({"after", "the shot after MS", "ms", "1500"});
  cl.process(app);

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
  if (fake && cl.isSet("talk")) { // a person's turn, her reply as she says it, and the next turn of theirs
    QTimer::singleShot(300, fake, [fake] {
      fake->push({{"turn", QJsonObject{{"text", "How long to the office?"}}}});
      fake->push({{"said", QJsonObject{{"text", "Twenty-four minutes, "}}}});
      fake->push({{"said", QJsonObject{{"text", "with light traffic on the ring road."}}}});
      fake->push({{"replyDone", QJsonObject{{"said", "Twenty-four minutes, with light traffic on the ring road."}}}});
      fake->push({{"turn", QJsonObject{{"text", "Make it a bit warmer."}}}});
      fake->push({{"said", QJsonObject{{"text", "Done: 22 degrees."}}}});
    });
  }

  const QStringList wh = cl.value("size").split('x');
  QQuickView view;
  view.setResizeMode(QQuickView::SizeRootObjectToView);
  view.setColor(Qt::black);
  view.resize(wh.value(0).toInt(), wh.value(1).toInt());
  view.loadFromModule("Nina", "CarPanel");
  if (view.status() == QQuickView::Error) return 1;
  view.show();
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
