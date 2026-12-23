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
  // her face card's own (nina-card.js: its home and gear buttons, its dock's tabs), drawn as there; "live:small" is the
  // car's one more button (make her small), a stroke as theirs
  paths_.insert("live:home", QStringLiteral(R"(<path d="M3 11l9-7 9 7M5 10v10h14V10"/><path d="M12 17.5l-2.3-2.2a1.4 1.4 0 0 1 2.3-1.7 1.4 1.4 0 0 1 2.3 1.7z"/>)"));
  paths_.insert("live:gear", QStringLiteral(R"(<circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.7 1.7 0 0 0 .3 1.8l.1.1a2 2 0 1 1-2.8 2.8l-.1-.1a1.7 1.7 0 0 0-1.8-.3 1.7 1.7 0 0 0-1 1.5V21a2 2 0 1 1-4 0v-.1a1.7 1.7 0 0 0-1.1-1.5 1.7 1.7 0 0 0-1.8.3l-.1.1a2 2 0 1 1-2.8-2.8l.1-.1a1.7 1.7 0 0 0 .3-1.8 1.7 1.7 0 0 0-1.5-1H3a2 2 0 1 1 0-4h.1a1.7 1.7 0 0 0 1.5-1.1 1.7 1.7 0 0 0-.3-1.8l-.1-.1a2 2 0 1 1 2.8-2.8l.1.1a1.7 1.7 0 0 0 1.8.3H9a1.7 1.7 0 0 0 1-1.5V3a2 2 0 1 1 4 0v.1a1.7 1.7 0 0 0 1 1.5 1.7 1.7 0 0 0 1.8-.3l.1-.1a2 2 0 1 1 2.8 2.8l-.1.1a1.7 1.7 0 0 0-.3 1.8V9a1.7 1.7 0 0 0 1.5 1H21a2 2 0 1 1 0 4h-.1a1.7 1.7 0 0 0-1.5 1z"/>)"));
  paths_.insert("live:small", QStringLiteral(R"(<path d="M6 12h12"/>)"));
  paths_.insert("live:music", QStringLiteral(R"(<rect x="3" y="8" width="18" height="12" rx="2"/><path d="M7 8l10-4"/><circle cx="8" cy="14" r="2.5"/><path d="M14 12h4M14 16h4"/>)"));
  paths_.insert("live:timers", QStringLiteral(R"(<circle cx="12" cy="13" r="8"/><path d="M12 9v4l3 2M9 2h6"/>)"));
  paths_.insert("live:weather", QStringLiteral(R"(<circle cx="8" cy="8" r="3"/><path d="M8 2v1.5M2 8h1.5M3.8 3.8l1 1M12.2 3.8l-1 1"/><path d="M9 19h9a3.5 3.5 0 0 0 0-7 5 5 0 0 0-9.6 1.4A2.8 2.8 0 0 0 9 19z"/>)"));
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
