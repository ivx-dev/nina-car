// googlefiles.h: her Google setup's files in a profile's folder, the folder her core runs in as its HOME (nina-live
// mobile/cmd/nina-local -home DIR): the same files, in the same form, as nina-live's own setup writes there, so her core
// reads them as they are.
//
//   .config/nina/google-token.json            the OAuth client and the person's refresh token, the scopes Google granted,
//                                             the account, the projects made (role → id) and the one her calls count on
//   .config/nina/google-token-services.json   the person's choice of services: {"services": [...]}
//   .config/fsttm/gemini.key                  her voice's Gemini key (Gemini Live)
//   .config/fsttm/gemini-tasks.key            her tasks' Gemini key
//   .config/nina/youtube.key                  her video search's key
//   nina/nina-signin-desktop.json             Nina's own Desktop OAuth client (Google's JSON; its profile's prepare puts
//                                             it there), else .config/nina/nina-signin-desktop.json
//
// Every secret is a file of its own, 0600 in 0700 folders; one replaced by a different one is kept beside it (.prev):
// a key once made is never lost. Nothing here logs a secret.
#pragma once
#include <QDateTime>
#include <QJsonObject>
#include <QMap>
#include <QString>
#include <QStringList>

struct GoogleFiles {
  QString home; // the profile's folder
  QString token() const { return home + "/.config/nina/google-token.json"; }
  QString choice() const { return home + "/.config/nina/google-token-services.json"; }
  QString voiceKey() const { return home + "/.config/fsttm/gemini.key"; }
  QString tasksKey() const { return home + "/.config/fsttm/gemini-tasks.key"; }
  QString youtubeKey() const { return home + "/.config/nina/youtube.key"; }
  QStringList clientFiles() const {
    return {home + "/nina/nina-signin-desktop.json", home + "/.config/nina/nina-signin-desktop.json"};
  }

  // writeSecret: DATA at PATH, 0600 (its folders made 0700); a different file there before kept as PATH.prev
  static bool writeSecret(const QString &path, const QByteArray &data, QString *err = nullptr);
  // readKey: a key file's key (the first line that is not blank or a comment; NAME=key: the key); "" when none
  static QString readKey(const QString &path);
};

// GoogleClient: an OAuth client from Google's JSON ({"installed": {...}}: a Desktop app's)
struct GoogleClient {
  QString id, secret;
  bool ok() const { return !id.isEmpty() && !secret.isEmpty(); }
  static GoogleClient parse(const QByteArray &json);
  // find: the first of FILES that holds a Desktop client (WANT: that client's id only; "": any)
  static GoogleClient find(const QStringList &files, const QString &want = {});
};

// GoogleToken: google-token.json, its unknown fields kept as they were (nina-live may write more)
struct GoogleToken {
  QString clientId, clientSecret, refreshToken, account, quotaProject;
  QStringList scopes;
  QDateTime granted;
  QMap<QString, QString> projects; // role (voice, tasks) → project id
  QJsonObject rest;                // every field read, kept on write

  bool ok() const { return !clientId.isEmpty() && !refreshToken.isEmpty(); }
  static GoogleToken read(const QString &path); // none or unreadable: !ok()
  QByteArray json() const;
};
