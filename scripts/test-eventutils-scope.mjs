// Run with: node scripts/test-eventutils-scope.mjs
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { runInNewContext } from 'node:vm';

// Run the real QML helper without a desktop session. Drop the QML-only pragma first.
const source = readFileSync(new URL('../quickshell/Common/EventUtils.js', import.meta.url), 'utf8')
    .replace(/^\.pragma library\s*$/m, '');
const context = {};
runInNewContext(source, context);

assert.equal(typeof context.moveFields, 'function', 'missing moveFields');

assert.equal(context.needsEditScope(false, true, true), true, 'supported series asks for scope');
assert.equal(context.needsEditScope(false, true, false), false, 'unsupported series skips the prompt');
assert.equal(context.needsEditScope(true, true, true), false, 'create mode never prompts');
assert.equal(context.needsEditScope(false, false, true), false, 'non-series never prompts');

// Go publishes the capability on each calendar; the shell reads that field.
const serviceSource = readFileSync(new URL('../quickshell/Services/DankCalService.qml', import.meta.url), 'utf8');
const helper = serviceSource.match(/ {4}function calendarSupportsOccurrenceEdit\([^]*?\n {4}}/);
assert.ok(helper, 'missing calendarSupportsOccurrenceEdit');
const calendarsById = {
    supported: { supportsOccurrenceEdit: true },
    unsupported: { supportsOccurrenceEdit: false }
};
const service = { calendarById: id => calendarsById[id] || null };
runInNewContext(helper[0], service);
assert.equal(service.calendarSupportsOccurrenceEdit('supported'), true, 'reads the flag from the calendar');
assert.equal(service.calendarSupportsOccurrenceEdit('unsupported'), false, 'false flag stays false');
assert.equal(service.calendarSupportsOccurrenceEdit('missing'), false, 'unknown calendar is false');

const goSource = readFileSync(new URL('../core/internal/ipc/handlers.go', import.meta.url), 'utf8');
assert.ok(goSource.includes('"supportsOccurrenceEdit"'), 'Go must publish supportsOccurrenceEdit');
assert.ok(helper[0].includes('.supportsOccurrenceEdit'), 'shell must read supportsOccurrenceEdit');

const master = {
    start: '2026-06-01T09:00:00Z',
    end: '2026-06-01T10:00:00Z',
    allDay: false,
    recurrence: ['FREQ=WEEKLY']
};
const exception = {
    start: '2026-06-08T11:00:00Z',
    end: '2026-06-08T12:00:00Z',
    allDay: false,
    recurringId: 'weekly',
    originalStart: '2026-06-08T09:00:00Z'
};

for (const supported of [false, true]) {
    const masterFields = context.moveFields(master, 1, 0, supported);
    const exceptionFields = context.moveFields(exception, 1, 0, supported);
    assert.equal(masterFields.occurrenceStart, '2026-06-01T09:00:00.000Z', 'master keeps the occurrence anchor');
    assert.equal(exceptionFields.occurrenceStart, '2026-06-08T09:00:00.000Z', 'occurrenceStart uses originalStart');
    if (supported) {
        assert.equal(masterFields.scope, 'series', 'supported master is a series edit');
        assert.equal(exceptionFields.scope, 'occurrence', 'supported exception is an occurrence edit');
    } else {
        assert.equal('scope' in masterFields, false, 'unsupported master must not send scope');
        assert.equal('scope' in exceptionFields, false, 'unsupported exception must not send scope');
    }
}
