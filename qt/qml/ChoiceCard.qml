// ChoiceCard: one of her cards that asks, in her conversation (s-6cc9d47a steps/question-card.md), ported element by
// element from Live's (nina-kiosk ha-ui/www/nina/nina-choice.js cardHTML and CHOICE_CSS): the question, the options as
// full-width outlined boxes in the card's order (48 px targets), the detail on a second line, never an id; past four
// options "Show N more"; a card of several ticks, then its Done; the option that closes it with none chosen; closed,
// its state in words under it. Drawn from the view alone: no option is known here beforehand. A press goes to the
// presenter (Live's tapOf), which sends it to her panel; the option pressed is faint until her next view of the card.
import QtQuick
import QtQuick.Controls.Basic

Rectangle {
    id: card
    required property var view     // core.CardView, as her event "card" carries it
    property bool more: false      // its options past the first four shown
    property string busy: ""       // the option pressed, its answer still to come
    property string closedText: "" // the closed state in words (Presenter.closedWords)
    property real s: 1
    property real fontSize: 16
    objectName: "card:" + (view.card || "")

    readonly property bool open: view.state === "open"
    readonly property var opts: view.options || []
    readonly property int shownCount: more || opts.length <= 4 ? opts.length : 4
    readonly property var chosen: view.state !== "answered" ? []
        : (view.multiple && view.chosen === "done" ? (view.chosen_set || []) : [view.chosen])

    // Live's .b.card: the whole width, padding 8 12, corners 20, rgba(20,16,14,.72), white
    width: parent ? parent.width : 300
    implicitHeight: body.implicitHeight + 16 * s
    height: implicitHeight
    radius: 20 * s
    color: Qt.rgba(20 / 255, 16 / 255, 14 / 255, 0.72)

    Column {
        id: body
        x: 12 * card.s; y: 8 * card.s
        width: card.width - 24 * card.s
        spacing: 6 * card.s

        Label { // .q: the question, 600, 2 0 8
            objectName: "question"
            width: parent.width
            topPadding: 2 * card.s; bottomPadding: 2 * card.s
            text: card.view.question || ""
            font.pixelSize: card.fontSize
            font.weight: Font.DemiBold
            color: "white"
            wrapMode: Text.Wrap
        }
        Repeater {
            model: card.opts.slice(0, card.shownCount)
            delegate: Option {
                required property var modelData
                optId: modelData.id
                label: modelData.label || ""
                detail: modelData.detail || ""
                on: card.view.multiple ? (card.open ? !!modelData.ticked : card.chosen.indexOf(modelData.id) >= 0)
                                       : card.chosen.indexOf(modelData.id) >= 0
                act: card.view.multiple ? "tick" : "answer"
                boxed: !!card.view.multiple && card.open
            }
        }
        Option { // .more
            visible: card.shownCount < card.opts.length
            optId: ""; act: "more"; centred: true; faint: true
            label: "Show " + (card.opts.length - card.shownCount) + " more"
            objectName: "more"
            enabled: true
        }
        Option { // .opt.done: a card of several, once something is ticked
            visible: card.open && !!card.view.multiple
            optId: "done"; act: "done"; centred: true; strong: true
            label: card.view.done || "Done"
            enabled: card.opts.some(o => o.ticked)
        }
        Option { // .opt.none: closes it with none chosen
            visible: card.open && !!card.view.none
            optId: "none"; act: "answer"; centred: true; faint: true
            label: card.view.none || ""
        }
        Label { // .state: the closed card's state in words
            objectName: "state"
            visible: !card.open
            width: parent.width
            topPadding: 4 * card.s
            text: card.closedText
            font.pixelSize: card.fontSize * 0.88
            opacity: 0.8
            color: "white"
            wrapMode: Text.Wrap
        }
    }

    // Option: Live's button.opt: min 48 px, padding 8 12, border 1.5 rgba(255,255,255,.55), corners 12; on: #d97757
    // and rgba(217,119,87,.28), its mark (open: a tick; closed: "✓ Chosen"); closed: disabled at .55 (.9 when on)
    component Option: Rectangle {
        id: o
        property string optId
        property string act
        property string label
        property string detail: ""
        property bool on: false
        property bool boxed: false
        property bool centred: false
        property bool faint: false
        property bool strong: false
        objectName: act === "more" ? "more" : "opt:" + optId
        enabled: card.open
        readonly property bool busy: card.busy !== "" && card.busy === (optId || act)
        width: body.width
        height: Math.max(48 * card.s, row.implicitHeight + 16 * card.s)
        radius: 12 * card.s
        color: strong ? Qt.rgba(217 / 255, 119 / 255, 87 / 255, 0.5) : on ? Qt.rgba(217 / 255, 119 / 255, 87 / 255, 0.28) : "transparent"
        border.width: 1.5 * card.s
        border.color: on || strong ? "#d97757" : Qt.rgba(1, 1, 1, 0.55)
        opacity: busy ? 0.6 : !enabled ? (on ? 0.9 : 0.55) : faint ? 0.85 : 1
        Accessible.role: card.view.multiple && act === "tick" ? Accessible.CheckBox : Accessible.Button
        Accessible.name: label
        Accessible.checked: on

        Column {
            id: row
            x: 12 * card.s
            width: parent.width - 24 * card.s
            anchors.verticalCenter: parent.verticalCenter
            spacing: 2 * card.s
            Row {
                spacing: 8 * card.s
                anchors.horizontalCenter: o.centred ? parent.horizontalCenter : undefined
                Rectangle { // .box: a card of several, open, not ticked
                    visible: o.boxed && !o.on
                    width: 18 * card.s; height: width; radius: 4 * card.s
                    anchors.verticalCenter: parent.verticalCenter
                    color: "transparent"; border.width: 2 * card.s; border.color: Qt.rgba(1, 1, 1, 0.7)
                }
                Label { // .mark
                    objectName: "mark"
                    visible: o.on
                    text: card.open ? "\u2713" : "\u2713 Chosen"
                    font.pixelSize: card.fontSize
                    font.bold: true
                    color: "#f0a585"
                }
                Label {
                    objectName: "label"
                    width: Math.min(implicitWidth, row.width - (o.on || o.boxed ? 70 * card.s : 0))
                    text: o.label
                    font.pixelSize: card.fontSize
                    font.weight: o.strong ? Font.DemiBold : Font.Normal
                    color: "white"
                    wrapMode: Text.Wrap
                }
            }
            Label { // .d: a second line
                objectName: "detail"
                visible: o.detail !== ""
                width: parent.width
                text: o.detail
                font.pixelSize: card.fontSize * 0.85
                opacity: 0.75
                color: "white"
                wrapMode: Text.WrapAnywhere
            }
        }
        MouseArea {
            anchors.fill: parent
            enabled: o.enabled && !o.busy
            onClicked: Presenter.pressCard(card.view.card, card.view.generation, o.act, o.optId)
        }
    }
}
