#include "grpcport.h"
#include <QGrpcCallReply>
#include <QGrpcChannelOptions>
#include <QGrpcHttp2Channel>
#include <QJsonDocument>
#include <QProtobufJsonSerializer>
#include <QtProtobufWellKnownTypes/empty.qpb.h>

using namespace fsttm::panel::v1;

GrpcPort::GrpcPort(const QString &addr, const QString &token, QObject *parent) : Port(parent) {
  QGrpcChannelOptions opts;
  if (!token.isEmpty()) opts.setMetadata(QHash<QByteArray, QByteArray>{{"authorization", "Bearer " + token.toUtf8()}});
  client_.attachChannel(std::make_shared<QGrpcHttp2Channel>(QUrl("http://" + addr), opts));
  again_.setSingleShot(true);
  again_.setInterval(2000);
  connect(&again_, &QTimer::timeout, this, &GrpcPort::open);
}

GrpcPort::~GrpcPort() = default;

QJsonObject GrpcPort::json(const QProtobufMessage &m) {
  QProtobufJsonSerializer s;
  return QJsonDocument::fromJson(s.serialize(&m)).object();
}

bool GrpcPort::typed(const QJsonObject &o, QProtobufMessage *m) {
  QProtobufJsonSerializer s;
  return s.deserialize(m, QJsonDocument(o).toJson(QJsonDocument::Compact));
}

void GrpcPort::start() { open(); }

void GrpcPort::lost(const QString &why) {
  stream_.reset();
  if (up_) { up_ = false; emit link(false); }
  if (!why.isEmpty()) qInfo("panel: %s; again in 2 s", qPrintable(why));
  again_.start();
}

// open: her state, then her stream (the state first: a view starting, or back, draws what it missed)
void GrpcPort::open() {
  std::unique_ptr<QGrpcCallReply> r = client_.GetState(google::protobuf::Empty{});
  auto *rp = r.get();
  connect(rp, &QGrpcCallReply::finished, this, [this, r = std::move(r)](const QGrpcStatus &st) {
    if (!st.isOk()) { lost("GetState: " + st.message()); return; }
    const auto s = r->read<State>();
    if (!s) { lost("GetState: not a State"); return; }
    stream_ = client_.Stream(google::protobuf::Empty{});
    auto *sp = stream_.get();
    connect(sp, &QGrpcServerStream::messageReceived, this, [this, sp] {
      if (const auto e = sp->read<Event>()) emit event(normal(json(*e)));
    });
    connect(sp, &QGrpcServerStream::finished, this, [this](const QGrpcStatus &fs) {
      lost(fs.isOk() ? QString("her stream ended") : "her stream: " + fs.message());
    }, Qt::SingleShotConnection);
    if (!up_) { up_ = true; emit link(true); }
    emit state(normal(json(*s)));
  }, Qt::SingleShotConnection);
}

// unary: a call's answer (its message as protojson) or its error's words
template <typename Answer_, typename F>
static void unary(QObject *ctx, std::unique_ptr<QGrpcCallReply> r, F done) {
  auto *rp = r.get();
  QObject::connect(rp, &QGrpcCallReply::finished, ctx, [r = std::move(r), done](const QGrpcStatus &st) {
    if (!st.isOk()) { done(QJsonObject{}, st.message().isEmpty() ? QString("not reached") : st.message()); return; }
    const auto a = r->template read<Answer_>();
    if (!a) { done(QJsonObject{}, QString("not an answer of hers")); return; }
    done(Port::normal(GrpcPort::json(*a)), QString());
  }, Qt::SingleShotConnection);
}

void GrpcPort::doAction(const QString &action, const QString &arg, Answer done) {
  Action a;
  a.setAction(action);
  a.setArg(arg);
  unary<Status>(this, client_.Do(a), done);
}

void GrpcPort::setPrefs(const QJsonObject &prefs, Answer done) {
  Prefs p;
  if (!typed(prefs, &p)) { done({}, "not her prefs"); return; }
  unary<Prefs>(this, client_.SetPrefs(p), done);
}

void GrpcPort::setScreen(const QJsonObject &write, Answer done) {
  ScreenWrite w;
  if (!typed(write, &w)) { done({}, "not a screen write"); return; }
  unary<ScreenAnswer>(this, client_.SetScreen(w), done);
}
