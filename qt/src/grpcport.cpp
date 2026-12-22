#include "grpcport.h"
#include <QCoreApplication>
#include <QDateTime>
#include <algorithm>
#include <QGrpcCallReply>
#include <QGrpcChannelOptions>
#include <QGrpcHttp2Channel>
#include <QJsonDocument>
#include <QProtobufJsonSerializer>
#include <QtProtobufWellKnownTypes/empty.qpb.h>

using namespace fsttm::panel::v1;

GrpcPort::GrpcPort(const QString &addr, const QString &token, QObject *parent) : Port(parent), url_(url(addr)) {
  if (!token.isEmpty()) opts_.setMetadata(QMultiHash<QByteArray, QByteArray>{{"authorization", "Bearer " + token.toUtf8()}});
  client_.attachChannel(std::make_shared<QGrpcHttp2Channel>(url_, opts_));
  again_.setSingleShot(true);
  again_.setInterval(2000);
  connect(&again_, &QTimer::timeout, this, &GrpcPort::open);
  quiet_.setSingleShot(true);
  quiet_.setInterval(1000);
  connect(&quiet_, &QTimer::timeout, this, [this] { if (stream_ && !asked_) { asked_ = true; askState(); } });
  // a call to a socket that is not there may never finish (QtGrpc's channel neither fails nor answers): her core
  // gone, and tried again, rather than waited for forever
  answer_.setSingleShot(true);
  answer_.setInterval(5000);
  connect(&answer_, &QTimer::timeout, this, [this] { lost(asking_ + ": no answer in 5 s"); });
}

GrpcPort::~GrpcPort() = default;

// url: her gRPC address as QtGrpc's channel takes it: "unix:/path" or "unix:///path" (a socket: unix:///path),
// "unix-abstract:name" as it is, "http(s)://…" as it is, "host:port" over h2c (http://host:port)
QUrl GrpcPort::url(const QString &addr) {
  if (addr.startsWith("unix:")) {
    QString path = addr.mid(5);
    while (path.startsWith("//")) path.remove(0, 1);
    return QUrl("unix://" + path);
  }
  if (addr.startsWith("unix-abstract:") || addr.startsWith("http://") || addr.startsWith("https://")) return QUrl(addr);
  return QUrl("http://" + addr);
}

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
  if (QCoreApplication::closingDown()) return; // the app ending: no again
  ++run_;
  quiet_.stop();
  answer_.stop();
  if (call_) { // its channel still here: cancelled now, deleted at the next turn of the loop (before the next open)
    QGrpcCallReply *c = call_.release();
    c->disconnect(this);
    c->cancel();
    c->deleteLater();
  }
  asked_ = drawn_ = false;
  held_.clear();
  if (stream_) { // not from inside its own signal: later
    QGrpcServerStream *s = stream_.release();
    s->disconnect(this);
    if (!s->isFinished()) s->cancel();
    s->deleteLater();
  }
  if (up_) { up_ = false; emit link(false); }
  fresh_ = true; // her core gone (a socket's peer dead): QtGrpc's HTTP/2 channel does not come back by itself
  if (!why.isEmpty()) qInfo("panel: %s; again in 2 s", qPrintable(why));
  again_.start();
}

// open: her stream, then (its first event come: taken) her state
void GrpcPort::open() {
  if (fresh_) { // a channel of its own: her core started again on the same socket is reached
    fresh_ = false;
    client_.attachChannel(std::make_shared<QGrpcHttp2Channel>(url_, opts_));
  }
  const int run = ++run_;
  asked_ = drawn_ = false;
  held_.clear();
  stream_ = client_.Stream(google::protobuf::Empty{});
  auto *sp = stream_.get();
  connect(sp, &QGrpcServerStream::messageReceived, this, [this, sp] {
    if (const auto e = sp->read<Event>()) heard(normal(json(*e)));
  });
  connect(sp, &QGrpcServerStream::finished, this, [this, run](const QGrpcStatus &fs) {
    if (run == run_) lost(fs.isOk() ? QString("her stream ended") : "her stream: " + fs.message());
  }, Qt::SingleShotConnection);
  quiet_.start();
}

