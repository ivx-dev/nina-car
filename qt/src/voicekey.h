// voicekey.h: the keyboard's voice key (dictation): while it is on, what is heard is text for the focused field, not a
// word to her. Its rules and corner cases: ivx's steps/keyboard-cases.md (the owner's rules 1-4, K1-K15). The view asks
// her core to hear for the field ("dictate on"), for nobody ("dictate secret": a secret field focused) or for her again
// ("dictate off"). Her core's dictation mode gives a field's words as "dictated" {seq, text, final} and runs no turn on
// them; her hearing events of a field's hearing (vadStart, interim, heard) are taken here too and never drawn as the
// person's words to her, so a core without the mode still shows nothing of it as words to her.
#pragma once
#include <QHash>
#include <QJsonObject>
#include <QObject>
#include <QTimer>
#include <QVariantMap>
#include <functional>
#include <qqmlintegration.h>

class VoiceKey : public QObject {
  Q_OBJECT
  QML_ELEMENT
  QML_UNCREATABLE("Presenter.voiceKey")
  Q_PROPERTY(bool on READ on NOTIFY changed)              // listening for the field
  Q_PROPERTY(QString field READ field NOTIFY changed)     // the focused field, "" none
  Q_PROPERTY(bool secret READ secret NOTIFY changed)      // the focused field is secret or not known (K9): nobody hears
  Q_PROPERTY(bool shown READ shown NOTIFY changed)        // the key is there: a field focused, not secret, parked (K7, 1)
  Q_PROPERTY(QString partial READ partial NOTIFY changed) // the words being heard for the field, not final yet
  Q_PROPERTY(QString lastOff READ lastOff NOTIFY changed) // why it last went off (field, card, call, moving, silence, ...)
  Q_PROPERTY(int silence READ silence WRITE setSilence NOTIFY changed) // ms with nothing final heard: off (K5)
public:
  // tellCore: whose the hearing is, to her core (Do dictate): "on" the field's, "none" nobody's (a secret field has
  // the focus; said again every few seconds while it has), "off" hers
  explicit VoiceKey(std::function<void(const QString &)> tellCore, QObject *parent = nullptr);
  bool on() const { return on_; }
  QString field() const { return field_; }
  bool secret() const { return secret_; }
  bool shown() const { return !field_.isEmpty() && !secret_ && parked_; }
  QString partial() const { return partial_; }
  QString lastOff() const { return lastOff_; }
  int silence() const { return silence_; }
  void setSilence(int ms) { if (ms != silence_) { silence_ = ms; emit changed(); } }
  void setAgain(int ms) { again_.setInterval(ms); } // how often "none" is said again (a test's)

  // kindOf: a field's report ({type, autocomplete}; a page's input, or a QML field's) as "text" or "secret"; no report
  // (empty: a frame of another origin, a page without our script) is "unknown", which counts as secret (K9)
  Q_INVOKABLE static QString kindOf(const QVariantMap &report);
  Q_INVOKABLE void focus(const QString &field, const QString &kind); // a field took the focus (kind: kindOf's)
  Q_INVOKABLE void leave();                                          // no field has it
  Q_INVOKABLE bool press();     // the voice key: on, or off; false: not here (no field, a secret one, moving)
  Q_INVOKABLE void typed();     // a key of the keyboard pressed: the person types (K10)
  Q_INVOKABLE void enter();     // the field's Enter (K13)
  Q_INVOKABLE void closed();    // the card or the page changed, or the panel closed (3, K14)
  Q_INVOKABLE void call();      // a call came (2)
  Q_INVOKABLE void setParked(bool parked); // the car (1, 3); the desktop is parked
  // take: one of her hearing events; true when it was a field's hearing (or nobody's), so not the person's words to her.
  // The owner of a hearing is read once, when it begins (vadStart), and kept to its end (K15).
  bool take(const QJsonObject &e);

signals:
  void changed();
  void words(const QString &text); // final words for the field: it adds them where its cursor is

private:
  enum Owner { Field, Nobody };
  void off(const QString &why);
  std::function<void(const QString &)> tell_;
  QString told_ = "off"; // what her core was last told: at first she hears for herself
  void tell(const QString &w) {
    if (w == told_) return;
    told_ = w;
    tell_(w);
    if (w == "none") again_.start(); else again_.stop(); // nobody: asked again while it must hold
  }
  bool on_ = false, secret_ = false, parked_ = true;
  QString field_, partial_, lastOff_;
  int silence_ = 8000;
  QTimer quiet_, again_;
  QHash<int, Owner> owned_; // hearings begun for the field or for nobody, until their final
};
