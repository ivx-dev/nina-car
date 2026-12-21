// probe.h: the test probe (nina-testing drives the app through it): HTTP JSON on 127.0.0.1 only, on only with the
// environment's NINA_QT_PROBE=127.0.0.1:PORT, and only in a build with the option NINA_QT_PROBE (a release build has
// none). Every element and control has a stable objectName (a field's name, a button's text).
//   GET  /items                    [{objectName, type, text, visible, enabled, checked, value, focus, geometry}]
//   POST /click {name}             a tap at its centre (scrolled into view first)
//   POST /fill  {name, text}       its text replaced as typed (its focus, all selected, the text as a key press)
//   POST /set   {name, value}      a select or a slider set as the person does (the control's own probeSet)
//   POST /key   {key, name?}       a key (Enter, Tab, Backtab, Escape, Space, Up, Down, Left, Right) to the focus
//   GET  /grab                     the window as PNG
#pragma once
#include <QPointer>
#include <QQuickWindow>
#include <QTcpServer>

class Probe : public QObject {
  Q_OBJECT
public:
  // start: from NINA_QT_PROBE (127.0.0.1:PORT; any other host refused); null when it is not set
  static Probe *start(QQuickWindow *w, QObject *parent);

private:
  Probe(QQuickWindow *w, QObject *parent) : QObject(parent), win_(w) {}
  QPointer<QQuickWindow> win_;
  QTcpServer server_;
  void serve(QTcpSocket *s);
  QByteArray answer(const QByteArray &method, const QByteArray &path, const QByteArray &body, QByteArray *type);
};
