#include "port.h"
#include "int64names.h"
#include <QJsonArray>
#include <QSet>

// jsonName: protojson's name of a proto field (lowerCamelCase); the proto's int64 fields are named with no json_name
static QString jsonName(const char *field) {
  QString out;
  bool up = false;
  for (const char *c = field; *c; ++c) {
    if (*c == '_') { up = true; continue; }
    out += up ? QChar(*c).toUpper() : QChar(*c);
    up = false;
  }
  return out;
}

static const QSet<QString> &int64Set() {
  static const QSet<QString> s = [] {
    QSet<QString> x;
    for (const char *const *n = kInt64Names; *n; ++n) { x.insert(QString::fromLatin1(*n)); x.insert(jsonName(*n)); }
    return x;
  }();
  return s;
}

bool Port::isInt64(const QString &name) { return int64Set().contains(name); }

static QJsonValue norm(const QJsonValue &v, bool int64) {
  if (v.isObject()) return Port::normal(v.toObject());
  if (v.isArray()) {
    QJsonArray a;
    for (const auto &x : v.toArray()) a.append(norm(x, int64));
    return a;
  }
  if (int64 && v.isString()) {
    bool ok = false;
    const qint64 n = v.toString().toLongLong(&ok);
    if (ok) return QJsonValue(double(n));
  }
  return v;
}

QJsonObject Port::normal(const QJsonObject &o) {
  QJsonObject out;
  for (auto it = o.begin(); it != o.end(); ++it) out.insert(it.key(), norm(it.value(), isInt64(it.key())));
  return out;
}
