import QtQuick
import qs.Common
import qs.Widgets
import qs.DCommon.Widgets

// Sidebar and pages, hosted by SettingsModal or inline in CalendarWindow.
FocusScope {
    id: root

    property int currentTabIndex: 0
    property var hostWindow: null
    property real windowButtonsReserve: 0
    property FloatingWindowControls windowDragControls: null
    property bool embedded: false
    property bool menuVisible: false
    readonly property bool isCompactMode: width < SettingsMetrics.compactBreakpoint
    readonly property real headerHeight: content.headerHeight

    signal closeRequested
    signal addAccountRequested

    onIsCompactModeChanged: menuVisible = false

    Keys.onPressed: event => {
        if (event.key === Qt.Key_Escape) {
            if (!sidebar.clearHighlight())
                root.closeRequested();
            event.accepted = true;
            return;
        }
        if (contentScope.activeFocus || !sidebar.visible) {
            event.accepted = false;
            return;
        }
        switch (event.key) {
        case Qt.Key_Down:
        case Qt.Key_J:
            sidebar.moveHighlight(1);
            break;
        case Qt.Key_Up:
        case Qt.Key_K:
            sidebar.moveHighlight(-1);
            break;
        case Qt.Key_Return:
        case Qt.Key_Enter:
            if (!sidebar.selectHighlighted()) {
                event.accepted = false;
                return;
            }
            break;
        default:
            event.accepted = false;
            return;
        }
        event.accepted = true;
    }

    Item {
        anchors.fill: parent
        clip: true

        Rectangle {
            anchors.fill: sidebar
            color: SettingsMetrics.sidebarColor
            visible: sidebar.visible && color.a > 0
        }

        SettingsSidebar {
            id: sidebar
            anchors.left: parent.left
            anchors.top: parent.top
            anchors.bottom: parent.bottom
            width: root.isCompactMode ? parent.width : implicitWidth
            visible: root.isCompactMode ? root.menuVisible : true
            currentIndex: root.currentTabIndex
            onTabSelected: index => {
                root.currentTabIndex = index;
                if (root.isCompactMode)
                    root.menuVisible = false;
            }
        }

        FocusScope {
            id: contentScope

            anchors.left: root.isCompactMode ? (root.menuVisible ? sidebar.right : parent.left) : sidebar.right
            anchors.right: parent.right
            anchors.top: parent.top
            anchors.bottom: parent.bottom

            Rectangle {
                anchors.fill: parent
                color: SettingsMetrics.paneColor

                Rectangle {
                    anchors.left: parent.left
                    width: Theme.layerOutlineWidth
                    height: parent.height
                    color: Theme.outlineMedium
                    visible: width > 0 && !root.isCompactMode
                }
            }

            SettingsContent {
                id: content
                anchors.fill: parent
                anchors.leftMargin: SettingsMetrics.panePadding
                anchors.rightMargin: SettingsMetrics.panePadding
                currentIndex: root.currentTabIndex
                hostWindow: root.hostWindow
                windowButtonsReserve: root.windowButtonsReserve
                windowDragControls: root.windowDragControls
                backButtonVisible: root.embedded
                menuButtonVisible: root.embedded && root.isCompactMode
                onBackRequested: root.closeRequested()
                onMenuRequested: root.menuVisible = !root.menuVisible
                onAddAccountRequested: root.addAccountRequested()
            }
        }
    }
}
