// icons.h: her line icons (nina-kiosk ha-ui/www/nina/nina-icons.js, read from her www at the start: no copy), drawn as
// that file draws them: one stroke, 1.8 wide, round, in a colour. QML: "image://icon/mdi:radio" (white) or
// "image://icon/mdi:radio?c=d97757". A name she has no icon for: a dot, as on the web.
#pragma once
#include <QHash>
#include <QQuickImageProvider>

class Icons : public QQuickImageProvider {
public:
  explicit Icons(const QString &assetsDir);
  QImage requestImage(const QString &id, QSize *size, const QSize &requested) override;
  bool has(const QString &name) const { return paths_.contains(name); }
  int count() const { return int(paths_.size()); }

private:
  QHash<QString, QString> paths_; // an mdi name: its SVG elements
};
