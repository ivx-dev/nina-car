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
// Contract 2's lines, hers only after the System UI has said that it takes them (it kills her for a line it does not
// know; she ignores one she does not know, so each side lands when it is ready):
//   System UI -> her, any time after her ready line:  speaks 2
//   her -> System UI:  state asleep|awake|hearing|speaking|away    at once, and at each change: what stands for her in
//                                                                  its bar shows (away: her core does not answer)
//   her -> System UI:  ask home     the home icon on her picture: its Home, on its side of the screen
//   her -> System UI:  ask settings the gear on her picture: its settings page (the plugins' settings are its)
//   her -> System UI:  ask small    her button: it hides her by `place ... 0`, as its own button did; she never
//                                   hides herself
#pragma once
#include <QByteArray>
#include <QList>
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

  // one line from the System UI (without its newline): a place applied, "speaks 2" taken, anything else ignored
  void line(const QByteArray &line);

  bool asks() const { return two_; } // the System UI takes her asks and her state
  // what: one of Asks. false, and nothing said: the System UI does not take it, or it is no such word
  static inline const QList<QByteArray> Asks{"home", "settings", "small"};
  bool ask(const QString &what);
  // what stands for her shows: asleep, awake, hearing, speaking, away. Said when it changes; kept until it is taken
  void state(const QByteArray &s);

signals:
  void asksChanged();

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
  bool two_ = false;    // the System UI said "speaks 2"
  QByteArray state_;    // the last state given ("": none yet)
  quint64 pending_ = 0; // the place waiting for a frame (0: none)
  QRect placed_;        // what the pending place asked for
};
