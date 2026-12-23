// fakeport.h: her panel, faked in the process, for the unit tests (the suite runs the gRPC port, through fsttm-live's
// panel-bridge): her state, the screen record with its rules (each write the next rev, a write from an older rev
// refused with the record as it is, told to every screen as an Event screen), and the calls the view made.
#pragma once
#include "port.h"
#include <QJsonArray>
#include <QVariantList>

class FakePort : public Port {
  Q_OBJECT
  Q_PROPERTY(QString refuse MEMBER refuse)
public:
  explicit FakePort(QObject *parent = nullptr);

  void start() override;
  void doAction(const QString &action, const QString &arg, Answer done) override;
  void setPrefs(const QJsonObject &prefs, Answer done) override;
  void setScreen(const QJsonObject &write, Answer done) override;

  // for a test: her state as GetState answers it, a card a plugin answers (/ui/card), an event of her stream, her
  // panel started again (a new epoch), another screen's write
  Q_INVOKABLE void setState(const QJsonObject &state) { state_ = state; }
  Q_INVOKABLE QJsonObject stateNow() const { return state_; } // a test changes it and puts it back
  // her conversation as GetConversation answers it (none set: a panel without it, as before)
  Q_INVOKABLE void setConversation(const QJsonArray &events) { conversation_ = events; hasConversation_ = true; }
  Q_INVOKABLE void setCard(const QString &plugin, const QJsonObject &card) { cards_[plugin] = card; }
  Q_INVOKABLE void push(const QJsonObject &event) { emit Port::event(normal(event)); }
  Q_INVOKABLE void restart(qint64 epoch);
  // write: a write as her panel takes it (another screen's too); tell false: its event not told yet (in flight)
  Q_INVOKABLE QJsonObject write(const QJsonObject &w, bool tell = true);
  Q_INVOKABLE void drop() { emit link(false); }        // the stream lost
  Q_INVOKABLE void up();                                // and back: GetState again
  Q_INVOKABLE QJsonObject screen() const { return screen_; }
  // calls: what the view sent, in order ({call: "Do"|"SetPrefs"|"SetScreen", …its message})
  Q_INVOKABLE QJsonArray calls() const { return calls_; }
  Q_INVOKABLE void clearCalls() { calls_ = {}; }
  // hold: the answers wait until hold(false) (a write taken by her panel, its answer still on its way); a Do waits whole
  Q_INVOKABLE void hold(bool on);
  Q_INVOKABLE void release(int i);                      // one held answer, the i-th held (answers in any order)
  bool quiet = false;                                   // no prefs event (her stream down): the answers alone
  QString refuse; // Do refused with these words when set (a test sets it)

private:
  QJsonObject state_, screen_, cards_;
  QJsonArray conversation_;
  bool hasConversation_ = false;
  QJsonArray calls_;
  bool holding_ = false;
  QList<std::function<void()>> held_;
  void answer(std::function<void()> f);
};
