#include "grpcport.h"
#include <QCoreApplication>
#include <algorithm>
#include <iterator>
#include <utility>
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
  if (drawn_) { if (fresh(e)) emit event(e); return; }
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

// askConversation: her turns so far, then her state, her conversation and the events held drawn in that order. Of the
// held events those numbered above their snapshot's "through" are told: what is in a snapshot is not drawn twice.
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
    stateThrough_ = convoThrough_ = st.value("through").toVariant().toULongLong();
    of_ = st.value("run").toString();
    if (cs.isOk()) {
      if (const auto es = r->read<Events>()) {
        have = true;
        for (const Event &e : es->events()) convo.append(normal(json(e)));
        if (!es->run().isEmpty() && !of_.isEmpty() && es->run() != of_) { // she started again between the two answers
          lost("her state and her conversation are of two runs of hers");
          return;
        }
        convoThrough_ = es->through();
      }
    } // a panel without it (an older one): her state alone, as before
    if (!up_) { up_ = true; emit link(true); }
    emit state(st);
    if (have) emit conversation(convo);
    drawn_ = true;
    const QList<QJsonObject> held = std::exchange(held_, {});
    for (const QJsonObject &e : held) {
      if (run != run_) return; // one of them was of another run: her stream is taken again
      if (fresh(e)) emit event(e);
    }
  }, Qt::SingleShotConnection);
}

QGrpcCallReply *GrpcPort::answered() {
  QGrpcCallReply *r = call_.release();
  r->deleteLater(); // not inside its own signal
  return r;
}

// fresh: an event to tell. Her status has no number (it is whole each time), and a panel that numbers nothing has
// none either: told. An event numbered up to its snapshot's "through" is in that snapshot, or passed before it:
//   her conversation's: a turn, a reply, her explanation; a piece of a reply (told after its whole reply was drawn it
//     would draw it a second time); and the person's words as they are heard with the bubble around them (an interim
//     of words whose turn is drawn already would open a second bubble for them);
//   her state's: anything else (her surprises' count, her preferences, a card, her screens).
// Her state is read first, so its number is the lower one: a kind not named here is told rather than lost.
bool GrpcPort::fresh(const QJsonObject &e) {
  const quint64 seq = e.value("seq").toVariant().toULongLong();
  if (seq == 0) return true;
  const QString run = e.value("run").toString();
  if (!of_.isEmpty() && !run.isEmpty() && run != of_) {
    lost("an event of another run of hers: she started again");
    return false;
  }
  static const char *const kConversation[] = {"turn",  "replyDone",     "explanation", "said",       "interim", "heard",
                                              "echo",  "asleepIgnored", "vadStart",    "vadEnd",     "bargePause",
                                              "bargeIn", "phantomName", "asleepLocal", "bareName",   "aside",   "typed"};
  const bool spoken = std::any_of(std::begin(kConversation), std::end(kConversation), [&e](const char *k) { return e.contains(QLatin1String(k)); });
  return seq > (spoken ? convoThrough_ : stateThrough_);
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
