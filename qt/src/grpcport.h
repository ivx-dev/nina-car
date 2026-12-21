// grpcport.h: her panel over gRPC (panel.v1 through QtGrpc, h2c): GetState at the start, Stream for her events (lost:
// again after a pause, and GetState again: the record missed), Do, SetPrefs, SetScreen. Her token, when she has one,
// goes as the calls' authorization metadata ("Bearer …", as her panel's HTTP header). Each typed message is given to
// the view as its protobuf JSON (QProtobufJsonSerializer: json_name keys), its int64 numbers (Port::normal).
#pragma once
#include "port.h"
#include "panel.qpb.h"
#include "panel_client.grpc.qpb.h"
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

  // json: a typed message as protojson; typed: protojson into a typed message (false: not one)
  static QJsonObject json(const QProtobufMessage &m);
  static bool typed(const QJsonObject &o, QProtobufMessage *m);

private:
  fsttm::panel::v1::Panel::Client client_;
  std::unique_ptr<QGrpcServerStream> stream_;
  QTimer again_;
  bool up_ = false;
  void open();
  void lost(const QString &why);
};
