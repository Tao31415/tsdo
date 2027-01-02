'use strict';

const { test } = require('node:test');
const assert = require('node:assert/strict');
const input = require('./input.js');

const list = (id, name = 'Inbox', version = id) => ({ id, fields: { name }, entity_version: version });
const a = list('a'), b = list('b');
const item = { id: 't', entity_version: 'original', list_version: 'a', assignment: 'active',
  fields: { title: 'one', notes: 'two', list_id: 'a' } };
const view = { lists: [a], current: 'a', todos: [item], replica: 'r', filter: 'all' };

test('strict UTF-8, Go whitespace, literal escapes, and file preview', () => {
  for (const raw of ['\ufeffA\r\nZ\n', '<>&\u0000\u2028\u2029', '\r\n', '\n', '\r', '\u0085a\u0085', '']) {
    assert.equal(input.decode(Buffer.from(raw)), raw);
    assert.equal(JSON.parse(input.preview(raw, false)), raw);
  }
  assert.throws(() => input.decode(Uint8Array.of(0xff)), TypeError);
  assert.equal(input.trim('\u0085\ufeffX \r\n'), '\ufeffX');
  assert.match(input.preview('\ufeffabc\r\n', true), /\\ufeffabc\\r\\n.*→/);
  assert.notEqual(input.preview('\\n'), input.preview('\n'));
});

test('implicit Inbox, ambiguous choices and original list versions', () => {
  assert.equal(input.initialList([a, b]), null);
  assert.equal(input.initialList([list('i', 'inbox')]), null);
  assert.equal(input.initialList([a, b], 'b'), 'b');
  const target = input.addTarget(view);
  assert.ok(input.validAdd(target, { ...view, lists: [b, a] }));
  for (const changes of [{ lists: [b] }, { lists: [list('a', 'Inbox', 'new')] }, { replica: 'another' }, { unassigned: true }]) {
    assert.equal(input.validAdd(target, { ...view, ...changes }), false);
  }
  const empty = { ...view, current: null, lists: [] };
  const implicit = input.addTarget(empty);
  assert.ok(input.validAdd(implicit, empty));
  assert.equal(input.validAdd(implicit, { ...empty, lists: [b] }), false);
  assert.equal(input.validAdd(input.addTarget({ ...empty, unassigned: true }), empty), false);
});

test('unassigned filtering is independent of the number and names of lists', () => {
  for (const assignment of ['deleted', 'missing', 'empty']) {
    const orphan = { ...item, assignment, list_version: undefined };
    for (const lists of [[], [b]]) {
      const v = { ...view, unassigned: true, current: null, lists, todos: [orphan, { ...orphan, incomplete: true }] };
      assert.deepEqual(input.visible({ ...v, query: 'two' }), [orphan]);
      assert.deepEqual(input.visible({ ...v, query: 'absent' }), []);
      assert.deepEqual(input.visible({ ...v, filter: 'done' }), []);
    }
  }
});

test('unchanged edits do not submit, move uses the original assignment and destination', () => {
  assert.equal(input.editFields(item, ' one ', 'two', a), null);
  const legacy = { ...item, fields: { title: ' \r\nold ' } };
  assert.equal(input.editFields(legacy, legacy.fields.title, ''), null);
  assert.deepEqual(input.editFields(item, 'one', '', b), { notes: '', list_id: 'b', list_version: 'b',
    assignment: 'active', entity_version: 'original' });
  for (const changes of [{ entity_version: 'late' }, { id: 'other' }, { assignment: 'deleted' }, { list_version: 'new' }]) {
    assert.equal(input.sameTodo(item, { ...item, ...changes }), false);
  }
});

test('undo needs the original service, replica and all deletion evidence', () => {
  const saved = { instance: 's', replica: 'r', submission_id: 'id', entity_version: 'v',
    delete_operation: 'op', list_version: 'list', undo: 'proof' };
  assert.ok(input.validUndo(saved, view, 's'));
  for (const key of Object.keys(saved)) assert.equal(input.validUndo({ ...saved, [key]: '' }, view, 's'), false);
  assert.equal(input.validUndo(saved, view, 'another'), false);
  assert.equal(input.validUndo(saved, { ...view, replica: 'another' }, 's'), false);
});

test('default Inbox needs a unique match, explicit full ID does not', () => {
  const target = input.addTarget({ ...view, implicitInbox: true });
  assert.ok(input.validAdd(target, view));
  assert.equal(input.validAdd(target, { ...view, lists: [b, a] }), false);
  assert.ok(input.validAdd(input.addTarget(view), { ...view, lists: [b, a] }));
  assert.equal(input.validAdd({ ...target, missing: true }, view), false);
  const spaces = ' '.repeat(200000);
  assert.equal(input.trim('x' + spaces + 'y'), 'x' + spaces + 'y');
});
