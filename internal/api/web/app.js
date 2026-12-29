'use strict';

// ---- Small helpers --------------------------------------------------------
const $ = (sel) => document.querySelector(sel);
const SVG_NS = 'http://www.w3.org/2000/svg';

function icon(id, cls) {
  const svg = document.createElementNS(SVG_NS, 'svg');
  svg.setAttribute('class', 'icon' + (cls ? ' ' + cls : ''));
  svg.setAttribute('aria-hidden', 'true');
  const use = document.createElementNS(SVG_NS, 'use');
  use.setAttribute('href', '#' + id);
  svg.append(use);
  return svg;
}

function safeGet(key) {
  try { return localStorage.getItem(key); } catch (_) { return null; }
}
function safeSet(key, value) {
  try { localStorage.setItem(key, value); } catch (_) { /* storage unavailable */ }
}

const THEME_KEY = 'tsdo.theme';
const CURRENT_KEY = 'tsdo.current';
const state = {
  lists: [], todos: [],
  current: safeGet(CURRENT_KEY) || '',
  info: null, sync: null, nodes: null,
  theme: document.documentElement.dataset.theme || 'dark',
  query: '', filter: 'all',           // all | open | done
  focusId: null, editingId: null,
  visibleIds: [],
  lastDeleted: new Map(),             // todo id -> { item, timer }
};
let loading = false;
let pendingReload = false;
const mediaLight = window.matchMedia('(prefers-color-scheme: light)');
const reduceMotion = window.matchMedia('(prefers-reduced-motion: reduce)');

