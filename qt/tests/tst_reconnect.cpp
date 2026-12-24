// tst_reconnect: her gRPC port (GrpcPort) on a socket whose core goes and comes back on the same socket (her core
// restarted: the platform's unit, her setup's restart): the port reconnects and her state comes again. The core here is
// fsttm-live's panel-bridge (her panel's gRPC, the same server code as her core's) before a small HTTP panel in this
// test (her state, her event stream). nina-controller's spec 4 on nina-car core/5b found the port never came back.
#include "grpcport.h"
#include <QDir>
#include <QFile>
#include <QJsonArray>
#include <QJsonObject>
#include <QJsonDocument>
#include <QProcess>
#include <QSignalSpy>
#include <QTcpServer>
#include <QTcpSocket>
#include <QTimer>
#include <QTemporaryDir>
#include <QTest>

// a panel's HTTP as the bridge asks it: GET /api/state (her state), GET /api/events (her stream, held open)
class Panel : public QObject {
public:
  QList<QTcpSocket *> streams; // before the server: its sockets, deleted with it, take themselves out of this list
  QTcpServer server;
  QByteArray convo = "[]"; // GET /api/conversation: her turns so far (fsttm-live's keep: the events' JSON)
  // her events' numbers, as her panel says them (fsttm-live internal/plugins/web/order.go): the run and the last
  // number her snapshots have ("through": in /api/state's body, in two headers of /api/conversation)
  QByteArray run = "r1";
  int through = 0;      // her state's
  int convoThrough = 0; // her conversation's: read after her state, so it may have more
  // late: events her stream says after its status, each as its lines ("id: r1.8\nevent: ev\ndata: {…}"); lateMs
  // after it: 0 with the status, before her state is asked (the port holds them until her snapshots are drawn), 300
  // after her snapshots are drawn (told or not as they come)
  QList<QByteArray> late;
  int lateMs = 300;
  Panel() {
    server.listen(QHostAddress::LocalHost, 0);
    connect(&server, &QTcpServer::newConnection, this, [this] {
      while (QTcpSocket *s = server.nextPendingConnection()) {
        connect(s, &QTcpSocket::readyRead, s, [this, s] {
          const QByteArray req = s->readAll();
          const QByteArray path = req.split(' ').value(1);
          if (path.startsWith("/api/events")) {
            s->write("HTTP/1.1 200 OK\r\nContent-Type: text/event-stream\r\nCache-Control: no-cache\r\n\r\n");
            s->write("event: status\ndata: {}\n\n");
            if (lateMs == 0)
              for (const QByteArray &l : late) s->write(l + "\n\n");
            else if (!late.isEmpty()) // after her state is drawn: on her stream as it catches up
              QTimer::singleShot(lateMs, s, [s, ls = late] { for (const QByteArray &l : ls) s->write(l + "\n\n"); });
            streams << s;
            return;
          }
          const QByteArray n = QByteArray::number(path.startsWith("/api/conversation") ? convoThrough : through);
          const QByteArray body = path.startsWith("/api/state")
                                      ? QByteArray("{\"prefs\":{},\"choices\":[],\"facts\":{},\"through\":" + n + ",\"run\":\"" + run + "\"}")
                                  : path.startsWith("/api/conversation") ? convo
                                                                         : QByteArray("{}");
          s->write("HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nX-Panel-Through: " + n + "\r\nX-Panel-Run: " + run +
                   "\r\nContent-Length: " + QByteArray::number(body.size()) + "\r\nConnection: close\r\n\r\n" + body);
          s->disconnectFromHost();
        });
        connect(s, &QTcpSocket::disconnected, s, [this, s] { streams.removeAll(s); s->deleteLater(); });
      }
    });
  }
  QString url() const { return QString("http://127.0.0.1:%1").arg(server.serverPort()); }
};

class TstReconnect : public QObject {
  Q_OBJECT
  QString bridge_ = QString::fromUtf8(PANEL_BRIDGE);

  bool up(QProcess &p, const QString &panel, const QString &sock) {
    QFile::remove(sock); // a socket left by the one killed
    p.start(bridge_, {"-panel", panel, "-grpc", "unix:" + sock});
    if (!p.waitForStarted(5000)) return false;
    for (int i = 0; i < 100 && !QFile::exists(sock); ++i) QTest::qWait(50);
    return QFile::exists(sock);
  }

private slots:
  void initTestCase() {
    if (bridge_.isEmpty() || !QFile::exists(bridge_))
      QSKIP("no panel-bridge (configure with -DFSTTM_LIVE_DIR and Go to build it)");
  }

  // the events her stream says while it catches up: with her status, held by the port until her snapshots are
  // drawn; or after them, told as they come. The same events are told either way
  void herCoreBackOnTheSameSocketIsReachedAgain_data() {
    QTest::addColumn<int>("lateMs");
    QTest::newRow("held until her snapshots are drawn") << 0;
    QTest::newRow("come after her snapshots are drawn") << 300;
  }

