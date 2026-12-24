// pagehost.cpp: see pagehost.h.
#include "pagehost.h"
#include "grpcport.h"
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
    : QWebEngineUrlSchemeHandler(parent), root_(root), client_(std::make_unique<Pages::Client>()) {
  client_->attachChannel(std::make_shared<QGrpcHttp2Channel>(GrpcPort::url(door)));
}
PageHost::~PageHost() = default;

void PageHost::registerScheme() {
  QWebEngineUrlScheme s(Scheme);
  s.setSyntax(QWebEngineUrlScheme::Syntax::Host);
  s.setFlags(QWebEngineUrlScheme::SecureScheme | QWebEngineUrlScheme::CorsEnabled | QWebEngineUrlScheme::FetchApiAllowed);
  QWebEngineUrlScheme::registerScheme(s);
}

void PageHost::attach(QObject *profile) {
  if (auto *p = qobject_cast<QQuickWebEngineProfile *>(profile); p && !p->urlSchemeHandler(Scheme))
    p->installUrlSchemeHandler(Scheme, this);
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
    const QJsonObject heard{{"name", e->name()}, {"data", QString::fromUtf8(e->body())}};
    emit tell(plugin, "ivx.heard(" + QString::fromUtf8(QJsonDocument(heard).toJson(QJsonDocument::Compact)) + ")");
  });
  connect(s.get(), &QGrpcServerStream::finished, this, [this, plugin](const QGrpcStatus &) {
    streams_.remove(plugin);
    emit tell(plugin, "ivx.told({available: false, link: 'connecting'})");
  });
}

void PageHost::requestStarted(QWebEngineUrlRequestJob *job) {
  const QUrl url = job->requestUrl();
  const QString plugin = url.host(), path = url.path();
  if (!id(plugin)) { job->fail(QWebEngineUrlRequestJob::UrlNotFound); return; }
  if (path.startsWith("/-/") && job->requestMethod() == "POST") {
    QByteArray body;
    if (auto *in = job->requestBody(); in && (in->isOpen() || in->open(QIODevice::ReadOnly))) body = in->read(1 << 20);
    const QJsonObject asked = QJsonDocument::fromJson(body).object();
    if (path == "/-/ready") { // the page listens: she is there (the desktop is parked: text may be typed)
      listen(plugin);
      emit tell(plugin, "ivx.told({available: true, link: 'up', state: {}, typing: true})");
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
      answer(job, {}); // look, touch, wheel: the car's frame and dials, none on a desktop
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
