#include "ivxcontrol.h"
#include <QGuiApplication>
#include <QQuickWindow>
#include <QSocketNotifier>
#include <unistd.h>

IvxControl::IvxControl(QQuickWindow *window, int in, FILE *out, std::function<void()> stop, bool nopos, QObject *parent)
    : QObject(parent), window_(window), in_(in), out_(out), stop_(std::move(stop)), nopos_(nopos) {
  connect(window_, &QQuickWindow::frameSwapped, this, &IvxControl::report);
  notifier_ = new QSocketNotifier(in_, QSocketNotifier::Read, this);
  connect(notifier_, &QSocketNotifier::activated, this, &IvxControl::readable);
}

void IvxControl::ready(const QString &appId) {
  print(QByteArray(Contract) + " ready " + appId.toUtf8() + (nopos_ ? " nopos" : ""));
}

void IvxControl::readable() {
  char chunk[512];
  const auto n = ::read(in_, chunk, sizeof chunk);
  if (n <= 0) { // the System UI closed her stdin: she ends
    notifier_->setEnabled(false);
    stop_();
    return;
  }
  buffer_.append(chunk, n);
  for (qsizetype nl; (nl = buffer_.indexOf('\n')) >= 0;) {
    const QByteArray l = buffer_.left(nl);
    buffer_.remove(0, nl + 1);
    if (!skipping_ && l.size() <= 256) line(l.trimmed()); // longer: not the contract's
    skipping_ = false;
  }
  if (buffer_.size() > 256) { // a line too long, without its end yet: dropped up to its end
    buffer_.clear();
    skipping_ = true;
  }
}

bool IvxControl::ask(const QString &what) {
  if (!two_ || (what != QLatin1String("home") && what != QLatin1String("small"))) return false;
  print("ask " + what.toLatin1());
  return true;
}

void IvxControl::state(const QByteArray &s) {
  static const QList<QByteArray> words{"asleep", "awake", "hearing", "speaking", "away"};
  if (!words.contains(s) || s == state_) return;
  state_ = s;
  if (two_) print("state " + s);
}

void IvxControl::line(const QByteArray &l) {
  if (l == "speaks 2") { // from now on it takes her state and her asks
    if (two_) return;
    two_ = true;
    if (!state_.isEmpty()) print("state " + state_);
    emit asksChanged();
    return;
  }
  const QList<QByteArray> p = l.split(' ');
  if (p.size() != 7 || p[0] != "place") return;
  bool ok = true;
  qint64 v[6];
  for (int i = 0; i < 6 && ok; ++i) v[i] = p[i + 1].toLongLong(&ok);
  if (!ok || v[0] <= 0 || (p[6] != "0" && p[6] != "1")) return;
  pending_ = quint64(v[0]);
  placed_ = QRect(int(v[1]), int(v[2]), int(v[3]), int(v[4]));
  if (p[6] == "1" && !placed_.isEmpty()) { // shown: once a frame shows her there
    window_->setGeometry(placed_);
    window_->show();
    window_->requestUpdate(); // a frame even when nothing moved
    window_->update();
  } else { // hidden: no frame comes for a hidden window; her core, stream and state run on
    window_->hide();
    applied(pending_, placed_.topLeft(), placed_.width(), placed_.height(), false);
    pending_ = 0;
  }
}

void IvxControl::report() {
  if (!pending_ || !window_->isVisible()) return;
  applied(pending_, window_->position(), window_->width(), window_->height(), true);
  pending_ = 0;
}

// applied: nopos, "-" for x and y (her position is not observed: never the placed one passed off as seen)
void IvxControl::applied(quint64 rev, QPoint at, int w, int h, bool visible) {
  const QByteArray xy = nopos_ ? QByteArray("- -") : QByteArray::number(at.x()) + ' ' + QByteArray::number(at.y());
  print("applied " + QByteArray::number(rev) + ' ' + xy + ' ' + QByteArray::number(w) + ' ' + QByteArray::number(h) +
        (visible ? " 1" : " 0"));
}

void IvxControl::print(const QByteArray &l) {
  std::fputs(l.constData(), out_);
  std::fputc('\n', out_);
  std::fflush(out_);
}
