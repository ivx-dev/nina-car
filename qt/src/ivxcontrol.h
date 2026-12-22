// IvxControl: nina-car as the IVX System UI's persona component (contract ivx.persona/1, ivx-hmi
// system-ui/PersonaComponent.h): her window, frameless, follows the System UI's `place` lines on stdin and reports
// each one `applied` on stdout. One line each way, UTF-8, at most 256 bytes:
//   her -> System UI, once her window exists:  ivx.persona/1 ready <appId> [nopos]
//   System UI -> her:  place <rev> <x> <y> <w> <h> <visible 0|1>      (global coordinates of her region)
//   her -> System UI:  applied <rev> <x> <y> <w> <h> <visible 0|1>    (shown: after the next frame; hidden: at once)
// nopos (under Wayland: the compositor places her by app id, and agl-compositor tells no client its position): her
// ready line ends in " nopos" and each applied carries "-" for x and y, with her real size and visibility (the user's
// decision, 2026-12-22: (b) now; a geometry event in agl-shell upstream, (a), later).
// Hidden, she keeps running (her stream, her state, her conversation); stdin closed: she ends within 1 s. She never
// restarts herself: the System UI does, with backoff.
#pragma once
#include <QByteArray>
#include <QObject>
#include <QRect>
#include <QString>
#include <cstdio>
#include <functional>

class QQuickWindow;
class QSocketNotifier;

class IvxControl : public QObject {
  Q_OBJECT
public:
  static constexpr const char *Contract = "ivx.persona/1";
  // window: hers (frameless and app id set by the caller before it is created); in: the fd the lines come on (stdin);
  // out: where her lines go (stdout: nothing else may print there); stop: what ends her (stdin closed)
  // nopos: her position is not hers to know (the wayland platform: nopos(platformName))
  IvxControl(QQuickWindow *window, int in, FILE *out, std::function<void()> stop, bool nopos, QObject *parent = nullptr);
  static bool nopos(const QString &platformName) { return platformName.startsWith(QLatin1String("wayland")); }
  void ready(const QString &appId); // her window exists: tell the System UI

  // one line from the System UI (without its newline): a place applied, anything else ignored
  void line(const QByteArray &line);

private:
  void readable();
  void report(); // the pending place, as the window now shows it
  void print(const QByteArray &line);
  void applied(quint64 rev, QPoint at, int w, int h, bool visible);

  QQuickWindow *window_;
  int in_;
  FILE *out_;
  std::function<void()> stop_;
  bool nopos_;
  QSocketNotifier *notifier_ = nullptr;
  QByteArray buffer_;
  bool skipping_ = false; // the rest of a line too long
  quint64 pending_ = 0; // the place waiting for a frame (0: none)
  QRect placed_;        // what the pending place asked for
};
