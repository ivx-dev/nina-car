// screen.h: what her screens show (her panel's one record: guests, openGuest, stg; nina-live docs/design/qt-view.md,
// steps 4 and 5b), as this view follows it and writes it. Her core keeps the record and puts her tools' cards in it;
// this view draws it, and writes only what the person changed (as nina-presenter.js saveScreen does):
//   follow(rec)   another run of her panel (epoch): its revisions anew; a revision not after the last known: nothing;
//                 this view's own write told back: nothing; a write of its own still out: held, shown after its answer
//                 only if it came after it
//   a card        closed: a drop by its key, applied by her panel to the record as it is (nothing her core put
//                 meanwhile overwritten); opened or docked: open_guest with open_was, the open card this view saw (her
//                 panel takes it only if that card is still the open one: a dock never closes a card her core opened
//                 at the same moment)
//   the stage     docked, opened or closed: its record
#pragma once
#include "port.h"
#include <QJsonArray>
#include <QObject>
#include <QVariantList>
#include <QVariantMap>
#include <qqmlintegration.h>

class Screen : public QObject {
  Q_OBJECT
  QML_ELEMENT
  QML_UNCREATABLE("her screen record: Presenter.screen")
  Q_PROPERTY(QVariantList guests READ guests NOTIFY changed)   // each a Guest (protojson), with its key
  Q_PROPERTY(QString openGuest READ openGuest NOTIFY changed)  // the card open: a guest's key, "stage", or ""
  Q_PROPERTY(QVariantMap stage READ stage NOTIFY changed)      // the Stage, or {} (none)
  Q_PROPERTY(qint64 rev READ rev NOTIFY changed)
  Q_PROPERTY(QString id READ id CONSTANT)
public:
  Screen(Port *port, const QString &id, QObject *parent = nullptr);

  QVariantList guests() const { return shown_.value("guests").toArray().toVariantList(); }
  QString openGuest() const { return shown_.value("openGuest").toString(); }
  QVariantMap stage() const { return shown_.value("stg").toObject().toVariantMap(); }
  qint64 rev() const { return rev_; }
  QString id() const { return id_; }

  void follow(const QJsonObject &rec); // a "screen" event, or her state's facts.screen
  void write(const QJsonObject &fields);      // a person's change: drawn at once, told to her panel
  static QJsonObject applied(QJsonObject record, const QJsonObject &fields); // a write's fields on a record

  // a person's acts
  Q_INVOKABLE void open(const QString &key);  // a glyph tapped: its card open (the open one's glyph: docked)
  Q_INVOKABLE void dock();                    // the open card to its glyph
  Q_INVOKABLE void close(const QString &key); // closed: its glyph gone (a tool's card, the radio); else docked
  Q_INVOKABLE void stageDock();               // the stage to its glyph
  Q_INVOKABLE void stageClose();              // no stage

signals:
  void changed();
  void refused(const QString &error); // a write refused twice, or not reached

private:
  Port *port_;
  QString id_;
  QJsonObject shown_;     // the record as this view shows it (its own writes in it at once)
  qint64 rev_ = 0;        // the last revision known
  double epoch_ = -1;     // the run that revision is of
  int writing_ = 0;       // writes still out
  QJsonObject held_;      // a record heard while a write was out
  void show(const QJsonObject &rec);

  void answered(qint64 r);
};
