// pagehost.cpp: see pagehost.h.
#include "pagehost.h"
#include "grpcport.h"
#include <QPointer>
#include "pages.qpb.h"
#include "pages_client.grpc.qpb.h"
#include <QBuffer>
#include <QFile>
#include <QFileInfo>
#include <QGrpcCallOptions>
#include <QGrpcHttp2Channel>
#include <QGrpcServerStream>
#include <QJsonDocument>
#include <QJsonObject>
#include <QMimeDatabase>
#include <QRegularExpression>
#include <QWebEngineUrlRequestJob>
#include <QWebEngineUrlScheme>
#include <QtWebEngineQuick/QQuickWebEngineProfile>

using namespace nina::car::pages::v1;
static constexpr auto Scheme = "ivx-card";

PageHost::PageHost(const QString &root, const QString &door, QObject *parent)
    : QObject(parent), root_(root), client_(std::make_unique<Pages::Client>()) {
  client_->attachChannel(std::make_shared<QGrpcHttp2Channel>(GrpcPort::url(door)));
}
PageHost::~PageHost() = default;

void PageHost::registerScheme() {
  QWebEngineUrlScheme s(Scheme);
  s.setSyntax(QWebEngineUrlScheme::Syntax::Host);
  s.setFlags(QWebEngineUrlScheme::SecureScheme | QWebEngineUrlScheme::CorsEnabled | QWebEngineUrlScheme::FetchApiAllowed);
  QWebEngineUrlScheme::registerScheme(s);
}

QObject *PageHost::view(QObject *profile) {
  auto *p = qobject_cast<QQuickWebEngineProfile *>(profile);
  if (!p) return nullptr;
  if (auto *had = const_cast<QWebEngineUrlSchemeHandler *>(p->urlSchemeHandler(Scheme))) return had;
  auto *v = new PageView(this, p);
  views_.append(v);
  connect(v, &QObject::destroyed, this, [this, v] { views_.removeAll(v); });
  p->installUrlSchemeHandler(Scheme, v);
  return v;
}

void PageView::requestStarted(QWebEngineUrlRequestJob *job) { host_->serve(this, job); }

void PageView::look(const QString &line, double height) {
  if (line == line_ && height == height_) return;
  line_ = line;
  height_ = height;
  emit looked();
}

void PageHost::tellAll(const QString &plugin, const QString &js) {
  for (auto *v : std::as_const(views_)) emit v->tell(plugin, js);
}

// told: what the page is told of her (the car's System UI's ivx.told): there, its state as her core last told it; the
// desktop is parked, so text may be typed
QString PageHost::told(const QString &plugin) const {
  const QByteArray st = states_.value(plugin, "{}");
  return "ivx.told({available: true, link: 'up', typing: true, state: " + QString::fromUtf8(st) + "})";
}

quint32 PageHost::id(const QString &name) {
  static const QHash<QString, quint32> ids{{"settings", 16}, {"agenda", 13}};
  return ids.value(name);
}

static QGrpcCallOptions of(const QString &plugin) {
  QGrpcCallOptions o;
  o.setMetadata(QMultiHash<QByteArray, QByteArray>{{"plugin", QByteArray::number(PageHost::id(plugin))}});
  return o;
}

static void answer(QWebEngineUrlRequestJob *job, const QJsonObject &o) {
  auto *b = new QBuffer(job);
  b->setData(QJsonDocument(o).toJson(QJsonDocument::Compact));
  job->reply("application/json", b);
}

// listen: her panel's events for the page, from its "ready" on; the car's System UI's heard({name, data})
void PageHost::listen(const QString &plugin) {
  if (auto at = streams_.value(plugin); at) return;
  std::shared_ptr<QGrpcServerStream> s(client_->Events(PageNow{}, of(plugin)).release());
  streams_.insert(plugin, s);
  connect(s.get(), &QGrpcServerStream::messageReceived, this, [this, plugin, w = std::weak_ptr(s)] {
    auto s = w.lock();
    if (!s) return;
    const auto e = s->read<PageEvent>();
    if (!e) return;
    if (e->name() == "state") { // the page's own state (pagedoor.go): told as IVI Core tells it
      if (!QJsonDocument::fromJson(e->body()).isObject()) return;
      states_.insert(plugin, e->body());
      tellAll(plugin, told(plugin));
      return;
    }
    const QJsonObject heard{{"name", e->name()}, {"data", QString::fromUtf8(e->body())}};
    tellAll(plugin, "ivx.heard(" + QString::fromUtf8(QJsonDocument(heard).toJson(QJsonDocument::Compact)) + ")");
  });
  connect(s.get(), &QGrpcServerStream::finished, this, [this, plugin](const QGrpcStatus &) {
    streams_.remove(plugin);
    tellAll(plugin, "ivx.told({available: false, link: 'connecting'})");
  });
}

