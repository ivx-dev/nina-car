// pagehost.h: her car pages in Nina Qt's web views, as the car's System UI has them (ivx-hmi ivi-core/web/WebPages.cpp),
// where her core is the car's (nina-car-core) and no IVI Core is there: the pages' files and their two scripts
// (/-/ivx.js, /-/nina.js) unchanged, under the car's own scheme (ivx-card://NAME/...), and what a page asks its plugin
// ("page": {path, body}) sent to her core at her pages' own door (-pages; nina-car core/carcore/pagedoor.go). What
// her core tells a page comes back as the car's System UI tells it (ivx.told with the page's state, ivx.heard).
// Nothing here reads either.
//
// One link per web view (PageView), as the car has (WebPages.cpp: a profile and a link for each): its look (the line
// under the title, its height) is that view's alone, and a page may ask only of its own plugin.
#pragma once
#include <QHash>
#include <QPointer>
#include <QObject>
#include <QWebEngineUrlSchemeHandler>
#include <memory>

class QGrpcServerStream;
class PageHost;
namespace nina::car::pages::v1::Pages { class Client; }

// PageView: one web view's link: the scheme's handler on its profile, its look, and what the page is told
class PageView : public QWebEngineUrlSchemeHandler {
  Q_OBJECT
  Q_PROPERTY(QString line READ line NOTIFY looked)
  Q_PROPERTY(double height READ height NOTIFY looked)
public:
  PageView(PageHost *host, QObject *parent) : QWebEngineUrlSchemeHandler(parent), host_(host) {}
  void requestStarted(QWebEngineUrlRequestJob *job) override;
  QString line() const { return line_; }
  double height() const { return height_; }
  void look(const QString &line, double height);

signals:
  void looked();
  // tell: JavaScript for the page of that plugin (the car's System UI's ivx.told and ivx.heard): runJavaScript it
  void tell(const QString &plugin, const QString &js);

private:
  PageHost *host_;
  QString line_;
  double height_ = 0;
};

class PageHost : public QObject {
  Q_OBJECT
public:
  // root: where the pages are: plugins/NAME/web/, ivi-core/web/{ivx,nina}.js and ivi-core/catalog/scenes (an ivx-hmi
  // checkout, until the pages move to nina-car); door: her pages' door ("unix:/path")
  PageHost(const QString &root, const QString &door, QObject *parent = nullptr);
  ~PageHost() override;
  static void registerScheme(); // before the application (QWebEngineUrlScheme)
  static QString page(const QString &name, const QString &kind) { return "ivx-card://" + name + "/index.html?kind=" + kind; }
  // view: a QML web view's profile (QQuickWebEngineProfile, one per view) given its link
  Q_INVOKABLE QObject *view(QObject *profile);
  // id: a page's plugin id in the ledger (ivx manifests/addresses.yaml), by its name; 0: not hers
  static quint32 id(const QString &name);
  void serve(PageView *view, QWebEngineUrlRequestJob *job);

private:
  void listen(const QString &plugin);
  void tellAll(const QString &plugin, const QString &js);
  QString told(const QString &plugin) const;
  QString root_;
  std::unique_ptr<nina::car::pages::v1::Pages::Client> client_;
  QHash<QString, std::shared_ptr<QGrpcServerStream>> streams_;
  QHash<QString, QByteArray> states_; // a page's state as her core last told it (its JSON)
  QList<PageView *> views_;
};
