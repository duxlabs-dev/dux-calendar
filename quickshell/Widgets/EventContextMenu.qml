import QtQuick
import qs.Common
import qs.Services
import qs.DCommon.Widgets
import "../Common/EventUtils.js" as EventUtils

DMenu {
    id: root

    property var controller: null
    property var actionEvent: null
    property date targetDay: new Date()
    property date selectedDay: new Date()

    readonly property bool eventMode: actionEvent !== null
    readonly property int selectionCount: controller ? controller.count : 0
    readonly property bool busy: controller ? controller.busy : false
    readonly property int clipboardCount: controller ? controller.clipboardCount : 0
    readonly property bool writable: eventMode && controller !== null && controller.allWritable(actionEvent)
    readonly property int dayEventCount: eventMode ? 0 : DankCalService.eventsForDay(targetDay).length

    readonly property string headerTitle: {
        if (!eventMode)
            return SettingsData.formatDate(targetDay, "dddd, MMMM d");
        if (selectionCount === 1)
            return actionEvent.title;
        return I18n.tr("%1 events selected", "event context menu selection summary; %1 is event count").arg(selectionCount);
    }
    readonly property string headerSubtitle: {
        if (!eventMode)
            return I18n.tr("Day actions", "subtitle for a calendar day context menu");
        if (selectionCount === 1)
            return eventSubtitle(actionEvent);
        return I18n.tr("Actions apply to the whole selection", "event context menu multi-selection hint");
    }

    signal openRequested(var event)
    signal createRequested(date day)
    signal deleteRequested(var event)
    signal moveRequested(var event, date day)

    function showForEvent(event, anchorItem, x, y) {
        actionEvent = event;
        targetDay = new Date(event.start);
        controller.ensureSelected(event);
        parent = anchorItem;
        openAt(x, y);
    }

    function showForDay(day, anchorItem, x, y) {
        actionEvent = null;
        targetDay = new Date(day);
        parent = anchorItem;
        openAt(x, y);
    }

    function pick(action) {
        close();
        action();
    }

    function eventSubtitle(event) {
        const when = event.allDay ? I18n.tr("All day", "all-day marker in event context menu") : SettingsData.formatTime(event.start) + " – " + SettingsData.formatTime(event.end);
        return event.calendar ? when + " · " + event.calendar : when;
    }

    function pasteLabel(includeHere) {
        const count = clipboardCount;
        if (controller && controller.clipboardIsCut)
            return count === 1 ? I18n.tr("Move 1 event here", "calendar context menu cut-paste action for one event") : I18n.tr("Move %1 events here", "calendar context menu cut-paste action; %1 is event count").arg(count);
        if (includeHere)
            return count === 1 ? I18n.tr("Paste 1 event here", "event context menu paste action for one event") : I18n.tr("Paste %1 events here", "event context menu paste action; %1 is event count").arg(count);
        return count === 1 ? I18n.tr("Paste 1 event", "calendar day context menu paste action for one event") : I18n.tr("Paste %1 events", "calendar day context menu paste action; %1 is event count").arg(count);
    }

    DMenuItem {
        enabled: false
        text: root.headerTitle
        shortcutText: root.headerSubtitle
    }

    DMenuItem {
        visible: !root.eventMode
        text: I18n.tr("New event", "calendar day context menu action")
        iconName: "add"
        onClicked: root.pick(() => root.createRequested(root.targetDay))
    }

    DMenuItem {
        visible: !root.eventMode
        text: root.pasteLabel(false)
        iconName: "content_paste"
        shortcutText: "Ctrl+V"
        enabled: root.clipboardCount > 0 && !root.busy
        onClicked: root.pick(() => root.controller.paste(root.targetDay))
    }

    DMenuItem {
        visible: !root.eventMode
        text: root.dayEventCount === 1 ? I18n.tr("Select event", "calendar day context menu action for one event") : I18n.tr("Select all %1 events", "calendar day context menu selection action; %1 is event count").arg(root.dayEventCount)
        iconName: "select_all"
        enabled: root.dayEventCount > 0
        onClicked: root.pick(() => root.controller.selectDay(root.targetDay))
    }

    DMenuItem {
        visible: root.eventMode && root.selectionCount === 1
        text: I18n.tr("Open event", "event context menu action")
        iconName: "open_in_new"
        shortcutText: "Enter"
        onClicked: root.pick(() => root.openRequested(root.actionEvent))
    }

    DMenuDivider {
        visible: root.eventMode
    }

    DMenuItem {
        visible: root.eventMode
        text: root.selectionCount === 1 ? I18n.tr("Copy event", "event context menu copy action for one event") : I18n.tr("Copy %1 events", "event context menu copy action; %1 is event count").arg(root.selectionCount)
        iconName: "content_copy"
        shortcutText: "Ctrl+C"
        enabled: !root.busy
        onClicked: root.pick(() => root.controller.copy(root.actionEvent))
    }

    DMenuItem {
        visible: root.eventMode
        text: root.selectionCount === 1 ? I18n.tr("Cut event", "event context menu cut action for one event") : I18n.tr("Cut %1 events", "event context menu cut action; %1 is event count").arg(root.selectionCount)
        iconName: "content_cut"
        shortcutText: "Ctrl+X"
        enabled: root.writable && !root.busy
        onClicked: root.pick(() => root.controller.cut(root.actionEvent))
    }

    DMenuItem {
        visible: root.eventMode
        text: root.selectionCount === 1 ? I18n.tr("Duplicate", "event context menu duplicate action for one event") : I18n.tr("Duplicate %1 events", "event context menu duplicate action; %1 is event count").arg(root.selectionCount)
        iconName: "file_copy"
        shortcutText: "Ctrl+D"
        enabled: !root.busy
        onClicked: root.pick(() => root.controller.duplicate(0, root.actionEvent))
    }

    DMenuItem {
        visible: root.eventMode
        text: root.selectionCount === 1 ? I18n.tr("Repeat tomorrow", "event context menu quick repeat action for one event") : I18n.tr("Repeat %1 events tomorrow", "event context menu quick repeat action; %1 is event count").arg(root.selectionCount)
        iconName: "update"
        enabled: !root.busy
        onClicked: root.pick(() => root.controller.duplicate(1, root.actionEvent))
    }

    DMenuItem {
        visible: root.eventMode
        text: root.selectionCount === 1 ? I18n.tr("Repeat next week", "event context menu quick repeat action for one event") : I18n.tr("Repeat %1 events next week", "event context menu quick repeat action; %1 is event count").arg(root.selectionCount)
        iconName: "event_repeat"
        enabled: !root.busy
        onClicked: root.pick(() => root.controller.duplicate(7, root.actionEvent))
    }

    DMenuItem {
        visible: root.eventMode
        text: I18n.tr("Move to selected day", "event context menu move action")
        iconName: "drive_file_move"
        enabled: root.writable && !root.busy && EventUtils.daysBetween(root.actionEvent.start, root.selectedDay) !== 0
        onClicked: root.pick(() => root.moveRequested(root.actionEvent, root.selectedDay))
    }

    DMenuItem {
        visible: root.eventMode && root.clipboardCount > 0
        text: root.pasteLabel(true)
        iconName: "content_paste"
        shortcutText: "Ctrl+V"
        enabled: !root.busy
        onClicked: root.pick(() => root.controller.paste(root.targetDay))
    }

    DMenuDivider {
        visible: root.eventMode
    }

    DMenuItem {
        visible: root.eventMode
        text: root.selectionCount === 1 ? I18n.tr("Delete event…", "event context menu delete action for one event") : I18n.tr("Delete %1 events…", "event context menu delete action; %1 is event count").arg(root.selectionCount)
        iconName: "delete_outline"
        danger: true
        enabled: root.writable && !root.busy
        onClicked: root.pick(() => root.deleteRequested(root.actionEvent))
    }
}
