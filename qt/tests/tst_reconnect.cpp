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
  QByteArray late; // an event her stream says 300 ms after its status (a reply done before the view came, caught up)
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
            if (!late.isEmpty()) // after her state is drawn: on her stream as it catches up
              QTimer::singleShot(300, s, [s, l = late] { s->write("event: ev\ndata: " + l + "\n\n"); });
            streams << s;
            return;
          }
          const QByteArray body = path.startsWith("/api/state")          ? QByteArray("{\"prefs\":{},\"choices\":[],\"facts\":{}}")
                                  : path.startsWith("/api/conversation") ? convo
                                                                         : QByteArray("{}");
          s->write("HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: " + QByteArray::number(body.size()) +
                   "\r\nConnection: close\r\n\r\n" + body);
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

  // her core killed and started again on the same socket: the port is down while it is gone, and up again after,
  // with her state asked again
  void herCoreBackOnTheSameSocketIsReachedAgain() {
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

    // her turns while the view was away: they come with her state, after it
    panel.convo = R"([{"ev":"turn","text":"How far to the office?"},{"ev":"reply_done","said":"Twelve minutes."}])";
    panel.late = R"({"ev":"reply_done","said":"Twelve minutes."})"; // in her conversation already: an echo
    QSignalSpy convo(&port, &Port::conversation), events(&port, &Port::event);
    QProcess again;
    QVERIFY(up(again, panel.url(), sock));
    QTRY_VERIFY_WITH_TIMEOUT(link.last().at(0).toBool(), 15000);
    QVERIFY(state.size() > states); // her state asked again of the core come back
    QTRY_VERIFY(!convo.isEmpty());
    const QJsonArray turns = convo.last().at(0).toJsonArray();
    QCOMPARE(turns.size(), 2);
    QCOMPARE(turns[0].toObject().value("turn").toObject().value("text").toString(), QString("How far to the office?"));
    QCOMPARE(turns[1].toObject().value("replyDone").toObject().value("said").toString(), QString("Twelve minutes."));
    QTest::qWait(800);
    for (const auto &e : events) // her reply, in her conversation already, is not told again
      QVERIFY2(!e.at(0).toJsonObject().contains("replyDone"), "her reply told twice");
    again.kill();
    again.waitForFinished(5000);
  }
};

QTEST_GUILESS_MAIN(TstReconnect)
#include "tst_reconnect.moc"