// Keep this page bound to the instance that served it, even across
// reconnects. Device actions require the same instance prefix.
const localPrefix = location.pathname.match(/^(\/local\/[0-9a-f]{32})\/web\//)?.[1] || '';
let instanceChanged = false;
async function api(path, opts) {
  if (instanceChanged) throw new Error(tr('web.err.replica'));
  const res = await fetch(localPrefix + path, { ...opts, redirect: 'error' });
  if (localPrefix && res.status === 412) {
    instanceChanged = true;
    setConnection('offline', tr('web.err.replica'));
    throw new Error(tr('web.err.replica'));
  }
  if (!res.ok) throw new Error((await res.text()).trim() || res.statusText);
  const ct = res.headers.get('content-type') || '';
  return ct.includes('application/json') ? res.json() : null;
}

const json = (method, body) => ({
  method,
  headers: { 'Content-Type': 'application/json' },
  body: body === undefined ? undefined : JSON.stringify(body),
});

const rttLabel = (p) => {
  if (!p) return '';
  if (p.rtt_us >= 1000 || p.rtt_ms > 0) {
    return (p.rtt_ms || Math.round(p.rtt_us / 1000)) + 'ms';
  }
  if (p.rtt_us > 0) return p.rtt_us + 'µs';
  return '';
};

// ---- i18n -----------------------------------------------------------------
// Locale/timezone are browser-local presentation only: never sent to the
// server or stored in replicated todo data.
const LANG_KEY = 'tsdo.lang';
const I18N = {
  en: {
    'web.title': 'tsdo · Local todos',
    'group.add': 'Add device', 'group.title': 'Device group', 'group.loading': 'Loading…',
    'group.independent': 'Independent · local edits only',
    'group.previous': 'Previous group ended. Use a separate directory to join another group.',
    'group.pairing': 'Pairing and sync are unavailable in this build.',
    'group.create': 'Create group and add a device', 'group.join': 'Join an existing group',
    'group.admin': 'This device · Administrator · {0} member',
    'group.roster': 'Group {0}\nRoster v{1} · Member {2}',
    'group.end': 'End group', 'group.confirm': 'End this group? Your local todos and history will be kept.',
    'group.accept': 'Confirm end', 'group.cancel': 'Cancel', 'group.cancelled': 'Cancelled. Group unchanged.',
    'group.created': 'Group created.', 'group.ended': 'Group ended. Local todos and history kept.',
    'group.changed': 'Group changed. Review the current roster.',
    'group.unavailable': 'Cannot verify group records. Keep this directory and check the records with a compatible version.',
    'group.retry': 'Refresh', 'group.retryHint': 'Check the local service and storage, then refresh.',
    'web.sidebar.lists': 'Lists',
    'web.sidebar.nodes': 'Operation origins',
    'web.list.todo': 'Todo',
    'web.action.sync': 'Sync now (S)', 'web.theme.toggle': 'Toggle theme (G)',
    'web.action.help': 'Keyboard shortcuts (?)', 'web.action.close': 'Close',
    'web.action.add': 'Add', 'web.lang.switch': 'Switch language',
    'web.placeholder.newList': 'New list (L)', 'web.aria.newList': 'New list name',
    'web.placeholder.search': 'Search (/)?', 'web.aria.search': 'Search todos',
    'web.aria.filter': 'Filter todos',
    'web.filter.all': 'All', 'web.filter.open': 'Open', 'web.filter.done': 'Done',
    'web.placeholder.newTodo': 'Add a todo, Enter to save (N)', 'web.aria.newTodo': 'New todo title',
    'web.help.title': 'Keyboard shortcuts',
    'web.help.newTodo': 'New todo', 'web.help.newList': 'New list', 'web.help.search': 'Search',
    'web.help.theme': 'Toggle theme', 'web.help.sync': 'Sync now', 'web.help.move': 'Move up / down',
    'web.help.done': 'Toggle done', 'web.help.edit': 'Edit title', 'web.help.priority': 'Set priority',
    'web.help.delete': 'Delete (undoable)', 'web.help.help': 'This help', 'web.help.cancel': 'Cancel / close',
    'web.theme.light': 'Switch to light theme (G)', 'web.theme.dark': 'Switch to dark theme (G)',
    'web.undo.msg': 'Deleted "{0}"', 'web.undo.button': 'Undo', 'web.undo.aria': 'Undo delete',
    'web.msg.restored': 'Restored', 'web.err.restore': 'Restore failed: {0}',
    'web.conn.offline': 'Disconnected: {0}', 'web.conn.degraded': 'Reconnecting…',
    'web.empty.unnamed': '(unnamed)', 'web.action.deleteList': 'Delete list',
    'web.confirm.deleteList': 'Delete list "{0}"?', 'web.err.deleteList': 'Delete list failed: {0}',
    'web.nodes.empty': '(no sync records yet)', 'web.nodes.self': ' · this device',
    'web.list.untitled': 'Todo', 'web.empty.filtered': 'No matching todos',
    'web.empty.none': 'No todos here yet', 'web.empty.clearHint': 'Try clearing search or changing the filter',
    'web.empty.addHint': 'Press N to add one',
    'web.aria.complete': 'Complete {0}', 'web.aria.uncomplete': 'Mark incomplete {0}',
    'web.err.update': 'Update failed: {0}', 'web.empty.title': '(empty)',
    'web.prio.title': 'Set priority P0 (highest) – P3', 'web.aria.priority': 'Priority',
    'web.err.priority': 'Set priority failed: {0}', 'web.origin.title': 'Last edited by {0}',
    'web.action.delete': 'Delete', 'web.aria.delete': 'Delete {0}',
    'web.err.delete': 'Delete failed: {0}',
    'web.footer.self': 'This device: ', 'web.footer.peers': 'peers: ',
    'web.footer.warnings': 'warnings: ',
    'web.footer.tz': 'Timezone', 'web.nodes.tz': 'Timezone',
    'web.aria.editTitle': 'Edit title', 'web.err.editTitle': 'Edit title failed: {0}',
    'web.msg.synced': 'Sync triggered', 'web.err.sync': 'Sync failed: {0}',
    'web.msg.selectFirst': 'Select a todo first (J / K)',
    'web.err.generic': '{0} failed: {1}',
    'web.err.addTodo': 'Add todo failed: {0}', 'web.err.addList': 'Create list failed: {0}',
    'web.err.replica': 'The local server changed. Check the state directory and reopen tsdo web.',
    'web.label.update': 'Update',
  },
  zh: {
    'web.title': 'tsdo · 本地待办',
    'group.add': '添加设备', 'group.title': '个人设备组', 'group.loading': '加载中…',
    'group.independent': '独立使用 · 仅本地编辑', 'group.previous': '原组已结束。加入其他组请使用独立目录。',
    'group.pairing': '当前版本尚未开放配对和同步。',
    'group.create': '创建组并添加设备', 'group.join': '加入已有组',
    'group.admin': '本机 · 管理设备 · {0} 名成员', 'group.roster': '组 {0}\n名单第 {1} 版 · 成员 {2}',
    'group.end': '结束组', 'group.confirm': '确认结束该组？将保留本地待办和历史。',
    'group.accept': '确认结束', 'group.cancel': '取消', 'group.cancelled': '已取消，组未变更。',
    'group.created': '已创建组。', 'group.ended': '组已结束，已保留本地待办和历史。',
    'group.changed': '组已变更，请核对当前名单。',
    'group.unavailable': '无法核实组状态，请保留目录并用兼容版本检查组记录。',
    'group.retry': '刷新', 'group.retryHint': '请检查本机服务和存储后刷新。',
    'web.sidebar.lists': '列表',
    'web.sidebar.nodes': '操作来源',
    'web.list.todo': 'Todo',
    'web.action.sync': '立即同步 (S)', 'web.theme.toggle': '切换主题 (G)',
    'web.action.help': '快捷键帮助 (?)', 'web.action.close': '关闭',
    'web.action.add': '添加', 'web.lang.switch': '切换语言',
    'web.placeholder.newList': '新建列表 (L)', 'web.aria.newList': '新列表名称',
    'web.placeholder.search': '搜索 (/)…', 'web.aria.search': '搜索待办',
    'web.aria.filter': '筛选待办',
    'web.filter.all': '全部', 'web.filter.open': '未完成', 'web.filter.done': '已完成',
    'web.placeholder.newTodo': '添加待办，回车保存 (N)', 'web.aria.newTodo': '新待办标题',
    'web.help.title': '键盘快捷键',
    'web.help.newTodo': '新建待办', 'web.help.newList': '新建列表', 'web.help.search': '搜索',
    'web.help.theme': '切换主题', 'web.help.sync': '立即同步', 'web.help.move': '上 / 下一条',
    'web.help.done': '完成 / 取消', 'web.help.edit': '编辑标题', 'web.help.priority': '设置优先级',
    'web.help.delete': '删除（可撤销）', 'web.help.help': '本帮助', 'web.help.cancel': '取消 / 关闭',
    'web.theme.light': '切换到浅色主题 (G)', 'web.theme.dark': '切换到深色主题 (G)',
    'web.undo.msg': '已删除「{0}」', 'web.undo.button': '撤销', 'web.undo.aria': '撤销删除',
    'web.msg.restored': '已恢复', 'web.err.restore': '恢复失败：{0}',
    'web.conn.offline': '连接断开：{0}', 'web.conn.degraded': '实时连接重连中…',
    'web.empty.unnamed': '（未命名）', 'web.action.deleteList': '删除列表',
    'web.confirm.deleteList': '删除列表「{0}」？', 'web.err.deleteList': '删除列表失败：{0}',
    'web.nodes.empty': '（暂无同步记录）', 'web.nodes.self': ' · 本机',
    'web.list.untitled': 'Todo', 'web.empty.filtered': '没有匹配的待办',
    'web.empty.none': '这里还没有待办', 'web.empty.clearHint': '试试清除搜索或切换筛选',
    'web.empty.addHint': '按 N 新建一条',
    'web.aria.complete': '完成 {0}', 'web.aria.uncomplete': '取消完成 {0}',
    'web.err.update': '更新失败：{0}', 'web.empty.title': '（空）',
    'web.prio.title': '设置优先级 P0（最高）– P3', 'web.aria.priority': '优先级',
    'web.err.priority': '更新优先级失败：{0}', 'web.origin.title': '最后修改来自 {0}',
    'web.action.delete': '删除', 'web.aria.delete': '删除 {0}',
    'web.err.delete': '删除失败：{0}',
    'web.footer.self': '本机: ', 'web.footer.peers': 'peers: ',
    'web.footer.warnings': 'warnings: ',
    'web.footer.tz': '时区', 'web.nodes.tz': '时区',
    'web.aria.editTitle': '编辑标题', 'web.err.editTitle': '修改标题失败：{0}',
    'web.msg.synced': '已触发同步', 'web.err.sync': '同步失败：{0}',
    'web.msg.selectFirst': '请先选择一条待办（J / K）',
    'web.err.generic': '{0}失败：{1}',
    'web.err.addTodo': '添加待办失败：{0}', 'web.err.addList': '新建列表失败：{0}',
    'web.err.replica': '本机服务已更换，请核对状态目录并重新运行 tsdo web。',
    'web.label.update': '更新',
  },
};

let jsLang = 'en';
function tr(key, ...args) {
  const table = I18N[jsLang] || I18N.en;
  let s = table[key] !== undefined ? table[key] : (I18N.en[key] !== undefined ? I18N.en[key] : key);
  args.forEach((a, i) => { s = s.replaceAll('{' + i + '}', String(a)); });
  return s;
}
function detectLang() {
  const saved = safeGet(LANG_KEY);
  if (saved === 'en' || saved === 'zh') return saved;
  return (navigator.language || 'en').toLowerCase().indexOf('zh') === 0 ? 'zh' : 'en';
}
function applyStaticI18n() {
  document.querySelectorAll('[data-i18n]').forEach((el) => {
    if (el.dataset.i18n) el.textContent = tr(el.dataset.i18n);
  });
  document.querySelectorAll('[data-i18n-placeholder]').forEach((el) => {
    if (el.dataset.i18nPlaceholder) el.placeholder = tr(el.dataset.i18nPlaceholder);
  });
  document.querySelectorAll('[data-i18n-title]').forEach((el) => {
    if (el.dataset.i18nTitle) el.title = tr(el.dataset.i18nTitle);
  });
  document.querySelectorAll('[data-i18n-aria]').forEach((el) => {
    if (el.dataset.i18nAria) el.setAttribute('aria-label', tr(el.dataset.i18nAria));
  });
}
const TZ = (() => {
  try { return Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC'; } catch (_) { return 'UTC'; }
})();
let dateFmt = null;
function rebuildDateFmt() {
  const loc = jsLang === 'zh' ? 'zh-CN' : 'en-US';
  try {
    dateFmt = new Intl.DateTimeFormat(loc, { dateStyle: 'medium', timeStyle: 'short', timeZone: TZ });
  } catch (_) {
    dateFmt = null;
  }
}
function formatLocal(raw) {
  if (!raw) return '';
  if (!dateFmt) return raw;
  const d = new Date(raw);
  if (isNaN(d.getTime())) return raw;
  return dateFmt.format(d);
}
function displayName(name) { return name === 'Inbox' ? tr('list.inbox') : name; }
function applyLang(lang, persist) {
  jsLang = lang === 'zh' ? 'zh' : 'en';
  document.documentElement.lang = jsLang === 'zh' ? 'zh-CN' : 'en';
  document.documentElement.dataset.lang = jsLang;
  if (persist) safeSet(LANG_KEY, jsLang);
  if (instanceChanged) setConnection('offline', tr('web.err.replica'));
  const btn = $('#lang-toggle');
  if (btn) btn.textContent = jsLang === 'zh' ? '中' : 'EN';
  rebuildDateFmt();
  applyStaticI18n();
  // Theme tooltip text depends on both theme and language.
  const themeUse = $('#theme-toggle use');
  if (themeUse) themeUse.setAttribute('href', currentTheme() === 'dark' ? '#i-sun' : '#i-moon');
  $('#theme-toggle').setAttribute('aria-label', tr(currentTheme() === 'dark' ? 'web.theme.light' : 'web.theme.dark'));
  render();
  if (deviceDialog.open) renderDevices();
}
const WEB_LIST_INBOX = 'Inbox';
I18N.en['list.inbox'] = 'Inbox';
I18N.zh['list.inbox'] = '收件箱';

// ---- Theme ----------------------------------------------------------------
function applyTheme(theme, persist) {
  state.theme = theme;
  document.documentElement.dataset.theme = theme;
  if (persist) safeSet(THEME_KEY, theme);
  const use = $('#theme-toggle use');
  if (use) use.setAttribute('href', theme === 'dark' ? '#i-sun' : '#i-moon');
  $('#theme-toggle').setAttribute('aria-label', tr(theme === 'dark' ? 'web.theme.light' : 'web.theme.dark'));
}
function currentTheme() { return document.documentElement.dataset.theme || 'dark'; }
function toggleTheme() { applyTheme(currentTheme() === 'dark' ? 'light' : 'dark', true); }
applyTheme(currentTheme(), false);
if (safeGet(THEME_KEY) === null) {
  const onChange = (e) => applyTheme(e.matches ? 'light' : 'dark', false);
  if (mediaLight.addEventListener) mediaLight.addEventListener('change', onChange);
  else if (mediaLight.addListener) mediaLight.addListener(onChange);
}

// ---- Feedback: connection + toasts ---------------------------------------
function setConnection(kind, text) {
  if (instanceChanged) {
    kind = 'offline';
    text = tr('web.err.replica');
  }
  const el = $('#status');
  el.dataset.state = kind;
  el.textContent = text || '';
  el.title = text || '';
}

function showToast(msg, kind, action, timeout) {
  const stack = $('#toast-stack');
  const toast = document.createElement('div');
  toast.className = 'toast' + (kind === 'error' ? ' error' : '');
  toast.setAttribute('role', kind === 'error' ? 'alert' : 'status');
  const span = document.createElement('span');
  span.className = 'msg';
  span.textContent = msg;
  toast.append(span);
  if (action) {
    const btn = document.createElement('button');
    btn.type = 'button';
    btn.className = 'action';
    btn.textContent = action.label;
    btn.setAttribute('aria-label', action.label);
    btn.onclick = () => { clearTimeout(timer); toast.remove(); action.run(); };
    toast.append(btn);
  }
  stack.append(toast);
  while (stack.children.length > 4) stack.firstElementChild.remove();
  const timer = setTimeout(() => toast.remove(), timeout || 3200);
  return toast;
}

function showUndo(item) {
  const toast = document.createElement('div');
  toast.className = 'toast';
  toast.setAttribute('role', 'status');
  const span = document.createElement('span');
  span.className = 'msg';
  span.textContent = tr('web.undo.msg', item.title || tr('web.list.todo'));
  toast.append(span);
  const undo = document.createElement('button');
  undo.type = 'button';
  undo.className = 'action';
  undo.textContent = tr('web.undo.button');
  undo.setAttribute('aria-label', tr('web.undo.aria'));
  toast.append(undo);
  const finish = () => {
    clearTimeout(entry.timer);
    state.lastDeleted.delete(item.id);
    toast.remove();
  };
  const entry = {
    item,
    timer: setTimeout(finish, 6000),
  };
  undo.onclick = async () => {
    finish();
    try {
      await api('/todos/' + item.id + '/restore', { method: 'POST' });
      state.focusId = item.id;
      showToast(tr('web.msg.restored'));
      await load();
    } catch (e) {
      showToast(tr('web.err.restore', e.message), 'error');
    }
  };
  state.lastDeleted.set(item.id, entry);
  $('#toast-stack').append(toast);
  while ($('#toast-stack').children.length > 4) $('#toast-stack').firstElementChild.remove();
}

// ---- Data loading ---------------------------------------------------------
async function load() {
  if (loading) { pendingReload = true; return; }
  loading = true;
  try {
    const [l, t, h, s, n] = await Promise.all([
      api('/lists'),
      api('/todos?include_done=1'),
      api('/health'),
      api('/sync/status').catch(() => null),
      api('/nodes').catch(() => null),
    ]);
    state.lists = l.lists || [];
    state.todos = t.todos || [];
    state.info = h;
    state.sync = s;
    state.nodes = n;
    if (state.current && !state.lists.some((x) => x.id === state.current)) state.current = '';
    if (!state.current && state.lists.length) state.current = state.lists[0].id;
    safeSet(CURRENT_KEY, state.current);
    render();
  } catch (e) {
    setConnection('offline', tr('web.conn.offline', e.message));
  } finally {
    loading = false;
    if (pendingReload) { pendingReload = false; load(); }
  }
}

function selectList(id) {
  state.current = id;
  safeSet(CURRENT_KEY, id);
  state.focusId = null;
  render();
}

function visibleTodos() {
  const todos = state.todos
    .filter((t) => !state.current || t.fields.list_id === state.current)
    .filter((t) => {
      if (state.filter === 'open') return !t.fields.done;
      if (state.filter === 'done') return !!t.fields.done;
      return true;
    });
  const q = state.query;
  if (q) {
    return todos.filter((t) =>
      (t.fields.title || '').toLowerCase().includes(q) ||
      (t.fields.notes || '').toLowerCase().includes(q));
  }
  return todos;
}

// ---- Rendering ------------------------------------------------------------
function renderLists() {
  const ul = $('#lists');
  ul.replaceChildren();
  $('#list-total').textContent = String(state.lists.length);
  for (const l of state.lists) {
    const li = document.createElement('li');
    li.className = l.id === state.current ? 'active' : '';
    const name = document.createElement('span');
    name.className = 'name';
    name.textContent = displayName(l.fields.name) || tr('web.empty.unnamed');
    const right = document.createElement('span');
    right.style.display = 'inline-flex';
    right.style.alignItems = 'center';
    right.style.gap = '8px';
    const count = document.createElement('span');
    count.className = 'count';
    count.textContent = state.todos.filter(
      (t) => t.fields.list_id === l.id && !t.fields.done).length;
    const del = document.createElement('button');
    del.className = 'del';
    del.type = 'button';
    del.title = tr('web.action.deleteList');
    del.setAttribute('aria-label', tr('web.action.deleteList') + ' ' + (l.fields.name || ''));
    del.append(icon('i-trash'));
    del.onclick = (e) => {
      e.stopPropagation();
      if (confirm(tr('web.confirm.deleteList', l.fields.name))) {
        api('/lists/' + l.id, { method: 'DELETE' })
          .then(() => { if (state.current === l.id) state.current = ''; return load(); })
          .catch((err) => showToast(tr('web.err.deleteList', err.message), 'error'));
      }
    };
    right.append(count, del);
    li.append(name, right);
    li.onclick = () => selectList(l.id);
    ul.append(li);
  }
}

function renderNodes() {
  const nodesBox = $('#nodes');
  nodesBox.replaceChildren();
  const known = (state.nodes && state.nodes.nodes) || [];
  // Local-only timezone of this browser (never stored or synced).
  const tzRow = document.createElement('div');
  tzRow.className = 'node-row';
  const tzHost = document.createElement('div');
  tzHost.className = 'host self';
  tzHost.textContent = tr('web.nodes.tz') + ': ' + TZ;
  tzRow.append(tzHost);
  nodesBox.append(tzRow);
  if (!known.length) {
    const empty = document.createElement('div');
    empty.className = 'meta';
    empty.textContent = tr('web.nodes.empty');
    nodesBox.append(empty);
    return;
  }
  for (const n of known) {
    const row = document.createElement('div');
    row.className = 'node-row';
    const host = document.createElement('div');
    const selfNode = state.nodes.self && state.nodes.self.node;
    const isSelf = n.node === selfNode;
    host.className = 'host' + (isSelf ? ' self' : '');
    host.textContent = (n.hostname || n.node.slice(0, 8)) + (isSelf ? tr('web.nodes.self') : '');
    const meta = document.createElement('div');
    meta.className = 'meta';
    const parts = [n.ips && n.ips[0], n.account, n.platform, n.username && ('user:' + n.username)];
    const peers = (state.sync && state.sync.peers) || [];
    const peer = peers.find((p) => p.hostname === n.hostname);
    const rtt = rttLabel(peer);
    if (rtt) parts.push(rtt);
    meta.textContent = parts.filter(Boolean).join(' · ');
    row.append(host, meta);
    nodesBox.append(row);
  }
}

function focusRow(id) {
  const row = $('#todos .todo[data-id="' + id + '"]');
  if (row) {
    state.focusId = id;
    row.classList.add('focused');
    row.focus({ preventScroll: true });
  }
}

function renderTodos() {
  // Never rebuild the list while an inline title editor is active.
  if (state.editingId && $('#todos .title-edit')) return;

  const cur = state.lists.find((x) => x.id === state.current);
  $('#current-name').textContent = cur ? displayName(cur.fields.name) : tr('web.list.untitled');
  const list = $('#todos');
  list.replaceChildren();
  const known = (state.nodes && state.nodes.nodes) || [];
  const todos = visibleTodos().sort((a, b) => {
    if (!!a.fields.done !== !!b.fields.done) return a.fields.done ? 1 : -1;
    const pa = a.fields.priority ?? 2, pb = b.fields.priority ?? 2;
    if (pa !== pb) return pa - pb;
    return (a.fields.created_at || '').localeCompare(b.fields.created_at || '');
  });
  $('#list-count').textContent = String(todos.length);
  state.visibleIds = todos.map((t) => t.id);

  if (!todos.length) {
    const tpl = $('#empty-tpl');
    const node = tpl.content.firstElementChild.cloneNode(true);
    const filtered = !!state.query || state.filter !== 'all';
    node.querySelector('.empty-title').textContent = filtered ? tr('web.empty.filtered') : tr('web.empty.none');
    node.querySelector('.empty-hint').textContent = filtered ? tr('web.empty.clearHint') : tr('web.empty.addHint');
    list.append(node);
  }

  todos.forEach((t, idx) => {
    const row = document.createElement('div');
    row.className = 'todo' + (t.fields.done ? ' done' : '');
    row.setAttribute('role', 'listitem');
    row.tabIndex = -1;
    row.dataset.id = t.id;
    if (!reduceMotion.matches) row.style.setProperty('--i', String(Math.min(idx, 10)));
    if (t.id === state.focusId) row.classList.add('focused');
    row.onclick = () => { state.focusId = t.id; };

    const cb = document.createElement('input');
    cb.type = 'checkbox';
    cb.className = 'check';
    cb.checked = !!t.fields.done;
    cb.setAttribute('aria-label', (t.fields.done ? tr('web.aria.uncomplete') : tr('web.aria.complete')) + ' ' + (t.fields.title || ''));
    cb.onclick = (e) => e.stopPropagation();
    cb.onchange = () => {
      api('/todos/' + t.id, json('PATCH', { done: cb.checked }))
        .then(load)
        .catch((e) => showToast(tr('web.err.update', e.message), 'error'));
    };

    const title = document.createElement('span');
    title.className = 'title';
    title.textContent = t.fields.title || tr('web.empty.title');
    title.title = t.fields.notes || '';
    title.ondblclick = (e) => { e.stopPropagation(); startEdit(t, title); };

    const p = t.fields.priority ?? 2;
    const prio = document.createElement('select');
    prio.className = 'prio p' + p;
    prio.title = tr('web.prio.title');
    prio.setAttribute('aria-label', tr('web.aria.priority'));
    for (let i = 0; i <= 3; i++) {
      const opt = document.createElement('option');
      opt.value = String(i);
      opt.textContent = 'P' + i;
      if (i === p) opt.selected = true;
      prio.append(opt);
    }
    prio.onclick = (e) => e.stopPropagation();
    prio.onchange = () => {
      api('/todos/' + t.id, json('PATCH', { priority: Number(prio.value) }))
        .then(load)
        .catch((e) => showToast(tr('web.err.priority', e.message), 'error'));
    };

    const meta = document.createElement('span');
    meta.className = 'meta';
    if (t.fields.due) {
      const due = document.createElement('span');
      due.className = 'due';
      due.textContent = formatLocal(t.fields.due);
      due.title = t.fields.due + ' UTC';
      meta.append(due);
    }
    if (t.fields.created_at) {
      const created = document.createElement('span');
      created.className = 'created';
      created.textContent = formatLocal(t.fields.created_at);
      created.title = t.fields.created_at + ' UTC';
      meta.append(created);
    }
    const targetNode = state.nodes && state.nodes.targets ? state.nodes.targets[t.id] : null;
    if (targetNode) {
      const info = known.find((n) => n.node === targetNode);
      const label = info ? (info.hostname || info.node.slice(0, 8)) : targetNode.slice(0, 8);
      const origin = document.createElement('span');
      origin.className = 'origin';
      origin.textContent = '~' + label;
      origin.title = tr('web.origin.title', label);
      meta.append(origin);
    }

    const rm = document.createElement('button');
    rm.className = 'rm';
    rm.type = 'button';
    rm.title = tr('web.action.delete');
    rm.setAttribute('aria-label', tr('web.aria.delete', t.fields.title || tr('web.list.todo')));
    rm.append(icon('i-trash'));
    rm.onclick = (e) => {
      e.stopPropagation();
      const item = { id: t.id, title: t.fields.title || '' };
      api('/todos/' + t.id, { method: 'DELETE' })
        .then(() => { showUndo(item); if (state.focusId === t.id) state.focusId = null; return load(); })
        .catch((err) => showToast(tr('web.err.delete', err.message), 'error'));
    };

    row.append(cb, title, prio, meta, rm);
    list.append(row);
  });

  if (state.focusId && state.visibleIds.includes(state.focusId)) focusRow(state.focusId);
}

function renderFooter() {
  const footer = $('#footer');
  footer.replaceChildren();
  if (!state.info) return;
  const net = state.info.net || {};
  const sn = state.nodes && state.nodes.self ? state.nodes.self : null;
  const selfParts = [net.hostname, net.state];
  if (sn) {
    if (sn.ips && sn.ips.length) selfParts.push(sn.ips[0]);
    if (sn.account) selfParts.push(sn.account);
    if (sn.platform) selfParts.push(sn.platform);
    if (sn.username) selfParts.push('user:' + sn.username);
  }
  const peers = (state.sync && state.sync.peers) || [];
  const online = peers.filter((p) => p.online).length;
  const peerDetail = peers
    .map((p) => p.hostname + (rttLabel(p) ? ' ' + rttLabel(p) : ''))
    .join(' · ');
  const span1 = document.createElement('span');
  span1.textContent = tr('web.footer.self') + selfParts.filter(Boolean).join(' · ');
  const span2 = document.createElement('span');
  span2.textContent = tr('web.footer.peers') + online + '/' + peers.length + (peerDetail ? ' (' + peerDetail + ')' : '');
  const spanTz = document.createElement('span');
  spanTz.textContent = tr('web.footer.tz') + ': ' + TZ;
  footer.append(span1, span2, spanTz);
  if (state.info.warnings && state.info.warnings.length) {
    const span3 = document.createElement('span');
    span3.textContent = tr('web.footer.warnings') + ' ' + state.info.warnings.length;
    span3.title = state.info.warnings.join('\n');
    footer.append(span3);
  }
}

function render() {
  renderLists();
  renderNodes();
  renderTodos();
  renderFooter();
}

// ---- Inline title edit ----------------------------------------------------
function startEdit(todo, titleEl) {
  if (state.editingId) return;
  state.editingId = todo.id;
  const input = document.createElement('input');
  input.className = 'title-edit';
  input.type = 'text';
  input.setAttribute('aria-label', tr('web.aria.editTitle'));
  input.value = todo.fields.title || '';
  titleEl.replaceChildren(input);
  input.focus();
  input.select();
  let done = false;
  const commit = (save) => {
    if (done) return;
    done = true;
    state.editingId = null;
    const value = input.value.trim();
    if (!save || !value) { load(); return; }
    api('/todos/' + todo.id, json('PATCH', { title: value }))
      .then(() => { state.focusId = todo.id; return load(); })
      .catch((e) => showToast(tr('web.err.editTitle', e.message), 'error'));
  };
  input.onkeydown = (e) => {
    e.stopPropagation();
    if (e.key === 'Enter') { e.preventDefault(); commit(true); }
    else if (e.key === 'Escape') { e.preventDefault(); commit(false); }
  };
  input.onblur = () => commit(true);
}

// ---- Actions --------------------------------------------------------------
function currentTodo() {
  return state.todos.find((t) => t.id === state.focusId) || null;
}

async function syncNow() {
  const btn = $('#sync-now');
  if (btn.disabled) return;
  btn.disabled = true;
  btn.classList.add('spin');
  try {
    await api('/sync/now', { method: 'POST' });
    showToast(tr('web.msg.synced'));
    await load();
  } catch (e) {
    showToast(e.message === 'sync_unavailable' ? tr('group.pairing') : tr('web.err.sync', e.message), 'error');
  } finally {
    btn.disabled = false;
    btn.classList.remove('spin');
  }
}

function moveFocus(delta) {
  const ids = state.visibleIds;
  if (!ids.length) return;
  const idx = ids.indexOf(state.focusId);
  const next = idx < 0 ? (delta > 0 ? 0 : ids.length - 1)
                       : Math.max(0, Math.min(ids.length - 1, idx + delta));
  focusRow(ids[next]);
  const row = $('#todos .todo[data-id="' + ids[next] + '"]');
  if (row) row.scrollIntoView({ block: 'nearest' });
}

async function patchFocused(fields, label) {
  const t = currentTodo();
  if (!t) { showToast(tr('web.msg.selectFirst')); return; }
  try {
    await api('/todos/' + t.id, json('PATCH', fields));
    state.focusId = t.id;
    await load();
  } catch (e) {
    showToast(tr('web.err.generic', label, e.message), 'error');
  }
}

function deleteFocused() {
  const t = currentTodo();
  if (!t) { showToast(tr('web.msg.selectFirst')); return; }
  const item = { id: t.id, title: t.fields.title || '' };
  api('/todos/' + t.id, { method: 'DELETE' })
    .then(() => { showUndo(item); state.focusId = null; return load(); })
    .catch((e) => showToast(tr('web.err.delete', e.message), 'error'));
}

function openHelp() {
  const dlg = $('#help-dialog');
  if (!dlg.open) dlg.showModal();
}

// Device management is independent of the todo editor. Never retarget
// a confirmation after a change made by another local client.
const deviceDialog = $('#device-dialog');
let deviceGroup = null;
let endTarget = null;
let deviceNotice = '';
let deviceSaving = false;
let deviceRevision = 0;

function renderDevices() {
  const g = deviceGroup;
  const independent = g?.state === 'independent';
  const active = g?.state === 'active';
  const canEnd = active && g.role === 'admin' && g.members?.length === 1 &&
    g.members[0].id === g.member_id;
  $('#device-title').textContent = tr(active ? 'group.title' : 'group.add');
  $('#device-state').textContent = !g ? tr('group.loading') :
    independent ? tr('group.independent') :
    canEnd ? tr('group.admin', g.members.length) : tr('group.unavailable');
  $('#device-roster').hidden = !canEnd;
  $('#device-roster').textContent = canEnd ?
    tr('group.roster', g.id, g.version, g.member_id.slice(0, 8)) : '';
  $('#device-previous').hidden = !g?.previous_group;
  $('#device-pairing').hidden = !(independent || canEnd) || !!endTarget;
  $('#device-create').hidden = !independent;
  $('#device-join').hidden = !independent;
  $('#device-end').hidden = !canEnd || !!endTarget;
  $('#device-confirm').hidden = !endTarget;
  $('#device-retry').hidden = independent || canEnd || !g;
  $('#device-notice').textContent = deviceNotice ? tr(deviceNotice) : '';
  for (const btn of deviceDialog.querySelectorAll('button:not(#device-join)')) {
    btn.disabled = deviceSaving || instanceChanged && btn.id !== 'device-close';
  }
}

function acceptGroup(g) {
  if (endTarget && (g.id !== endTarget.id || g.version !== endTarget.version)) {
    endTarget = null;
    deviceNotice = 'group.changed';
  }
  deviceGroup = g;
  renderDevices();
}

async function refreshDevices() {
  if (deviceSaving || !deviceDialog.open) return;
  const revision = ++deviceRevision;
  try {
    const g = await api('/group');
    if (revision === deviceRevision) acceptGroup(g);
  } catch (_) {
    if (revision !== deviceRevision) return;
    endTarget = null;
    deviceNotice = instanceChanged ? 'web.err.replica' : 'group.retryHint';
    acceptGroup({ state: 'unavailable' });
  }
}

function openDevices() {
  if (deviceDialog.open) return;
  deviceNotice = '';
  deviceGroup = endTarget = null;
  renderDevices();
  deviceDialog.showModal();
  refreshDevices();
}

async function changeGroup(action) {
  if (deviceSaving || (action === 'end' && !endTarget)) return;
  const body = endTarget ? { id: endTarget.id, version: endTarget.version, confirm: true } : {};
  ++deviceRevision;
  deviceSaving = true;
  deviceNotice = '';
  renderDevices();
  try {
    deviceGroup = await api('/group/' + action, json('POST', body));
    deviceNotice = action === 'create' ? 'group.created' : 'group.ended';
  } catch (err) {
    deviceGroup = { state: 'unavailable' };
    deviceNotice = instanceChanged ? 'web.err.replica' :
      ['group_changed', 'group_exists'].includes(err.message) ? 'group.changed' : 'group.retryHint';
  } finally {
    deviceSaving = false;
    endTarget = null;
    renderDevices();
    $('#device-close').focus();
    refreshDevices();
  }
}

function cancelEnd() {
  endTarget = null;
  deviceNotice = 'group.cancelled';
  renderDevices();
  $('#device-end').focus();
}

$('#device-open').onclick = openDevices;
$('#device-close').onclick = () => deviceDialog.close();
$('#device-retry').onclick = () => { deviceNotice = ''; refreshDevices(); };
$('#device-create').onclick = () => changeGroup('create');
$('#device-end').onclick = () => {
  endTarget = deviceGroup;
  deviceNotice = '';
  renderDevices();
  $('#device-cancel').focus();
};
$('#device-cancel').onclick = cancelEnd;
$('#device-accept').onclick = () => changeGroup('end');
deviceDialog.oncancel = (event) => {
  if (deviceSaving || endTarget) event.preventDefault();
  if (!deviceSaving && endTarget) cancelEnd();
};
deviceDialog.onclose = () => { ++deviceRevision; $('#device-open').focus(); };

// ---- Keyboard shortcuts ---------------------------------------------------
const SHORTCUTS = {
  'n': () => { $('#new-title').focus(); },
  'l': () => { $('#new-list').focus(); },
  '/': () => { const s = $('#search'); s.focus(); s.select(); },
  'g': toggleTheme,
  's': syncNow,
  'v': openDevices,
  '?': openHelp,
  'j': () => moveFocus(1),
  'k': () => moveFocus(-1),
  'x': () => { const todo = currentTodo(); if (todo) patchFocused({ done: !todo.fields.done }, tr('web.label.update')); },
  'e': () => {
    const todo = currentTodo();
    if (todo) {
      const titleEl = document.querySelector('#todos .todo[data-id="' + todo.id + '"] .title');
      if (titleEl) startEdit(todo, titleEl);
    }
  },
  '0': () => patchFocused({ priority: 0 }, tr('web.help.priority')),
  '1': () => patchFocused({ priority: 1 }, tr('web.help.priority')),
  '2': () => patchFocused({ priority: 2 }, tr('web.help.priority')),
  '3': () => patchFocused({ priority: 3 }, tr('web.help.priority')),
};

function onKeydown(e) {
  if (e.defaultPrevented || deviceDialog.open) return;
  const key = e.key.toLowerCase();

  // Ctrl/Cmd+K always focuses search.
  if ((e.ctrlKey || e.metaKey) && key === 'k') {
    e.preventDefault();
    const s = $('#search'); s.focus(); s.select();
    return;
  }
  if (e.ctrlKey || e.metaKey || e.altKey) return;

  const target = e.target;
  const typing = target && (target.tagName === 'INPUT' || target.tagName === 'TEXTAREA' ||
                            target.tagName === 'SELECT' || target.isContentEditable);

  // Help dialog: only Escape closes it.
  const dlg = $('#help-dialog');
  if (dlg.open) {
    if (key === 'escape') { e.preventDefault(); dlg.close(); }
    return;
  }
  // While typing, only Escape blurs.
  if (typing) {
    if (key === 'escape') { target.blur(); }
    return;
  }
  if (key === 'escape') { state.focusId = null; document.querySelectorAll('.todo.focused')
    .forEach((el) => el.classList.remove('focused')); return; }
  if (key === 'delete' || key === 'backspace') { e.preventDefault(); deleteFocused(); return; }
  if (e.shiftKey && key !== '?') return;
  const action = SHORTCUTS[key];
  if (action) { e.preventDefault(); action(); }
}
document.addEventListener('keydown', onKeydown);

// ---- Forms & controls -----------------------------------------------------
$('#theme-toggle').onclick = toggleTheme;
$('#sync-now').onclick = syncNow;
$('#help-btn').onclick = openHelp;
$('#help-close').onclick = () => $('#help-dialog').close();
$('#help-dialog').addEventListener('close', () => $('#help-btn').focus());

$('#search').oninput = (e) => {
  state.query = e.target.value.trim().toLowerCase();
  renderTodos();
};
document.querySelectorAll('[data-filter]').forEach((btn) => {
  btn.onclick = () => {
    state.filter = btn.dataset.filter;
    document.querySelectorAll('[data-filter]').forEach((b) =>
      b.setAttribute('aria-pressed', String(b === btn)));
    renderTodos();
  };
});

$('#add-todo').onsubmit = async (e) => {
  e.preventDefault();
  const input = $('#new-title');
  const title = input.value.trim();
  if (!title) return;
  input.value = '';
  try {
    await api('/todos', json('POST', { title, list_id: state.current || undefined }));
  } catch (err) {
    if (!input.value) input.value = title;
    showToast(tr('web.err.addTodo', err.message), 'error');
  } finally {
    load();
  }
};

$('#add-list').onsubmit = async (e) => {
  e.preventDefault();
  const input = $('#new-list');
  const name = input.value.trim();
  if (!name) return;
  input.value = '';
  try {
    const res = await api('/lists', json('POST', { name }));
    if (res && res.list) state.current = res.list.id;
  } catch (err) {
    if (!input.value) input.value = name;
    showToast(tr('web.err.addList', err.message), 'error');
  }
  load();
};

// ---- Live updates ---------------------------------------------------------
let reloadTimer = null;
function scheduleLoad() {
  if (reloadTimer) return;
  reloadTimer = setTimeout(() => { reloadTimer = null; load(); }, 80);
}

function connect() {
  const es = new EventSource(localPrefix + '/events');
  es.addEventListener('snapshot', scheduleLoad);
  es.addEventListener('snapshot', refreshDevices);
  es.addEventListener('group', refreshDevices);
  es.addEventListener('op', scheduleLoad);
  es.onopen = () => setConnection('ok', '');
  es.onerror = () => setConnection('degraded', tr('web.conn.degraded'));
}

// Language + theme controls.
$('#lang-toggle').onclick = () => applyLang(jsLang === 'zh' ? 'en' : 'zh', true);
applyLang(detectLang(), false);

connect();
load();
setInterval(() => { if (document.visibilityState === 'visible') load(); }, 15000);
