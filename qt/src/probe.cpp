#include "probe.h"
#include <QBuffer>
#include <QGuiApplication>
#include <QHostAddress>
#include <QJsonArray>
#include <QJsonDocument>
#include <QJsonObject>
#include <QKeyEvent>
#include <QMouseEvent>
#include <QPointingDevice>
#include <QRegularExpression>
#include <QQuickItem>
#include <QTcpSocket>
#include <QTimer>

Probe *Probe::start(QQuickWindow *w, QObject *parent) {
  const QString at = qEnvironmentVariable("NINA_QT_PROBE");
  if (at.isEmpty()) return nullptr;
  const int c = at.lastIndexOf(':');
  const QHostAddress host(at.left(c));
  const int port = at.mid(c + 1).toInt();
  if (c < 0 || !host.isLoopback() || port <= 0) {
    qWarning("probe: NINA_QT_PROBE must be 127.0.0.1:PORT: none started");
    return nullptr;
  }
  auto *p = new Probe(w, parent);
  if (!p->server_.listen(host, quint16(port))) {
    qWarning("probe: %s not free", qPrintable(at));
    delete p;
    return nullptr;
  }
  connect(&p->server_, &QTcpServer::newConnection, p, [p] {
    while (auto *s = p->server_.nextPendingConnection()) p->serve(s);
  });
  qInfo("probe: on %s", qPrintable(at));
  return p;
}

void Probe::serve(QTcpSocket *s) {
  auto buf = std::make_shared<QByteArray>();
  connect(s, &QTcpSocket::disconnected, s, &QObject::deleteLater);
  connect(s, &QTcpSocket::readyRead, this, [this, s, buf] {
    buf->append(s->readAll());
    const int end = buf->indexOf("\r\n\r\n");
    if (end < 0) return;
    const QList<QByteArray> lines = buf->left(end).split('\n');
    const QList<QByteArray> first = lines.value(0).trimmed().split(' ');
    int length = 0;
    for (const auto &l : lines)
      if (l.toLower().startsWith("content-length:")) length = l.mid(15).trimmed().toInt();
    if (buf->size() < end + 4 + length) return;
    const QByteArray body = buf->mid(end + 4, length);
    QByteArray type = "application/json";
    int code = 200;
    const QByteArray out = answer(first.value(0), first.value(1), body, &type, &code);
    s->write("HTTP/1.1 " + QByteArray(code == 200 ? "200 OK" : "404 Not Found") + "\r\nContent-Type: " + type + "\r\nContent-Length: " + QByteArray::number(out.size()) +
             "\r\nConnection: close\r\n\r\n" + out);
    s->disconnectFromHost();
  });
}

static QString typeOf(QObject *o) {
  QString t = QString::fromLatin1(o->metaObject()->className());
  t.remove(QRegularExpression("_QML(TYPE)?_\\d+$"));
  t.remove(QRegularExpression("^QQuick"));
  return t;
}

static void collect(QQuickItem *it, QJsonArray &out) {
  if (!it->objectName().isEmpty()) {
    QJsonObject o{{"name", it->objectName()}, {"type", typeOf(it)}, {"visible", it->isVisible()},
                  {"enabled", it->isEnabled()}, {"focus", it->hasActiveFocus()}};
    for (const char *p : {"text", "checked", "value", "currentText"}) {
      const QVariant v = it->property(p);
      if (v.isValid()) o.insert(QLatin1String(p) == QLatin1String("currentText") ? "text" : p, QJsonValue::fromVariant(v));
    }
    const QRectF r = it->mapRectToScene(QRectF(0, 0, it->width(), it->height()));
    o.insert("x", r.x());
    o.insert("y", r.y());
    o.insert("w", r.width());
    o.insert("h", r.height());
    out.append(o);
  }
  for (QQuickItem *c : it->childItems()) collect(c, out);
}

// find: the visible item of that name (the first, in the order drawn); an invisible one only when none is visible
static QQuickItem *find(QQuickItem *it, const QString &name, bool visibleOnly) {
  if (it->objectName() == name && (!visibleOnly || it->isVisible())) return it;
  for (QQuickItem *c : it->childItems())
    if (QQuickItem *f = find(c, name, visibleOnly)) return f;
  return nullptr;
}

// inView: each Flickable around it scrolled so it is seen
static void inView(QQuickItem *it) {
  for (QQuickItem *p = it->parentItem(); p; p = p->parentItem()) {
    if (!p->inherits("QQuickFlickable")) continue;
    QQuickItem *content = p->property("contentItem").value<QQuickItem *>();
    if (!content) continue;
    const QRectF r = it->mapRectToItem(content, QRectF(0, 0, it->width(), it->height()));
    const qreal y = p->property("contentY").toReal(), h = p->height();
    const qreal maxY = qMax<qreal>(0, p->property("contentHeight").toReal() - h);
    if (r.top() < y) p->setProperty("contentY", qBound<qreal>(0, r.top() - 8, maxY));
    else if (r.bottom() > y + h) p->setProperty("contentY", qBound<qreal>(0, r.bottom() - h + 8, maxY));
  }
}

