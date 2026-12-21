// tst_qml: her catalog, a plugin's card, her settings and Home in QML, on a fake panel (QtQuickTest: tst_*.qml here).
// The context: fake (FakePort), fixtures.json(name) (the protojson fixtures, fsttm-live's).
#include "fakeport.h"
#include "icons.h"
#include "presenter.h"
#include <QFile>
#include <QJsonDocument>
#include <QQmlContext>
#include <QQmlEngine>
#include <QQmlExtensionPlugin>
#include <QQuickStyle>
#include <QtQuickTest>

#ifndef NINA_QT_SHARED_MODULE
Q_IMPORT_QML_PLUGIN(NinaPlugin)
#endif

class Fixtures : public QObject {
  Q_OBJECT
public:
  using QObject::QObject;
  Q_INVOKABLE QJsonObject json(const QString &name) const {
    QFile f(QString(FIXTURES) + "/" + name);
    return f.open(QIODevice::ReadOnly) ? QJsonDocument::fromJson(f.readAll()).object() : QJsonObject{};
  }
};

class Setup : public QObject {
  Q_OBJECT
public slots:
  void applicationAvailable() { QQuickStyle::setStyle("Basic"); }
  void qmlEngineAvailable(QQmlEngine *engine) {
    auto *fx = new Fixtures(this);
    fake = new FakePort(this);
    fake->setState(fx->json("state.protojson.json"));
    fake->setCard("host", fx->json("host-card.protojson.json").value("uiCard").toObject().value("card").toObject());
    fake->write(fx->json("ascreen.protojson.json"), false);
    auto *p = new Presenter(fake, QUrl::fromLocalFile(QString::fromUtf8(NINA_ASSETS_DIR) + "/"), this);
    Presenter::setInstance(p);
    engine->addImageProvider("icon", new Icons(QString::fromUtf8(NINA_ASSETS_DIR)));
    engine->rootContext()->setContextProperty("fake", fake);
    engine->rootContext()->setContextProperty("fixtures", fx);
    p->start();
  }

private:
  FakePort *fake = nullptr;
};

QUICK_TEST_MAIN_WITH_SETUP(nina, Setup)
#include "tst_qml.moc"
