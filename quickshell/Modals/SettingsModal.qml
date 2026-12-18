import QtQuick
import Quickshell
import qs.Common
import qs.Widgets
import qs.DCommon.Widgets
import "../DCommon/Common/WindowFit.js" as WindowFit

FloatingWindow {
    id: settingsModal

    property alias currentTabIndex: view.currentTabIndex
    readonly property bool isCompactMode: view.isCompactMode
    // Narrow windows keep the full header for the menu button.
    readonly property string windowLayout: isCompactMode ? "integrated" : SettingsData.effectiveWindowLayout

    signal closeRequested
    signal addAccountRequested

    onClosed: closeRequested()

    title: I18n.tr("Calendar Settings", "settings window title")
    minimumSize: WindowFit.minimumSize(settingsModal, 520, 420)
    implicitWidth: Math.max(minimumSize.width, Theme.modalWidth(parentWindow, screen, 880))
    implicitHeight: Math.max(minimumSize.height, Theme.modalHeight(parentWindow, screen, 720))
    color: Theme.windowSurface
    surfaceFormat.opaque: false
    visible: true

    WindowBlur {
        targetWindow: settingsModal
        blurEnabled: Theme.translucentWindows
        blurWidth: settingsModal.width
        blurHeight: settingsModal.height
    }

    FocusScope {
        anchors.fill: parent
        focus: true

        LayoutMirroring.enabled: I18n.isRtl
        LayoutMirroring.childrenInherit: true

        Keys.onPressed: event => {
            switch (event.key) {
            case Qt.Key_Escape:
                break;
            case Qt.Key_Q:
                if (event.modifiers !== Qt.ControlModifier)
                    return;
                break;
            default:
                return;
            }
            settingsModal.closeRequested();
        }

        SettingsView {
            id: view
            anchors.fill: parent
            anchors.topMargin: settingsModal.isCompactMode ? header.height : handleLoader.height
            focus: true
            hostWindow: settingsModal
            windowButtonsReserve: header.ownsPageHeader ? header.buttonsReserve : 0
            windowDragControls: header.ownsPageHeader || settingsModal.windowLayout !== "integrated" ? windowControls : null
            onCloseRequested: settingsModal.closeRequested()
            onAddAccountRequested: settingsModal.addAccountRequested()
        }

        DWindowDragArea {
            anchors.left: parent.left
            anchors.right: parent.right
            height: handleLoader.height
            controls: windowControls
        }

        DWindowHeader {
            id: header

            readonly property bool integrated: !settingsModal.isCompactMode
            readonly property bool ownsPageHeader: integrated && settingsModal.windowLayout === "integrated" && !compositorDecorated

            anchors.right: parent.right
            buttonsOnly: integrated
            width: integrated ? buttonsReserve : parent.width
            height: integrated ? view.headerHeight : implicitHeight
            visible: !integrated || ownsPageHeader
            controls: windowControls
            title: I18n.tr("Settings", "settings window header title")
            onCloseRequested: settingsModal.closeRequested()

            DActionButton {
                visible: settingsModal.isCompactMode
                iconName: "menu"
                buttonSize: Theme.buttonHeightXS
                iconSize: Theme.iconSizeSmall
                Accessible.name: I18n.tr("Menu", "settings header button that shows the section list on narrow windows")
                onClicked: view.menuVisible = !view.menuVisible
            }
        }
    }

    FloatingWindowControls {
        id: windowControls
        targetWindow: settingsModal
    }

    // After the resize edges, so the top edge under the grip moves the window instead.
    Loader {
        id: handleLoader
        anchors.top: parent.top
        anchors.horizontalCenter: parent.horizontalCenter
        active: settingsModal.windowLayout === "handle"
        height: active ? implicitHeight : 0
        sourceComponent: DWindowHandle {
            controls: windowControls
            onCloseRequested: settingsModal.closeRequested()
        }
    }

    Toast {
        anchors.fill: parent
        z: 102
    }
}
