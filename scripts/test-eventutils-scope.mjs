// Run with: node scripts/test-eventutils-scope.mjs
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { runInNewContext } from 'node:vm';

// Run the real QML helper without a desktop session. Drop the QML-only pragma first.
const source = readFileSync(new URL('../quickshell/Common/EventUtils.js', import.meta.url), 'utf8')
    .replace(/^\.pragma library\s*$/m, '');
const context = {};
runInNewContext(source, context);

assert.equal(typeof context.supportsOccurrenceEdit, 'function', 'missing supportsOccurrenceEdit');
assert.equal(typeof context.moveFields, 'function', 'missing moveFields');

for (const kind of ['local', 'caldav'])
    assert.equal(context.supportsOccurrenceEdit(kind), true, kind);
for (const kind of ['google', 'microsoft', 'evolution', 'ical', ''])
    assert.equal(context.supportsOccurrenceEdit(kind), false, kind);

assert.equal(context.needsEditScope(false, true, 'local'), true, 'local series asks for scope');
assert.equal(context.needsEditScope(false, true, 'google'), false, 'google series skips the prompt');
assert.equal(context.needsEditScope(true, true, 'local'), false, 'create mode never prompts');
assert.equal(context.needsEditScope(false, false, 'local'), false, 'non-series never prompts');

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

for (const kind of ['google', 'microsoft', 'evolution']) {
    let fields = context.moveFields(master, 1, 0, kind);
    assert.equal('scope' in fields, false, kind + ' master must not send scope');
    assert.equal(fields.occurrenceStart, '2026-06-01T09:00:00.000Z', kind + ' master keeps the occurrence anchor');

    fields = context.moveFields(exception, 1, 0, kind);
    assert.equal('scope' in fields, false, kind + ' exception must not send scope');
    assert.equal(fields.occurrenceStart, '2026-06-08T09:00:00.000Z', kind + ' exception keeps the occurrence anchor');
}

let fields = context.moveFields(master, 1, 0, 'local');
assert.equal(fields.scope, 'series', 'local master is a series edit');
assert.equal(fields.occurrenceStart, '2026-06-01T09:00:00.000Z');

fields = context.moveFields(exception, 1, 0, 'caldav');
assert.equal(fields.scope, 'occurrence', 'caldav exception is an occurrence edit');
assert.equal(fields.occurrenceStart, '2026-06-08T09:00:00.000Z', 'occurrenceStart uses originalStart');
