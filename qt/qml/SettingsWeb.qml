// SettingsWeb: her settings as Live's own page in her window (Presenter.settingsPage: her panel's side.html?page=settings),
// in a build with Qt WebEngine. The owner (2026-12-24): her settings page has Plugins, Who is here today, Nina, Sound
// bubble and Her models, as the cards on Live's host, a web view and no Qt port of them; a plugin's own settings card
// (Google services's) stays; Android's is not this window's. So the page is Live's, unchanged, its cards answered by her panel (/api/state, /api/do);
// only what is not on his list is left out of sight here: Live's tabs to her other pages, her Setup card (her window
// has its own setup), the narration's settings and the backups.
import QtQuick
import QtWebEngine

Rectangle {
    id: v
    objectName: "settings-web"
    color: Theme.page
    // the cards kept, by their elements' names; a plugin's card is marked data-plugin by Live's page
    readonly property var cards: ["nina-plugins-card", "nina-persona-card", "nina-settings-card", "nina-bubble-card", "nina-models-card"]
    // plugins whose cards are not this window's: Nina Qt runs on Linux (a desktop, AGL), Android's card is the phone's
    // (the owner, 2026-12-24)
    readonly property var notHere: ["nina-android"]
    readonly property string css: "nav{display:none!important}" +
        "section.page[data-path=settings]>:not(" + cards.join("):not(") + "):not([data-plugin]){display:none!important}" +
        notHere.map(n => "section.page[data-path=settings]>[data-plugin=\"" + n + "\"]{display:none!important}").join("")
    WebEngineProfile { id: kept; offTheRecord: true } // nothing of the page kept in her profile or another's
    // her core the car's (Presenter.pageHost): the car's own settings page, served and answered by the page host;
    // its scheme handler on this profile before the page is asked for
    property bool hosted: false
    property QtObject link: null // its link (pagehost.h): one per view
    Component.onCompleted: if (Presenter.pageHost) { link = Presenter.pageHost.view(kept); hosted = true }
    Connections {
        target: v.link
        function onTell(plugin, js) { if (plugin === "settings") web.runJavaScript(js) }
    }
    WebEngineView {
        id: web
        objectName: "settings-web-view"
        anchors.fill: parent
        profile: kept
        backgroundColor: Theme.page
        url: Presenter.pageHost && !v.hosted ? "" : Presenter.settingsPage
        userScripts.collection: [{
            name: "nina-qt-settings",
            injectionPoint: WebEngineScript.DocumentCreation,
            worldId: WebEngineScript.MainWorld,
            // at its creation the page has no element yet: a sheet adopted by the document is there before its first card
            sourceCode: "(() => { const s = new CSSStyleSheet(); s.replaceSync(" + JSON.stringify(v.css) +
                        "); document.adoptedStyleSheets = [...document.adoptedStyleSheets, s]; })();"
        }]
        // a link of a card's that opens a window of its own (a marketplace's page): the system's browser, not here
        onNewWindowRequested: req => Qt.openUrlExternally(req.requestedUrl)
    }
}