static int keyOf(const QString &k) {
  static const QHash<QString, int> keys{{"Return", Qt::Key_Return}, {"Enter", Qt::Key_Return}, {"Tab", Qt::Key_Tab}, {"Backtab", Qt::Key_Backtab},
    {"Escape", Qt::Key_Escape}, {"Space", Qt::Key_Space}, {"Up", Qt::Key_Up}, {"Down", Qt::Key_Down},
    {"Left", Qt::Key_Left}, {"Right", Qt::Key_Right}, {"Backspace", Qt::Key_Backspace}};
  return keys.value(k, 0);
}

QByteArray Probe::answer(const QByteArray &method, const QByteArray &path, const QByteArray &body, QByteArray *type, int *code) {
  auto err = [code](const QString &e) { *code = 404; return QJsonDocument(QJsonObject{{"error", e}}).toJson(QJsonDocument::Compact); };
  auto ok = [] { return QByteArray(R"({"ok":true})"); };
  if (!win_) return err("no window");
  QQuickItem *root = win_->contentItem();
  if (method == "GET" && path == "/items") {
    QJsonArray out;
    collect(root, out);
    return QJsonDocument(out).toJson(QJsonDocument::Compact);
  }
  if (method == "GET" && path == "/shot") {
    const QImage img = win_->grabWindow();
    QByteArray png;
    QBuffer b(&png);
    b.open(QIODevice::WriteOnly);
    img.save(&b, "PNG");
    *type = "image/png";
    return png;
  }
  const QJsonObject a = QJsonDocument::fromJson(body).object();
  const QString name = a.value("name").toString();
  QQuickItem *it = name.isEmpty() ? nullptr : find(root, name, true);
  if (!it && !name.isEmpty()) it = find(root, name, false);
  if (method == "POST" && path == "/click") {
    if (!it) return err("no item " + name);
    if (!it->isVisible() || !it->isEnabled()) return err(name + " is not visible or not enabled");
    inView(it);
    // at: [x, y] in the item (a place in a web view's page); else its middle
    const QJsonArray at = a.value("at").toArray();
    const QPointF c = it->mapToScene(at.size() == 2 ? QPointF(at[0].toDouble(), at[1].toDouble()) : QPointF(it->width() / 2, it->height() / 2));
    QMouseEvent press(QEvent::MouseButtonPress, c, c, win_->mapToGlobal(c), Qt::LeftButton, Qt::LeftButton, Qt::NoModifier);
    QMouseEvent release(QEvent::MouseButtonRelease, c, c, win_->mapToGlobal(c), Qt::LeftButton, Qt::NoButton, Qt::NoModifier);
    QCoreApplication::sendEvent(win_, &press);
    QCoreApplication::sendEvent(win_, &release);
    return ok();
  }
  if (method == "POST" && path == "/fill") {
    if (!it) return err("no item " + name);
    inView(it);
    it->forceActiveFocus(Qt::OtherFocusReason);
    QMetaObject::invokeMethod(it, "selectAll");
    const QString text = a.value("text").toString();
    QKeyEvent k(QEvent::KeyPress, text.isEmpty() ? int(Qt::Key_Delete) : 0, Qt::NoModifier, text);
    QCoreApplication::sendEvent(win_, &k);
    return ok();
  }
  if (method == "POST" && path == "/set") {
    if (!it) return err("no item " + name);
    if (!QMetaObject::invokeMethod(it, "probeSet", Q_ARG(QVariant, a.value("value").toVariant())))
      return err(name + " has no probeSet");
    return ok();
  }
  if (method == "POST" && path == "/key") {
    const int key = keyOf(a.value("key").toString());
    if (!key) return err("no key " + a.value("key").toString());
    if (it) it->forceActiveFocus(Qt::OtherFocusReason);
    const QString text = key == Qt::Key_Return ? "\r" : key == Qt::Key_Space ? " " : "";
    QKeyEvent press(QEvent::KeyPress, key, Qt::NoModifier, text), release(QEvent::KeyRelease, key, Qt::NoModifier, text);
    QCoreApplication::sendEvent(win_, &press);
    QCoreApplication::sendEvent(win_, &release);
    return ok();
  }
  return err("no such call: " + QString::fromLatin1(method + " " + path));
}
