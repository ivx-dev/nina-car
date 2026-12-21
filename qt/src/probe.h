// probe.h: the test probe (nina-testing tests/qt/qt.mjs drives the app through it, and is its contract): HTTP JSON on
// 127.0.0.1 only, on only with the environment's NINA_QT_PROBE=127.0.0.1:PORT, and only in a build with the option
// NINA_QT_PROBE (a release build has none). Every element and control has a stable objectName (qt.mjs names them).
//   GET  /items              [{name, type, text, visible, enabled, checked, value, x, y, w, h}] every item with an objectName
//   POST /click  {name}      a tap at its centre (scrolled into view first) ({ok} | 404 {error})
//   POST /fill   {name, text} its text replaced as typed (its focus, all selected, the text as a key press)
//   POST /key    {key}       a key to the focused item (Tab, Backtab, Return, Escape, Left, Right, Up, Down, Space)
//   POST /set    {name, value} a select or a slider set as the person does (the control's own probeSet)
//   GET  /shot               the window as PNG
#pragma once
#include <QPointer>
#include <QQuickWindow>
#include <QTcpServer>

class Probe : public QObject {
  Q_OBJECT
public:
  // start: from NINA_QT_PROBE (127.0.0.1:PORT; any other host refused); null when it is not set
  static Probe *start(QQuickWindow *w, QObject *parent);
  // setWindow: the window it reads and taps from now (the picker's, then a profile's)
  void setWindow(QQuickWindow *w) { win_ = w; }

private:
  Probe(QQuickWindow *w, QObject *parent) : QObject(parent), win_(w) {}
  QPointer<QQuickWindow> win_;
  QTcpServer server_;
  void serve(QTcpSocket *s);
  QByteArray answer(const QByteArray &method, const QByteArray &path, const QByteArray &body, QByteArray *type, int *code);
};
