// StageCard: her stage open (videos, photos, the weather's): web-only, so "on your phone" here; ↘ to its glyph, × none
import QtQuick

CardFrame {
    id: sc
    required property var stage
    objectName: "stage-card"
    scene: stage.what === "photos" ? "explain" : "music"
    icon: stage.what === "photos" ? "mdi:image-multiple" : "mdi:youtube"
    title: stage.what === "photos" ? "Photos" : stage.what === "videos" ? "Videos" : (stage.what || "")
    controls: [
        HeadButton { objectName: "stage-dock"; glyph: "↘"; onClicked: Presenter.screen.stageDock() },
        HeadButton { objectName: "stage-close"; glyph: "×"; onClicked: Presenter.screen.stageClose() }
    ]
    OnYourPhone { what: sc.title; width: parent ? parent.width : 0 }
}
