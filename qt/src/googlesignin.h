// googlesignin.h: the person's Google sign-in from her Qt app (Qt NetworkAuth): OAuth 2.0's authorization code flow
// with PKCE (S256) through the system's browser, Google's page sending the person back to a one-time listener on
// 127.0.0.1 (a random port), with Nina's own Desktop client. The person signs in and allows at Google: Nina never sees
// their password. Asked offline (a refresh token), with "select_account consent" (the account chosen each time, and a
// refresh token given again) and include_granted_scopes. What Google allowed comes back as it said it: the person may
// leave some permissions unticked (Granted.scopes); the account's address is read from the id_token (openid email).
//
// Google's state is checked by Qt (a callback without this sign-in's state is refused); the code is exchanged once.
#pragma once
#include "googlecloud.h"
#include "googlefiles.h"
#include <QObject>
#include <QPointer>
#include <QStringList>
#include <QUrl>

class QOAuth2AuthorizationCodeFlow;
class QOAuthHttpServerReplyHandler;
class QNetworkAccessManager;

struct GoogleGranted {
  QString access, refresh, account;
  QStringList scopes; // as Google granted them (its own names: "email" comes back as …/auth/userinfo.email)
};

class GoogleSignIn : public QObject {
  Q_OBJECT
public:
  explicit GoogleSignIn(QNetworkAccessManager *nam, QObject *parent = nullptr);
  ~GoogleSignIn() override;
  // start: a sign-in for SCOPES (any sign-in still open ends first); browse(url) asks for Google's page to be opened
  void start(const GoogleClient &client, const QStringList &scopes, const GoogleBases &bases);
  void cancel();
  bool running() const { return flow_ != nullptr; }
  QUrl page() const { return page_; } // Google's page of the sign-in open (to open again)

  static QString emailOf(const QString &idToken); // the id_token's email claim (from Google over TLS: read, not verified)

signals:
  void browse(const QUrl &url);
  void signedIn(const GoogleGranted &granted);
  void failed(const QString &words);

private:
  void end();
  void endLater(); // ended now, its listener closed a moment later: the browser's page is written after we are told
  QNetworkAccessManager *nam_;
  QOAuth2AuthorizationCodeFlow *flow_ = nullptr;
  QOAuthHttpServerReplyHandler *reply_ = nullptr;
  QUrl page_;
};
