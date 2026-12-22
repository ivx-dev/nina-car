#include "googlesignin.h"
#include <QHostAddress>
#include <QJsonDocument>
#include <QJsonObject>
#include <QMultiMap>
#include <QNetworkAccessManager>
#include <QOAuth2AuthorizationCodeFlow>
#include <QOAuthHttpServerReplyHandler>
#include <QTimer>
#include <QVariant>

GoogleSignIn::GoogleSignIn(QNetworkAccessManager *nam, QObject *parent) : QObject(parent), nam_(nam) {}

GoogleSignIn::~GoogleSignIn() { end(); }

QString GoogleSignIn::emailOf(const QString &idToken) {
  const QStringList parts = idToken.split('.');
  if (parts.size() < 2) return {};
  const QByteArray payload = QByteArray::fromBase64(parts[1].toLatin1(), QByteArray::Base64UrlEncoding);
  return QJsonDocument::fromJson(payload).object().value("email").toString();
}

void GoogleSignIn::end() {
  if (reply_) { reply_->close(); reply_->deleteLater(); reply_ = nullptr; }
  if (flow_) { flow_->disconnect(this); flow_->deleteLater(); flow_ = nullptr; }
  page_ = QUrl();
}

// endLater: Qt's listener tells us of Google's answer before it writes the browser its page: closed at once, the
// person's tab would show a broken connection instead of "go back to Nina"
void GoogleSignIn::endLater() {
  QPointer<QOAuthHttpServerReplyHandler> r = reply_;
  QPointer<QOAuth2AuthorizationCodeFlow> f = flow_;
  if (f) f->disconnect(this);
  reply_ = nullptr;
  flow_ = nullptr;
  page_ = QUrl();
  QTimer::singleShot(0, this, [r, f] {
    if (r) { r->close(); r->deleteLater(); }
    if (f) f->deleteLater();
  });
}

void GoogleSignIn::cancel() { end(); }

void GoogleSignIn::start(const GoogleClient &client, const QStringList &scopes, const GoogleBases &bases) {
  end();
  flow_ = new QOAuth2AuthorizationCodeFlow(nam_, this);
  // on 127.0.0.1 only, a port of the system's choice (the plain constructor listens on every address: not that)
  reply_ = new QOAuthHttpServerReplyHandler(QHostAddress::LocalHost, 0, this);
  reply_->setCallbackPath("/");
  reply_->setCallbackText("<!doctype html><meta charset=utf-8><title>Nina</title>"
                          "<body style='font:18px system-ui;background:#0d0b0a;color:#fff;padding:3em'>"
                          "<p>Done: Nina has your answer. You can close this tab and go back to her window.</p>");
  if (!reply_->isListening()) {
    emit failed("her sign-in could not listen on this machine for Google's answer");
    end();
    return;
  }
  flow_->setReplyHandler(reply_);
  flow_->setAuthorizationUrl(QUrl(bases.auth));
  flow_->setTokenUrl(QUrl(bases.token));
  flow_->setClientIdentifier(client.id);
  flow_->setClientIdentifierSharedKey(client.secret); // a Desktop client's: Google asks for it with the code
  QSet<QByteArray> asked;
  for (const QString &s : scopes) asked.insert(s.toUtf8());
  flow_->setRequestedScopeTokens(asked);
  flow_->setPkceMethod(QOAuth2AuthorizationCodeFlow::PkceMethod::S256);
  flow_->setModifyParametersFunction([](QAbstractOAuth::Stage stage, QMultiMap<QString, QVariant> *p) {
    if (stage != QAbstractOAuth::Stage::RequestingAuthorization) return;
    p->replace("access_type", "offline");
    p->replace("prompt", "select_account consent");
    p->replace("include_granted_scopes", "true");
  });
  connect(flow_, &QAbstractOAuth::authorizeWithBrowser, this, [this](const QUrl &u) { page_ = u; emit browse(u); });
  connect(flow_, &QAbstractOAuth::granted, this, [this] {
    GoogleGranted g;
    g.access = flow_->token();
    g.refresh = flow_->refreshToken();
    g.account = emailOf(flow_->idToken());
    for (const QByteArray &s : flow_->grantedScopeTokens()) g.scopes << QString::fromUtf8(s);
    g.scopes.sort();
    endLater();
    if (g.refresh.isEmpty()) { emit failed("Google gave no lasting permission (no refresh token): sign in again"); return; }
    emit signedIn(g);
  });
  connect(flow_, &QAbstractOAuth2::serverReportedErrorOccurred, this,
          [this](const QString &error, const QString &description, const QUrl &) {
    endLater();
    if (error == "access_denied") emit failed("you did not allow Nina at Google");
    else emit failed("Google refused the sign-in: " + error + (description.isEmpty() ? QString() : " (" + description + ")"));
  });
  connect(flow_, &QAbstractOAuth::requestFailed, this, [this](QAbstractOAuth::Error e) {
    if (!flow_) return; // told already (serverReportedErrorOccurred comes first)
    endLater();
    switch (e) {
    case QAbstractOAuth::Error::OAuthCallbackNotVerified: emit failed("an answer that was not this sign-in's was refused"); break;
    case QAbstractOAuth::Error::NetworkError: emit failed("Google could not be reached to finish the sign-in"); break;
    default: emit failed("the sign-in did not finish (" + QString::number(int(e)) + ")"); break;
    }
  });
  flow_->grant();
}