void PageHost::serve(PageView *view, QWebEngineUrlRequestJob *job) {
  const QUrl url = job->requestUrl();
  const QString plugin = url.host(), path = url.path();
  if (!id(plugin)) { job->fail(QWebEngineUrlRequestJob::UrlNotFound); return; }
  // the first page of a view has no initiator; whatever a page asks for has, and may ask of its own plugin only (WebPages.cpp)
  const QUrl by = job->initiator();
  if (!by.isEmpty() && (by.scheme() != Scheme || by.host() != plugin)) { job->fail(QWebEngineUrlRequestJob::RequestDenied); return; }
  if (job->requestMethod() == "POST") {
    if (by.isEmpty()) { job->fail(QWebEngineUrlRequestJob::RequestDenied); return; } // nobody says who asks
    QByteArray body;
    if (auto *in = job->requestBody(); in && (in->isOpen() || in->open(QIODevice::ReadOnly))) body = in->read(1 << 20);
    const QJsonObject asked = QJsonDocument::fromJson(body).object();
    if (path == "/-/ready") { // the page listens: she is there, with its state as her core last told it
      listen(plugin);
      tellAll(plugin, told(plugin));
      answer(job, {});
    } else if (path == "/-/look") { // the line under its title and its height: this view's
      view->look(asked["line"].toString().left(200), qBound(0., asked["height"].toDouble(), 20000.));
      answer(job, {});
    } else if (path == "/-/call") {
      const QJsonObject args = asked["arguments"].toObject();
      if (asked["operation"].toString() != "page") { answer(job, {{"came", false}}); return; }
      PageCall c;
      c.setPath(args["path"].toString());
      c.setBody(args["body"].toString().toUtf8());
      QPointer<QWebEngineUrlRequestJob> j(job);
      auto r = client_->Call(c, of(plugin));
      auto *rp = r.get();
      connect(rp, &QGrpcCallReply::finished, this, [j, r = std::shared_ptr<QGrpcCallReply>(std::move(r))](const QGrpcStatus &st) {
        if (!j) return;
        const auto a = st.isOk() ? r->read<PageAnswer>() : std::nullopt;
        if (!a) { answer(j, {{"came", false}}); return; }
        answer(j, {{"came", true}, {"answer", QJsonObject{{"status", int(a->status())}, {"body", QString::fromUtf8(a->body())}}}});
      }, Qt::SingleShotConnection);
    } else {
      answer(job, {}); // touch, wheel: the car's frame and dials, none on a desktop
    }
    return;
  }
  // a card's scene, as the car draws it where the page has none of its own (WebPages.cpp: the catalog's scenes)
  static const QRegularExpression scene("/scenes/([a-z]+/\\d)(\\.sm)?\\.webp$");
  QString file = path == "/-/ivx.js" || path == "/-/nina.js" ? root_ + "/ivi-core/web/" + path.mid(3)
                                                             : root_ + "/plugins/" + plugin + "/web" + (path == "/" ? "/index.html" : path);
  if (const auto drawn = scene.match(path); !QFileInfo::exists(file) && drawn.hasMatch())
    file = root_ + "/ivi-core/catalog/scenes/" + drawn.captured(1) + ".webp";
  const QString clean = QFileInfo(file).canonicalFilePath();
  if (clean.isEmpty() || !clean.startsWith(QFileInfo(root_).canonicalFilePath() + "/")) { job->fail(QWebEngineUrlRequestJob::UrlNotFound); return; }
  auto *f = new QFile(clean, job);
  if (!f->open(QIODevice::ReadOnly)) { job->fail(QWebEngineUrlRequestJob::UrlNotFound); return; }
  job->reply(QMimeDatabase().mimeTypeForFile(clean, QMimeDatabase::MatchExtension).name().toUtf8(), f);
}
