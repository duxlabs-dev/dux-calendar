import QtQuick
import qs.Common
import qs.DCommon.Widgets

StyledText {
    id: label

    required property int hiddenCount

    signal activated

    visible: hiddenCount > 0
    text: I18n.tr("+%1 more", "overflow label in month grid day cell and week view all-day strip, %1 is the number of hidden events").arg(hiddenCount)
    font.pixelSize: 10
    color: Theme.surfaceVariantText
    width: parent?.width ?? 0

    MouseArea {
        anchors.fill: parent
        cursorShape: Qt.PointingHandCursor
        onClicked: mouse => {
            mouse.accepted = true;
            label.activated();
        }
    }
}
