import QtQuick
import qs.Common
import qs.DCommon.Settings as DSettings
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

    function focusStart() {
        if (isCompactMode) {
            forceActiveFocus();
            return;
        }
        sidebar.focusSearch();
    }

    function showPage(page) {
        currentTabIndex = page;
        if (!isCompactMode)
            return;
        menuVisible = false;
        contentScope.forceActiveFocus();
    }

    onIsCompactModeChanged: {
        menuVisible = false;
        if (!isCompactMode && !contentScope.activeFocus)
            sidebar.focusSearch();
    }
    onMenuVisibleChanged: {
        if (menuVisible)
            sidebar.focusSearch();
    }

    Keys.onEscapePressed: {
        if (!sidebar.clearSearch())
            closeRequested();
    }

    Item {
        anchors.fill: parent
        clip: true

        Rectangle {
            anchors.fill: sidebar
            color: SettingsMetrics.sidebarColor
            visible: sidebar.visible && color.a > 0
        }

        DSettings.SettingsSidebar {
            id: sidebar
            anchors.left: parent.left
            anchors.top: parent.top
            anchors.bottom: parent.bottom
            width: root.isCompactMode ? parent.width : implicitWidth
            visible: root.isCompactMode ? root.menuVisible : true
            vimKeys: true
            groups: content.groups
            currentPage: root.currentTabIndex
            results: content.results
            onPageRequested: page => root.showPage(page)
            onResultRequested: (result, keyboard) => {
                root.showPage(result.page);
                content.showResult(result, keyboard);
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
                searchQuery: sidebar.query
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
