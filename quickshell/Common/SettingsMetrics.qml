pragma Singleton

import QtQuick
import qs.Common
import qs.DCommon.Settings as DSettings

DSettings.SettingsTokens {
    readonly property real sidebarWidth: 260
    readonly property real compactBreakpoint: 640
    // Centers the page title on the first sidebar row
    readonly property real pageHeaderHeight: navItemMinHeight + paneMargin * 2
    readonly property real paneMargin: Theme.windowInset
    readonly property real panePadding: Theme.spacingXL
    readonly property real navIconSize: Theme.avatarSize
    readonly property real navItemMinHeight: Theme.listItemHeight
    readonly property real sidebarGroupGap: Theme.spacingS
    // On light surfaces the rows are the white cards, so the pane stays at the host tone, the sidebar recesses under it and controls step down to chips
    readonly property color sidebarColor: Theme.lightSurfaces ? Theme.foregroundColor(Theme.hostRecessSurface, true) : "transparent"
    readonly property color paneColor: Theme.lightSurfaces ? "transparent" : Theme.floatingWindowPaneSurface
    readonly property color sidebarRowColor: rowColor
    readonly property color selectedRowColor: Theme.selectedContainer
    readonly property int transitionDuration: Theme.expressiveDurations.expressiveFastSpatial
}
