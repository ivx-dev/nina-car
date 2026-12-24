// FaceView: her face, the whole panel (nina-card.js upright): her persona's face (its frames: neutral, talking while she
// speaks, a blink now and then, her head's drift over its depth map; her dark ground and her orb where the frames can't be
// read), what the person said and her answer at the bottom with a line to write to her; the card her screen shows open
// over her lower half (a tool's, the stage) and the glyphs of the others on the edge (Glyphs).
import QtQuick
import QtQuick.Controls.Basic
import QtQuick.Layouts

Item {
    id: face
    objectName: "view-nina"
    property real topInset: 56                 // her top bar, over her face
    property real faceAt: 0.35                 // object-position's y (Live's 35%); the car with its row wrapped: her top
    // car: her panel in a car's System UI (CarPanel): compact, her voice the way in: no glyphs (the System UI has its
    // own controls), no typing, no profile's setup; more of her conversation
    property bool car: false
    readonly property real glyphRoom: car ? 0 : 52                     // the desktop's glyphs: on her right
    readonly property real carGlyphRoom: car && carGlyphs.keys.length > 0 ? carGlyphs.width + 4 : 0 // the car's: on her left
    readonly property real s: car ? Theme.carScale : 1
    readonly property var screen: Presenter.screen
    readonly property var openGuest: screen.guests.find(g => g.key === screen.openGuest) || null
    readonly property bool stageOpen: !!screen.stage.what && !screen.stage.min

    // her look: one of her personas' faces (nina-card.js: the day's, until her panel tells her mood's)
    readonly property var personas: ["graphite", "contact", "inkblue", "booth", "snapshot", "sketch", "tinted", "porcelain"]
    // the look of a day, by the LOCAL date of this screen as Live's (nina-card.js): the process's own zone (TZ, else the
    // machine's /etc/localtime); a machine with none counts in UTC, and then her look turns at UTC's midnight
    function lookOn(d) {
        const day = Math.floor((d - new Date(d.getFullYear(), 0, 0)) / 864e5);
        return personas[(day * 7 + d.getFullYear()) % personas.length];
    }
    readonly property string persona: lookOn(new Date())
    // who stands in for her now (a persona package: her core says its face's folder on this machine and the name it is
    // called by): its frames, the same six; she herself: her own look
    readonly property string standInFace: Presenter.standIn.face || ""
    readonly property string herName: Presenter.standIn.said || "Nina"
    // a stand-in with no folder named (a desktop's core, Live's: its face is her panel's, /personas/NAME/face/, as Live's
    // card loads it): its frames from her panel's web; where they do not load (none there), her own look, as Live's
    readonly property string panelWeb: {
        const w = String(Presenter.panel.web || "");
        return w === "" || w.startsWith("unix:") ? "" : w.indexOf("://") >= 0 ? w : "http://" + w;
    }
    property string noFace: "" // the stand-in whose face her panel did not give
    readonly property string standInDir: standInFace !== "" ? "file://" + standInFace.replace(/\/?$/, "/")
        : Presenter.standIn.name && panelWeb !== "" && noFace !== Presenter.standIn.name
            ? panelWeb + "/personas/" + encodeURIComponent(Presenter.standIn.name) + "/face/" : ""
    function frame(name) {
        if (standInDir) return standInDir + name + ".webp";
        return Presenter.assets.toString().replace(/\/?$/, "/") + "personas/" + persona + "/" + name + ".webp";
    }

    Rectangle { anchors.fill: parent; color: Theme.ground }
    Rectangle { // her orb, large, while her face loads or where it can't be read
        visible: base.status !== Image.Ready
        anchors.centerIn: parent
        anchors.verticalCenterOffset: -parent.height * 0.12
        width: Math.min(parent.width, parent.height) * 0.42; height: width; radius: width / 2
        gradient: Gradient {
            GradientStop { position: 0; color: "#ffd9a8" }
            GradientStop { position: 1; color: "#c96f2e" }
        }
        opacity: Presenter.status.awake ? 0.9 : 0.45
    }

    // Her face (nina-card.js face, animate, gl3d), natively: five frames drawn as edits of one portrait that differ only at
    // the mouth and the eyes; the base never leaves, an overlay's weight eases in and out (70 ms the mouth, 110 the eyes,
    // 400 the smile). While she speaks her mouth cycles at random (no lip sync), she blinks every few seconds, and her
    // head turns a little: a grid over her face whose points her depth map moves, her nose more than her hair, the room
    // and her shoulders not at all (face.vert, face.frag). Asleep, her eyes settle closed and the drawing rests until she
    // wakes. After a reply she may smile. With her voice off, her face "speaks" her written reply as long as saying it
    // would take. No depth map, or no shader (Qt's software renderer): the frames crossfade and sway as the CSS face.
    readonly property var st: Presenter.status
    readonly property bool asleep: !st.mind && !st.awake
    // her mind cannot be reached (no key yet): her words for it (her status's unreachable), in place of the invitation
    readonly property string unreachable: !st.mind && st.unreachable ? String(st.unreachable) : ""
    readonly property bool lean: !!st.hearing && !st.speaking        // she listens: her head leans in
    property double talkUntil: 0
    property string lastSaid: ""
    Connections {
        target: Presenter
        function onSaidChanged() {
            if (Presenter.said === face.lastSaid) return;
            face.lastSaid = Presenter.said;
            if (Presenter.prefs.voice === false && Presenter.said)
                face.talkUntil = Math.max(face.talkUntil, Date.now() + Math.min(20000, 600 + Presenter.said.length * 65));
        }
        function onStatusChanged() { motion.wake(); }
    }
    // targets (0 or 1) her timers set; weights eased towards them each frame
    property real tTalkA: 0; property real tTalkB: 0; property real tBlink: 0; property real tSmile: 0
    property real wTalkA: 0; property real wTalkB: 0; property real wBlink: 0; property real wSmile: 0
    property real ox: 0; property real oy: 0; property real zoom: 1.05
    property real turnGain: 2.2 // her head's turn per unit of drift (face.vert): her nose ~2.5% of the window at most
    property bool wasSpeaking: false
    function talking() { return !!st.speaking || Date.now() < talkUntil; }
    // her senses (the app's Senses, from this machine's sound; none in the tests): her voice's loudness as it plays,
    // her mouth open by it (lip sync: closed, talk-a, talk-b, the wider); where the person speaking is, her head turned
    // to them while they speak and for a while after (the user, 2026-12-21: "gazing towards the speaker")
    readonly property var senses: typeof Senses !== "undefined" ? Senses : null
    property real voice: 0; property double voiceAt: 0
    property real gaze: 0; property double gazeAt: 0
    function synced() { return Date.now() - voiceAt < 200; }
    readonly property bool speaks: !!st.speaking && Presenter.prefs.voice !== false && !st.aside
    onSpeaksChanged: if (senses) senses.speaking(speaks)
    readonly property bool hears: !!st.hearing && !st.speaking
    onHearsChanged: if (senses) senses.listening(hears)
    Connections {
        target: face.senses
        ignoreUnknownSignals: true
        function onVoice(l) { face.voice = l; face.voiceAt = Date.now(); }
        function onHeard(x) { face.gaze += (x - face.gaze) * 0.4; face.gazeAt = Date.now(); motion.wake(); }
    }
    onAsleepChanged: tBlink = asleep ? 1 : 0

    Timer { // her blinks: every 2.5–6.3 s awake, now and then a double one
        id: blinker
        interval: 1500; repeat: false; running: face.visible && base.status === Image.Ready
        onTriggered: {
            if (!face.asleep) {
                face.tBlink = 1; blinkOff.start();
                if (Math.random() < 0.15) blinkAgain.start();
            }
            interval = 2500 + Math.random() * 3800; start();
        }
    }
    Timer { id: blinkOff; interval: 120; onTriggered: face.tBlink = face.asleep ? 1 : 0 }
    Timer { id: blinkAgain; interval: 300; onTriggered: { face.tBlink = 1; blinkOff.interval = 110; blinkOff.start(); } }
    Timer { // her mouth while she speaks: a or b or closed, at random every 85–180 ms; after, maybe a smile
        id: mouther
        interval: 120; repeat: false; running: face.visible && base.status === Image.Ready
        onTriggered: {
            if (face.talking() && face.synced()) { // by her voice: opening with its loudness
                const o = face.voice, c = (v) => Math.max(0, Math.min(1, v));
                face.tTalkA = c((o - 0.12) / 0.25) * (1 - c((o - 0.5) / 0.3)); face.tTalkB = 0.7 * c((o - 0.45) / 0.35); // the wide frame never whole (the user: "opened too much")
                face.wasSpeaking = true; motion.wake();
                interval = 40;
            } else if (face.talking()) { // no voice to follow (written, or no senses): at random
                const r = Math.random();
                face.tTalkA = r < 0.4 ? 1 : 0; face.tTalkB = r >= 0.4 && r < 0.75 ? 1 : 0;
                face.wasSpeaking = true; motion.wake();
                interval = 85 + Math.random() * 95;
            } else {
                if (face.wasSpeaking) {
                    face.wasSpeaking = false; face.tTalkA = 0; face.tTalkB = 0;
                    if (Math.random() < 0.55) { face.tSmile = 1; smileOff.interval = 1400 + Math.random() * 1200; smileOff.start(); }
                }
                interval = 120;
            }
            start();
        }
    }
    Timer { id: smileOff; onTriggered: face.tSmile = 0 }
    Timer { // her frames: 30 a second while she listens or speaks, 15 awake and quiet; asleep and settled, none
        id: motion
        property double last: Date.now()
        property int still: 0
        function wake() { still = 0; if (!running && face.visible) { last = Date.now(); start(); } }
        interval: (face.st.speaking || face.st.hearing || face.talking()) ? 33 : 66
        repeat: true
        running: face.visible && base.status === Image.Ready
        onTriggered: {
            const now = Date.now(), dt = Math.min(250, now - last); last = now;
            const ease = (w, t, tau) => w + (t - w) * Math.min(1, dt / tau);
            face.wTalkA = ease(face.wTalkA, face.tTalkA, 70); face.wTalkB = ease(face.wTalkB, face.tTalkB, 70);
            face.wBlink = ease(face.wBlink, face.tBlink, 110); face.wSmile = ease(face.wSmile, face.tSmile, 400);
            const settled = Math.abs(face.tTalkA - face.wTalkA) + Math.abs(face.tTalkB - face.wTalkB)
                          + Math.abs(face.tBlink - face.wBlink) + Math.abs(face.tSmile - face.wSmile) < 0.02;
            if (face.asleep && settled) { if (++still > 8) { stop(); return; } } else still = 0;
            const s = now / 1000, slow = face.asleep, fast = !!face.st.speaking;
            const amp = slow ? 0.012 : fast ? 0.03 : 0.025, sp = slow ? 0.6 : fast ? 1.4 : 1;
            // toward the person who spoke: while they speak and 8 s after, then back to her own drift
            const toward = now - face.gazeAt < 8000 ? face.gaze * 0.05 : 0;
            const tx = amp * Math.sin(s * sp * 2 * Math.PI / 9) * (toward ? 0.4 : 1) + toward + (face.lean && !toward ? 0.02 : 0);
            const ty = amp * 0.5 * Math.sin(s * sp * 2 * Math.PI / 13 + 1);
            face.ox += (tx - face.ox) * Math.min(1, dt / 600); face.oy += (ty - face.oy) * Math.min(1, dt / 600);
            face.zoom = 1.05 + 0.004 * Math.sin(s * 2 * Math.PI / 4.5);
        }
    }

    Item { // the frames: the shader's textures (an Image hidden gives none: they stay shown, under it), and themselves the
        // face where the shader is not
        id: rig
        anchors.fill: parent
        transform: gl.on ? [] : sway
        readonly property list<QtObject> sway: [
            Rotation { origin.x: rig.width / 2; origin.y: rig.height * 0.62; angle: face.ox * 28 },
            Translate { x: face.ox * rig.width * 0.12; y: face.oy * rig.height * 0.12 },
            Scale { origin.x: rig.width / 2; origin.y: rig.height * 0.62; xScale: face.zoom - 0.01; yScale: face.zoom - 0.01 }
        ]
        component Frame: Image {
            anchors.fill: parent
            fillMode: Image.PreserveAspectCrop
            verticalAlignment: Image.AlignTop
            asynchronous: true
            smooth: true
            property bool there: status === Image.Ready
        }
        Frame { id: base; objectName: "face"; source: face.frame("neutral")
                onStatusChanged: if (status === Image.Error && face.standInFace === "" && Presenter.standIn.name)
                                     face.noFace = Presenter.standIn.name } // her panel has no face of it: her own look
        Frame { id: talkA; source: face.frame("talk-a"); opacity: face.wTalkA }
        Frame { id: talkB; source: face.frame("talk-b"); opacity: face.wTalkB }
        Frame { id: smile; source: face.frame("smile"); opacity: face.wSmile }
        Frame { id: blink; source: face.frame("blink"); opacity: face.wBlink }
        Frame { id: depth; source: face.frame("depth"); visible: false }
    }
    ShaderEffect {
        id: gl
        objectName: "face-gl"
        anchors.fill: parent
        // Qt's software renderer (a machine without a GPU; the tests' offscreen) runs no shader: the frames themselves
        readonly property bool on: base.there && depth.there && status !== ShaderEffect.Error
                                   && GraphicsInfo.api !== GraphicsInfo.Software
        visible: on
        // a persona without an overlay yet: the base in its place, weight 0
        property var t0: base
        property var t1: talkA.there ? talkA : base
        property var t2: talkB.there ? talkB : base
        property var t3: blink.there ? blink : base
        property var t4: smile.there ? smile : base
        property var td: depth
        property real w1: talkA.there ? face.wTalkA : 0
        property real w2: talkB.there ? face.wTalkB : 0
        property real w3: blink.there ? face.wBlink : 0
        property real w4: smile.there ? face.wSmile : 0
        property real zoom: face.zoom
        // her head's turn (face.vert): the drift, larger than the web's pixel shift, since here her features move whole
        property vector2d turn: Qt.vector2d(face.ox * face.turnGain, face.oy * face.turnGain)
        property vector2d size: Qt.vector2d(width, height)
        // object-fit: cover, object-position 50% 35%
        readonly property real ia: base.implicitHeight > 0 ? base.implicitWidth / base.implicitHeight : 1
        readonly property real ca: height > 0 ? width / height : 1
        property vector2d vis: ca > ia ? Qt.vector2d(1, ia / ca) : Qt.vector2d(ca / ia, 1)
        property vector2d org: Qt.vector2d((1 - vis.x) * 0.5, (1 - vis.y) * face.faceAt)
        mesh: GridMesh { resolution: Qt.size(48, 80) }
        vertexShader: "qrc:/qt/qml/Nina/shaders/face.vert.qsb"
        fragmentShader: "qrc:/qt/qml/Nina/shaders/face.frag.qsb"
        onStatusChanged: if (status === ShaderEffect.Error) console.warn("nina-qt: her face's shader:", log)
    }
    Rectangle { // darker at the top (her bar) and at the bottom (nina-card.js .face::after)
        anchors.fill: parent
        visible: base.there
        gradient: Gradient {
            GradientStop { position: 0; color: Qt.rgba(20 / 255, 16 / 255, 14 / 255, 0.55) }
            GradientStop { position: 0.18; color: "transparent" }
            GradientStop { position: 1; color: "transparent" }
        }
    }
    Rectangle { // her lower part darker, her words read on it
        anchors { left: parent.left; right: parent.right; bottom: parent.bottom }
        height: parent.height * 0.55
        gradient: Gradient {
            GradientStop { position: 0; color: "transparent" }
            GradientStop { position: 1; color: Qt.rgba(20 / 255, 16 / 255, 14 / 255, face.car ? 0.6 : 0.92) } // the car: Live's .face::after
        }
    }

    ColumnLayout { // the car: Live's ha-card padding 14 16, the hint 18 above the bottom
        anchors { left: parent.left; right: parent.right; bottom: parent.bottom; margins: face.car ? 16 * face.s : 12
                  bottomMargin: face.car ? 14 * face.s : 12 }
        spacing: 8
        // what her screen shows open: over her lower half
        Flickable {
            Layout.fillWidth: true
            Layout.rightMargin: face.glyphRoom // her glyphs
            Layout.leftMargin: face.carGlyphRoom
            Layout.preferredHeight: Math.min(shown.implicitHeight, face.height * 0.5)
            visible: !!shown.item && shown.implicitHeight > 0
            contentHeight: shown.implicitHeight
            clip: true
            boundsBehavior: Flickable.StopAtBounds
            Loader {
                id: shown
                width: parent.width
                // the car: no card over her face, of hers or any other: the System UI draws it in its cards' area (IVX-HMI 20.7)
                sourceComponent: face.car ? null : face.stageOpen ? stageC : face.openGuest ? guestC : null
            }
        }
        Chat { // the conversation, in her lower part: less of it while a card is open over her
            Layout.fillWidth: true
            Layout.rightMargin: face.glyphRoom // her glyphs
            Layout.leftMargin: face.carGlyphRoom
            // the car: her turns where Live lets text lie, below her gradient's 55% (ivx-controller, 24 December: at 400
            // high, Live's whole-card chat reached her eyes), the newest at the bottom, the older fading out upward
            Layout.preferredHeight: face.car ? Math.min(contentHeight, face.height * 0.45 - 14 * face.s - 2)
                                             : Math.min(contentHeight, face.height * (shown.visible ? 0.16 : 0.3))
            live: face.car
            visible: count > 0 || (Presenter.listeningTo >= 0 && Presenter.status.awake !== false) // Live's dots come with no line yet
        }
        Button { // a new profile: her setup (a Google account linked names it)
            id: setup
            objectName: "setup-open"
            visible: !face.car && Presenter.profile !== "" && Presenter.account === "" && !!Presenter.panel.web
            text: "Set her up"
            Layout.alignment: Qt.AlignHCenter
            focusPolicy: Qt.StrongFocus
            Keys.onReturnPressed: Presenter.askSetup()
            onClicked: Presenter.askSetup()
            leftPadding: 18; rightPadding: 18; topPadding: 9; bottomPadding: 9
            contentItem: Label { text: setup.text; color: "white"; font.weight: Font.Medium }
            background: Rectangle { radius: height / 2; color: setup.down ? Theme.press : Theme.accent; FocusRing { r: setup.height / 2 } }
        }
        Label { // another profile's window in front: it hears and speaks (the user: "one profile at a time from topmost window")
            objectName: "aside"
            visible: !face.car && !!Presenter.status.aside
            Layout.alignment: Qt.AlignHCenter
            text: "Another Nina window has the microphone"
            color: Theme.note
            font.pixelSize: Theme.small
        }
        Label { // the car: Live's .hint on her face: white, shadowed, centred, 18 above the bottom
            Layout.fillWidth: face.car || face.unreachable !== ""
            Layout.bottomMargin: face.car ? 4 * face.s : 0
            horizontalAlignment: face.car ? Text.AlignHCenter : Text.AlignLeft
            lineHeight: face.car ? 1.6 : 1
            font.pixelSize: face.car ? 16 * face.s : Theme.font
            style: face.car ? Text.Raised : Text.Normal; styleColor: Qt.rgba(0, 0, 0, 0.7)
            objectName: "nothing-open"
            visible: !face.openGuest && !face.stageOpen && Presenter.said === "" && Presenter.heard === ""
            wrapMode: Text.WordWrap
            text: face.unreachable !== "" ? face.unreachable : face.car ? "Say “" + face.herName + "”, or tap the mic." : "Say “" + face.herName + "”, or write to " + (Presenter.standIn.said ? "them" : "her") + "."
            color: face.car ? "white" : Theme.empty
        }
        RowLayout {
            Layout.fillWidth: true
            visible: !face.car
            spacing: 8
            TextField {
                id: say
                objectName: "say"
                Layout.fillWidth: true
                placeholderText: "Write to " + face.herName
                placeholderTextColor: Qt.rgba(1, 1, 1, 0.45)
                color: Theme.text
                leftPadding: 14; rightPadding: 14
                background: Rectangle { radius: height / 2; color: Qt.rgba(0, 0, 0, 0.45); border.color: say.activeFocus ? Theme.focus : Theme.fieldBorder }
                onAccepted: face.send()
            }
            Loader { Component.onCompleted: setSource("EButton.qml", { d: { text: "Send", act: { path: "type" } }, ctx: face, inRow: true }) }
        }
    }

    // the glyphs on her right edge, under her top bar (after her words in Tab's order: the open card, her line, then these)
    Glyphs { visible: !face.car; active: !face.car; anchors { right: parent.right; rightMargin: 8; top: parent.top; topMargin: face.topInset + 8 } }
    // the car's on her left edge, the edge that faces the cards, from 22% of her height down (IVX-HMI 20.7)
    // Live's 22% down; at the car's scale her top row wraps, and the dock starts under it (not over her buttons)
    readonly property real dockTop: Math.max(height * 0.22, topInset + 8 * s)
    Glyphs { id: carGlyphs; car: true; visible: face.car; active: face.car; room: face.height - face.dockTop
             anchors { left: parent.left; top: parent.top; topMargin: face.dockTop } }

    Label { // Live's .credit: who drew her picture, at its bottom left
        objectName: "credit"
        visible: face.car && base.status === Image.Ready && !face.standInDir
        anchors { left: parent.left; leftMargin: 10; bottom: parent.bottom; bottomMargin: 6 }
        text: "Claudia by anabology · AI-generated"
        color: Qt.rgba(1, 1, 1, 0.55)
        font.pixelSize: 10 * face.s; font.letterSpacing: 0.2
    }
    Component { id: guestC; GuestCard { guest: face.openGuest } }
    Component { id: stageC; StageCard { stage: face.screen.stage } }

    // the acts of her face's own buttons, as a card's are (EButton: ctx.act), and their names
    function buttonName(text, what) { return "nina.button." + text; }
    function nameOf(name) { return "nina." + name; }
    function act(a) { if (a.path === "type") send(); }
    function send() {
        const t = say.text.trim();
        if (!t) return;
        Presenter.act("type", t, function (err) { if (!err) say.text = ""; });
    }
}
