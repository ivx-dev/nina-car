// port.h: how the view reaches her panel (panel.v1, fsttm-live api/panel/v1/panel.proto). The one place that knows
// the transport, as nina-port.js is for the web: the gRPC port (grpcport.h, QtGrpc) in the app, a fake (fakeport.h)
// in the unit tests. Every message comes as its protobuf JSON (protojson: json_name keys, keyed lists as lists, a
// oneof as its one key), its int64 fields read back as numbers here (normal), so a QML component reads the fields a
// typed client would.
#pragma once
#include <QJsonArray>
#include <QJsonObject>
#include <QObject>
#include <functional>

class Port : public QObject {
  Q_OBJECT
public:
  // Answer: a call's answer (protojson), or its error's words (error non-empty: refused, or not reached)
  using Answer = std::function<void(const QJsonObject &answer, const QString &error)>;
  using QObject::QObject;

  // start: GetState, then Stream; the stream lost: again, after a pause, and GetState again (state, link)
  virtual void start() = 0;
  virtual void doAction(const QString &action, const QString &arg, Answer done) = 0; // Do(Action) -> Status
  virtual void setPrefs(const QJsonObject &prefs, Answer done) = 0;                  // SetPrefs(Prefs) -> Prefs
  virtual void setScreen(const QJsonObject &write, Answer done) = 0;                 // SetScreen(ScreenWrite) -> ScreenAnswer

  // normal: a message's protojson with its int64 fields (the proto's, by name) numbers again
  static QJsonObject normal(const QJsonObject &protojson);
  static bool isInt64(const QString &jsonName);

signals:
  void state(const QJsonObject &state); // GetState's answer: at the start, and after each reconnect
  // conversation: GetConversation's events (her turns and replies, oldest first), right after each state: a view opened
  // or reconnected after a turn draws it (nina-controller's case 6)
  void conversation(const QJsonArray &events);
  void event(const QJsonObject &event); // one Event of the stream (one key: status, screen, prefs, uiCard, …)
  void link(bool up);                   // the stream up or down
};
