#include "ivxcontrol.h"
#include <QGuiApplication>
#include <QQuickWindow>
#include <QSocketNotifier>
#include <unistd.h>

IvxControl::IvxControl(QQuickWindow *window, int in, FILE *out, std::function<void()> stop, QObject *parent)
    : QObject(parent), window_(window), in_(in), out_(out), stop_(std::move(stop)) {
  connect(window_, &QQuickWindow::frameSwapped, this, &IvxControl::report);
  notifier_ = new QSocketNotifier(in_, QSocketNotifier::Read, this);
  connect(notifier_, &QSocketNotifier::activated, this, &IvxControl::readable);
}

void IvxControl::ready(const QString &appId) { print(QByteArray(Contract) + " ready " + appId.toUtf8()); }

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

void IvxControl::line(const QByteArray &l) {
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
    print(QByteArray("applied ") + QByteArray::number(pending_) + ' ' + QByteArray::number(placed_.x()) + ' ' +
          QByteArray::number(placed_.y()) + ' ' + QByteArray::number(placed_.width()) + ' ' +
          QByteArray::number(placed_.height()) + " 0");
    pending_ = 0;
  }
}

void IvxControl::report() {
  if (!pending_ || !window_->isVisible()) return;
  // under Wayland (AGL) the compositor places her by app id and her position is not hers to know: the placed one;
  // her size and visibility are hers
  const bool wayland = QGuiApplication::platformName().startsWith("wayland");
  const QPoint at = wayland ? placed_.topLeft() : window_->position();
  print(QByteArray("applied ") + QByteArray::number(pending_) + ' ' + QByteArray::number(at.x()) + ' ' +
        QByteArray::number(at.y()) + ' ' + QByteArray::number(window_->width()) + ' ' +
        QByteArray::number(window_->height()) + " 1");
  pending_ = 0;
}

void IvxControl::print(const QByteArray &l) {
  std::fputs(l.constData(), out_);
  std::fputc('\n', out_);
  std::fflush(out_);
}
