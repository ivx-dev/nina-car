// pagehost.h: her car pages in Nina Qt's web view, as the car's System UI has them (ivx-hmi ivi-core/web/WebPages.cpp),
// where her core is the car's (nina-car-core) and no IVI Core is there: the pages' files and their two scripts
// (/-/ivx.js, /-/nina.js) unchanged, under the car's own scheme (ivx-card://NAME/...), and what a page asks its plugin
// ("page": {path, body}) sent to her core at her pages' own door (-pages; nina-car core/carcore/pagedoor.go). What
// her panel tells the page comes back as the car's System UI tells it (ivx.told, ivx.heard). Nothing here reads either.
#pragma once
#include <QHash>
#include <QObject>
#include <QPointer>
#include <QWebEngineUrlSchemeHandler>
#include <memory>

class QGrpcServerStream;
namespace nina::car::pages::v1::Pages { class Client; }

class PageHost : public QWebEngineUrlSchemeHandler {
  Q_OBJECT
public:
  // root: where the pages are: plugins/NAME/web/ and ivi-core/web/{ivx,nina}.js (an ivx-hmi checkout, until the
  // pages move to nina-car); door: her pages' door ("unix:/path")
  PageHost(const QString &root, const QString &door, QObject *parent = nullptr);
  ~PageHost() override;
  static void registerScheme(); // before the application (QWebEngineUrlScheme)
  static QString page(const QString &name) { return "ivx-card://" + name + "/index.html?kind=full"; }
  // attach: the handler on a QML web view's profile (QQuickWebEngineProfile)
  Q_INVOKABLE void attach(QObject *profile);
  // ids: a page's plugin id in the ledger (ivx manifests/addresses.yaml), by its name; 0: not hers
  static quint32 id(const QString &name);
  void requestStarted(QWebEngineUrlRequestJob *job) override;

signals:
  // tell: JavaScript for the page of that plugin (the car's System UI's ivx.told and ivx.heard)
  void tell(const QString &plugin, const QString &js);

private:
  void listen(const QString &plugin);
  QString root_;
  std::unique_ptr<nina::car::pages::v1::Pages::Client> client_;
  QHash<QString, std::shared_ptr<QGrpcServerStream>> streams_;
};