// heard: an event of her stream: the view's once her state is drawn; before, held (the first asks her state)
void GrpcPort::heard(const QJsonObject &e) {
  if (drawn_) { if (!echoed(e)) emit event(e); return; }
  held_.append(e);
  if (!asked_) { asked_ = true; quiet_.stop(); askState(); }
}

// askState: her state, then the events heard while it was asked (each newer than it, or already in it: a status, a
// prefs merge, a card, a screen record by its revision: told again, the same)
void GrpcPort::askState() {
  const int run = run_;
  call_ = client_.GetState(google::protobuf::Empty{});
  asking_ = "GetState";
  answer_.start();
  connect(call_.get(), &QGrpcCallReply::finished, this, [this, run](const QGrpcStatus &st) {
    if (run != run_) return; // a stream since lost: its own state is asked
    answer_.stop();
    QGrpcCallReply *r = answered();
    if (!st.isOk()) { lost("GetState: " + st.message()); return; }
    const auto s = r->read<State>();
    if (!s) { lost("GetState: not a State"); return; }
    askConversation(run, normal(json(*s)));
  }, Qt::SingleShotConnection);
}

// askConversation: her turns so far, then her state, her conversation and the events held drawn in that order. The
// held turns and pieces of her reply heard before both were asked are in it: not drawn twice.
void GrpcPort::askConversation(int run, const QJsonObject &st) {
  call_ = client_.GetConversation(google::protobuf::Empty{});
  asking_ = "GetConversation";
  answer_.start();
  connect(call_.get(), &QGrpcCallReply::finished, this, [this, run, st](const QGrpcStatus &cs) {
    if (run != run_) return;
    answer_.stop();
    QGrpcCallReply *r = answered();
    QJsonArray convo;
    bool have = false;
    if (cs.isOk()) {
      if (const auto es = r->read<Events>()) {
        have = true;
        for (const Event &e : es->events()) convo.append(normal(json(e)));
      }
    } // a panel without it (an older one): her state alone, as before
    if (!up_) { up_ = true; emit link(true); }
    emit state(st);
    if (have) emit conversation(convo);
    echo_.clear();
    if (have) {
      for (qsizetype i = convo.size() - 1; i >= 0 && echo_.size() < 4; --i)
        if (const QString l = line(convo[i].toObject()); !l.isEmpty()) echo_.prepend(l);
      echoUntil_ = QDateTime::currentMSecsSinceEpoch() + 2000;
    }
    drawn_ = true;
    const QList<QJsonObject> held = std::exchange(held_, {});
    for (const QJsonObject &e : held)
      if (!echoed(e)) emit event(e);
  }, Qt::SingleShotConnection);
}

QGrpcCallReply *GrpcPort::answered() {
  QGrpcCallReply *r = call_.release();
  r->deleteLater(); // not inside its own signal
  return r;
}

QString GrpcPort::line(const QJsonObject &e) {
  if (e.contains("turn")) {
    const QJsonObject t = e.value("turn").toObject();
    return (t.value("note").toBool() ? "note:" : "turn:") + t.value("text").toString().trimmed();
  }
  if (e.contains("replyDone")) return "reply:" + e.value("replyDone").toObject().value("said").toString().trimmed();
  if (e.contains("explanation")) return "explanation:" + e.value("explanation").toObject().value("text").toString().trimmed();
  return {};
}

// echoed: an event her conversation, just drawn, has already: a turn or reply equal to one at its end (those before it
// let go), or a piece of a reply whose end is in it. Anything else, or after 2 s: not an echo, and the echo is over.
bool GrpcPort::echoed(const QJsonObject &e) {
  if (echo_.isEmpty()) return false;
  if (QDateTime::currentMSecsSinceEpoch() > echoUntil_) { echo_.clear(); return false; }
  if (e.contains("said"))
    return std::any_of(echo_.cbegin(), echo_.cend(), [](const QString &l) { return l.startsWith("reply:"); });
  const QString l = line(e);
  if (l.isEmpty()) return false; // not of her conversation: told, the echo goes on
  const qsizetype i = echo_.indexOf(l);
  if (i < 0) { echo_.clear(); return false; } // a new turn: the echo is over
  echo_.remove(0, i + 1);
  return true;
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
