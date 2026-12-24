// voicekey.cpp: see voicekey.h; the cases are ivx's steps/keyboard-cases.md.
#include "voicekey.h"

VoiceKey::VoiceKey(std::function<void(const QString &)> tellCore, QObject *parent)
    : QObject(parent), tell_(std::move(tellCore)) {
  quiet_.setSingleShot(true);
  // nobody hears only for as long as it is asked for (her dialogue's NobodyHold, 15 s: a view that is gone cannot
  // leave her deaf): said again while the secret field keeps the focus
  again_.setInterval(5000);
  connect(&again_, &QTimer::timeout, this, [this] { if (told_ == "none") tell_("none"); });
  connect(&quiet_, &QTimer::timeout, this, [this] {
    for (auto i = owned_.cbegin(); i != owned_.cend(); ++i) // a sentence still coming for the field: its end is awaited
      if (i.value() == Field) { quiet_.start(silence_); return; }
    off("silence");
  });
}

QString VoiceKey::kindOf(const QVariantMap &report) {
  if (report.isEmpty()) return "unknown";
  const QString type = report.value("type").toString().toLower(), ac = report.value("autocomplete").toString().toLower();
  if (type == "password") return "secret";
  for (const QString &a : ac.split(' ', Qt::SkipEmptyParts))
    if (a == "current-password" || a == "new-password" || a == "one-time-code" || a.startsWith("cc-")) return "secret";
  return "text";
}

void VoiceKey::off(const QString &why) {
  if (!on_) return;
  on_ = false;
  partial_.clear(); // K1: what was final stays in the field, the words still being heard are dropped
  for (auto i = owned_.begin(); i != owned_.end(); ++i) i.value() = Nobody; // K15: their rest is nobody's, on again or not
  quiet_.stop();
  lastOff_ = why;
  tell(secret_ ? "none" : "off");
  emit changed();
}

void VoiceKey::focus(const QString &field, const QString &kind) {
  const bool secret = kind != "text";
  if (field == field_ && secret == secret_) return;
  if (field != field_) off("field"); // K4: not carried to another field
  field_ = field;
  secret_ = secret;
  if (secret_) off("secret");        // K6
  tell(secret_ ? "none" : on_ ? "on" : "off"); // 4: a secret field focused, nobody hears
  emit changed();
}

void VoiceKey::leave() {
  off("field");
  if (field_.isEmpty() && !secret_) return;
  field_.clear();
  secret_ = false;
  tell("off");
  emit changed();
}

bool VoiceKey::press() {
  if (on_) { off("pressed"); return true; }
  if (!shown()) return false; // K7, 4, 1
  on_ = true;
  lastOff_.clear();
  quiet_.start(silence_);
  tell("on");
  emit changed();
  return true;
}

void VoiceKey::typed() { off("typed"); }
void VoiceKey::enter() { off("enter"); }
void VoiceKey::closed() { off("closed"); }
void VoiceKey::call() { off("call"); }
void VoiceKey::setParked(bool parked) {
  if (parked == parked_) return;
  parked_ = parked;
  if (!parked) off("moving");
  emit changed();
}

bool VoiceKey::take(const QJsonObject &e) {
  // her dialogue's dictation mode (fsttm-live, nina-controller's names): "dictated" {seq, text, final}, a partial
  // replacing the one before of its seq, a final written once; "dictation" {on, why}: her core turned it off itself
  if (e.contains("dictation")) {
    const QJsonObject v = e.value("dictation").toObject();
    if (!v.value("on").toBool()) { told_ = secret_ ? told_ : "off"; off(v.value("why").toString("core")); }
    return true;
  }
  if (e.contains("dictated")) {
    const QJsonObject v = e.value("dictated").toObject();
    const int seq = v.value("seq").toInt();
    if (!on_ || owned_.value(seq, Field) != Field) { // K1, K15: a sentence of a key gone off is nobody's
      if (v.value("final").toBool()) owned_.remove(seq);
      return true;
    }
    const QString text = v.value("text").toString();
    if (!v.value("final").toBool()) {
      owned_.insert(seq, Field);
      if (partial_ != text) { partial_ = text; emit changed(); }
    } else {
      owned_.remove(seq);
      partial_.clear();
      if (!text.trimmed().isEmpty()) emit words(text.trimmed());
      quiet_.start(silence_);
      emit changed();
    }
    return true;
  }
  static const char *const kinds[] = {"vadStart", "interim", "heard", "vadEnd", "bargePause", "bargeIn", "echo",
                                      "phantomName", "bareName", "aside"};
  QString kind;
  for (const char *k : kinds) if (e.contains(QLatin1String(k))) { kind = QLatin1String(k); break; }
  if (kind.isEmpty()) return false;
  const QJsonObject v = e.value(kind).toObject();
  const int seq = v.value("seq").toInt();
  if (kind == "vadStart") {
    // K15: whose a hearing is, is read when it begins. K11: a voice over hers while the key is on is not dictated.
    if (secret_) owned_.insert(seq, Nobody);
    else if (on_) owned_.insert(seq, v.value("tentative").toBool() ? Nobody : Field);
    else return false;
    return true;
  }
  const auto o = owned_.constFind(seq);
  if (o == owned_.cend()) return false; // hers: begun before the key went on (K15), or with no key at all
  const bool mine = o.value() == Field; // a field's hearing whose key went off: the rest is nobody's (K1, K15)
  if (kind == "vadEnd" || kind == "bargePause") return true;
  if (kind == "interim") {
    if (mine && partial_ != v.value("text").toString()) { partial_ = v.value("text").toString(); emit changed(); }
  } else if (kind == "heard") {
    owned_.remove(seq);
    const QString text = v.value("text").toString().trimmed();
    if (mine) {
      partial_.clear();
      if (!text.isEmpty()) emit words(text); // K2: her name too is text here
      quiet_.start(silence_);
      emit changed();
    }
  }
  return true;
}
