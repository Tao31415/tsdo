'use strict';

// Pure input and selection rules shared by the page and offline tests.
const TodoInput = (() => {
  function trim(text) {
    // Go's Unicode whitespace set is entirely in the BMP. Avoid a repeated
    // suffix search on long, internal runs of spaces.
    let start = 0, end = text.length;
    const space = /\p{White_Space}/u;
    while (start < end && space.test(text[start])) start++;
    while (end > start && space.test(text[end - 1])) end--;
    return text.slice(start, end);
  }
  const decode = bytes => new TextDecoder('utf-8', { fatal: true, ignoreBOM: true }).decode(bytes);
  const quote = text => JSON.stringify(text).replace(/[\p{Cf}\p{Zl}\p{Zp}\p{Zs}\u007f-\u009f]/gu,
    ch => ch === ' ' ? ch : '\\u' + ch.codePointAt(0).toString(16).padStart(4, '0'));
  const preview = (text, normalize) => {
    const value = normalize ? trim(text) : text;
    return quote(text) + (value === text ? '' : ' → ' + quote(value));
  };
  const inboxes = lists => lists.filter(l => /^inbox$/iu.test(l.fields.name));
  const sameList = (a, b) => !!a && !!b && a.id === b.id &&
    !!a.entity_version && a.entity_version === b.entity_version;
  const bind = list => ({ list_id: list.id, list_version: list.entity_version });
  function initialList(lists, saved) {
    if (saved && lists.some(l => l.id === saved)) return saved;
    const matches = inboxes(lists);
    if (matches.length) return matches.length === 1 && matches[0].fields.name === 'Inbox' ? matches[0].id : null;
    return lists.length === 1 ? lists[0].id : null;
  }
  function addTarget(view) {
    const list = view.lists.find(l => l.id === view.current);
    if (list) return { list, replica: view.replica, implicit: view.implicitInbox };
    if (!view.unassigned && view.lists.length === 0 && view.replica) return { inbox: true, replica: view.replica };
    return { missing: true };
  }
  function validAdd(target, view) {
    if (!target || target.missing || !target.replica || target.replica !== view.replica || view.unassigned) return false;
    if (target.inbox) return !view.current && inboxes(view.lists).length === 0;
    if (target.implicit && initialList(view.lists) !== target.list.id) return false;
    return sameList(target.list, view.lists.find(l => l.id === view.current));
  }
  function sameTodo(a, b) {
    return !!a && !!b && !b.incomplete && a.id === b.id && !!a.entity_version &&
      a.entity_version === b.entity_version && a.assignment === b.assignment &&
      a.list_version === b.list_version && a.fields.list_id === b.fields.list_id;
  }
  function visible(view) {
    const query = view.query;
    return view.todos.filter(t => {
      if (view.unassigned ? t.assignment === 'active' || t.incomplete :
          !view.current || t.fields.list_id !== view.current) return false;
      if (view.filter === 'open' && t.fields.done || view.filter === 'done' && !t.fields.done) return false;
      return !query || [t.fields.title, t.fields.notes].some(v => (v || '').toLowerCase().includes(query));
    });
  }
  function editFields(todo, title, notes, list) {
    const fields = {};
    if (title !== todo.fields.title && trim(title) !== todo.fields.title) fields.title = trim(title);
    if (notes !== (todo.fields.notes || '')) fields.notes = notes;
    if (list && list.id !== todo.fields.list_id) Object.assign(fields, bind(list));
    if (!Object.keys(fields).length) return null;
    return { ...fields, entity_version: todo.entity_version, assignment: todo.assignment };
  }
  function validUndo(item, view, prefix) {
    return item.instance === prefix && !!prefix && !!item.replica && item.replica === view.replica &&
      !!item.submission_id && !!item.delete_operation && !!item.entity_version && !!item.list_version && !!item.undo;
  }
  return { trim, decode, preview, sameList, sameTodo, initialList, addTarget, validAdd,
    visible, editFields, validUndo, bind };
})();
if (typeof module !== 'undefined') module.exports = TodoInput;
