pragma Singleton

import QtQuick
import qs.Common
import qs.DCommon.Settings as DSettings

DSettings.SettingsTokens {
    readonly property real compactBreakpoint: 700
    // Centers the page title on the sidebar search field
    readonly property real pageHeaderHeight: Theme.fieldHeightLarge + paneMargin * 2
    readonly property real panePadding: Theme.spacingXL
    // On light surfaces the rows are the white cards, so the pane stays at the host tone, the sidebar recesses under it and controls step down to chips
    readonly property color sidebarColor: Theme.lightSurfaces ? Theme.foregroundColor(Theme.hostRecessSurface, true) : "transparent"
    readonly property color paneColor: Theme.lightSurfaces ? "transparent" : Theme.floatingWindowPaneSurface
    readonly property int transitionDuration: Theme.expressiveDurations.expressiveFastSpatial
}