  // her core killed and started again on the same socket: the port is down while it is gone, and up again after,
  // with her state asked again
  void herCoreBackOnTheSameSocketIsReachedAgain() {
    QFETCH(int, lateMs);
    Panel panel;
    QTemporaryDir dir("/tmp/nrc-XXXXXX"); // short: a socket's path holds 108 bytes
    const QString sock = dir.path() + "/core.sock";
    QProcess core;
    QVERIFY(up(core, panel.url(), sock));
    GrpcPort port("unix:" + sock, "");
    QSignalSpy link(&port, &Port::link), state(&port, &Port::state);
    port.start();
    QTRY_VERIFY_WITH_TIMEOUT(!link.isEmpty() && link.last().at(0).toBool(), 10000);
    const qsizetype states = state.size();

    core.kill();
    core.waitForFinished(5000);
    QTRY_VERIFY_WITH_TIMEOUT(!link.last().at(0).toBool(), 10000);
    QTest::qWait(5000); // gone across the port's tries (every 2 s): a restart takes its time

    // her turns while the view was away: they come with her state, after it. Her state has her events through number
    // 5, her conversation, read a moment later, through 9. Her stream, as it catches up, says them once more:
    //   5 her surprises' count                  in her state: not told
    //   6 the turn's words as they were heard   its turn is in her conversation: not told
    //   7 a piece of her reply                  its reply is in her conversation: not told
    //   8 her surprises' count, changed         after her state: TOLD (her conversation's number is not its measure)
    //   9 her reply                             in her conversation: not told
    //  10 the person's second "yes"             new, in the same words as the turn in her conversation: TOLD
    //  11 a piece of her next reply             new: TOLD
    //  12 the words of a new hearing            new: TOLD
    panel.convo = R"([{"ev":"turn","text":"yes"},{"ev":"reply_done","said":"Twelve minutes."}])";
    panel.through = 5;
    panel.convoThrough = 9;
    const auto ev = [](int n, const char *json) { return "id: r1." + QByteArray::number(n) + "\nevent: ev\ndata: " + json; };
    panel.lateMs = lateMs;
    panel.late = {ev(5, R"({"ev":"surprises","unseen":1,"open":1})"),
                  ev(6, R"({"ev":"interim","seq":2,"text":"ye"})"),
                  ev(7, R"({"ev":"said","text":"Twelve "})"),
                  ev(8, R"({"ev":"surprises","unseen":2,"open":1})"),
                  ev(9, R"({"ev":"reply_done","said":"Twelve minutes."})"),
                  ev(10, R"({"ev":"turn","text":"yes"})"),
                  ev(11, R"({"ev":"said","text":"Then "})"),
                  ev(12, R"({"ev":"interim","seq":3,"text":"and"})")};
    QSignalSpy convo(&port, &Port::conversation), events(&port, &Port::event);
    QProcess again;
    QVERIFY(up(again, panel.url(), sock));
    QTRY_VERIFY_WITH_TIMEOUT(link.last().at(0).toBool(), 15000);
    QVERIFY(state.size() > states); // her state asked again of the core come back
    QTRY_VERIFY(!convo.isEmpty());
    const QJsonArray turns = convo.last().at(0).toJsonArray();
    QCOMPARE(turns.size(), 2);
    QCOMPARE(turns[0].toObject().value("turn").toObject().value("text").toString(), QString("yes"));
    QCOMPARE(turns[1].toObject().value("replyDone").toObject().value("said").toString(), QString("Twelve minutes."));
    QTest::qWait(800);
    int yes = 0;
    QStringList pieces, unseen, words;
    for (const auto &e : events) {
      const QJsonObject o = e.at(0).toJsonObject();
      QVERIFY2(!o.contains("replyDone"), "her reply, in her conversation already, told twice"); // number 9
      if (o.value("turn").toObject().value("text").toString() == "yes") ++yes;
      if (o.contains("said")) pieces << o.value("said").toObject().value("text").toString();
      if (o.contains("surprises")) unseen << QString::number(o.value("surprises").toObject().value("unseen").toInt());
      if (o.contains("interim")) words << o.value("interim").toObject().value("text").toString();
    }
    QCOMPARE(words, QStringList{"and"});    // 6 not told (its turn is drawn), 12 told
    QCOMPARE(unseen, QStringList{"2"});     // 5 not told, 8 told
    QCOMPARE(yes, 1);                       // 10: a second "yes" is the person's new turn, not an echo of the first
    QCOMPARE(pieces, QStringList{"Then "}); // 7 not told, 11 told: the reply she speaks now is shown as it comes
    again.kill();
    again.waitForFinished(5000);
  }

  // an event of another run than her snapshots' (she started again and the stream held): nothing of it is told, and
  // her stream and her state are taken again
  void anEventOfAnotherRunTakesHerStreamAgain() {
    Panel panel;
    QTemporaryDir dir("/tmp/nrc-XXXXXX");
    const QString sock = dir.path() + "/core.sock";
    QProcess core;
    QVERIFY(up(core, panel.url(), sock));
    panel.through = 3;
    panel.late = {R"(id: r2.1
event: ev
data: {"ev":"turn","text":"of another run"})"};
    GrpcPort port("unix:" + sock, "");
    QSignalSpy link(&port, &Port::link), state(&port, &Port::state), events(&port, &Port::event);
    port.start();
    QTRY_VERIFY_WITH_TIMEOUT(!link.isEmpty() && link.last().at(0).toBool(), 10000);
    QTRY_VERIFY_WITH_TIMEOUT(!link.last().at(0).toBool(), 5000); // the event of run r2 came: her stream is let go
    panel.late.clear();                                          // the next stream is of one run with her state
    const qsizetype states = state.size();
    QTRY_VERIFY_WITH_TIMEOUT(link.last().at(0).toBool() && state.size() > states, 10000);
    for (const auto &e : events)
      QVERIFY2(!e.at(0).toJsonObject().contains("turn"), "an event of another run was told");
    core.kill();
    core.waitForFinished(5000);
  }
};

QTEST_GUILESS_MAIN(TstReconnect)
#include "tst_reconnect.moc"
