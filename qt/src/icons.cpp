#include "icons.h"
#include <QFile>
#include <QPainter>
#include <QRegularExpression>
#include <QSvgRenderer>

Icons::Icons(const QString &assetsDir) : QQuickImageProvider(QQuickImageProvider::Image) {
  QFile f(assetsDir + "/nina-icons.js");
  if (!f.open(QIODevice::ReadOnly)) return;
  const QString js = QString::fromUtf8(f.readAll());
  static const QRegularExpression re(R"re("(mdi:[a-z0-9-]+)":\s*'([^']*)')re");
  for (auto it = re.globalMatch(js); it.hasNext();) {
    const auto m = it.next();
    paths_.insert(m.captured(1), m.captured(2));
  }
}

QImage Icons::requestImage(const QString &id, QSize *size, const QSize &requested) {
  const int q = id.indexOf('?');
  const QString name = q < 0 ? id : id.left(q);
  QString colour = "ffffff";
  if (q >= 0) {
    static const QRegularExpression c(R"(c=([0-9a-fA-F]{6}))");
    const auto m = c.match(id.mid(q));
    if (m.hasMatch()) colour = m.captured(1);
  }
  const QString body = paths_.value(name, R"(<circle cx="12" cy="12" r="3"/>)");
  const QByteArray svg = QString(R"(<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="#%1" )"
                                 R"(stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">%2</svg>)")
                             .arg(colour, body).toUtf8();
  const QSize s = requested.isValid() && !requested.isEmpty() ? requested : QSize(48, 48);
  QImage img(s, QImage::Format_ARGB32_Premultiplied);
  img.fill(Qt::transparent);
  QSvgRenderer r(svg);
  QPainter p(&img);
  p.setRenderHint(QPainter::Antialiasing);
  r.render(&p);
  if (size) *size = s;
  return img;
}
