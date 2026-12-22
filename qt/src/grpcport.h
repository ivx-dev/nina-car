// grpcport.h: her panel over gRPC (panel.v1 through QtGrpc, h2c): Stream for her events, then GetState (lost: both
// again after a pause), Do, SetPrefs, SetScreen. The stream first: its first event (her status, sent as it is taken)
// says it is taken, and only then her state is asked; the view draws her state, then the events heard meanwhile. So
// nothing falls between them: a card asked for as her state is drawn (a plugin answers at once) comes on a stream
// already taken, and her state has everything said before it. Her token, when she has one,
// goes as the calls' authorization metadata ("Bearer …", as her panel's HTTP header). Each typed message is given to
// the view as its protobuf JSON (QProtobufJsonSerializer: json_name keys), its int64 numbers (Port::normal).
#pragma once
#include "port.h"
#include "panel.qpb.h"
#include "panel_client.grpc.qpb.h"
#include <QGrpcChannelOptions>
#include <QGrpcServerStream>
#include <QTimer>
#include <memory>

class GrpcPort : public Port {
  Q_OBJECT
public:
  GrpcPort(const QString &addr, const QString &token, QObject *parent = nullptr);
  ~GrpcPort() override;

  void start() override;
  void doAction(const QString &action, const QString &arg, Answer done) override;
  void setPrefs(const QJsonObject &prefs, Answer done) override;
  void setScreen(const QJsonObject &write, Answer done) override;

  static QUrl url(const QString &addr);
  // json: a typed message as protojson; typed: protojson into a typed message (false: not one)
  static QJsonObject json(const QProtobufMessage &m);
  static bool typed(const QJsonObject &o, QProtobufMessage *m);

private:
  fsttm::panel::v1::Panel::Client client_;
  QUrl url_;                    // her address, as the channel takes it
  QGrpcChannelOptions opts_;    // her token, if any
  bool fresh_ = false;          // a channel of its own at the next open (her core gone: the old one stays broken)
  std::unique_ptr<QGrpcServerStream> stream_;
  QTimer again_;
  QTimer quiet_;
  QTimer answer_;               // her state asked and not answered this long: her core is not there (a socket gone, its channel mute)                // a stream with no first event (a panel that says nothing at once): her state asked anyway
  bool up_ = false;
  int run_ = 0;                 // this stream's: an answer for an older one is not this one's
  bool asked_ = false;          // her state asked (the stream's first event came)
  bool drawn_ = false;          // her state told: events go straight to the view
  QList<QJsonObject> held_;     // the events heard before her state came
  void open();
  void askState();
  void heard(const QJsonObject &e);
  void lost(const QString &why);
};
