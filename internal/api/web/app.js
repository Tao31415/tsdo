'use strict';

const $ = (sel) => document.querySelector(sel);
const state = {
  lists: [],
  todos: [],
  current: localStorage.getItem('tsdo.current') || '',
  info: null,
  sync: null,
  nodes: null,
};
let loading = false;
let pendingReload = false;

async function api(path, opts) {
  const res = await fetch(path, opts);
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
    localStorage.setItem('tsdo.current', state.current);
    $('#status').textContent = '';
    render();
  } catch (e) {
    $('#status').textContent = '连接断开: ' + e.message;
  } finally {
    loading = false;
    if (pendingReload) { pendingReload = false; load(); }
  }
}

function selectList(id) {
  state.current = id;
  localStorage.setItem('tsdo.current', id);
  render();
}

function render() {
  const ul = $('#lists');
  ul.innerHTML = '';
  const openCount = (listId) =>
    state.todos.filter((t) => t.fields.list_id === listId && !t.fields.done).length;
  for (const l of state.lists) {
    const li = document.createElement('li');
    li.className = l.id === state.current ? 'active' : '';
    const name = document.createElement('span');
    name.textContent = l.fields.name || '(未命名)';
    const right = document.createElement('span');
    const count = document.createElement('span');
    count.className = 'count';
    count.textContent = openCount(l.id);
    const del = document.createElement('button');
    del.className = 'del';
    del.textContent = '✕';
    del.title = '删除列表';
    del.onclick = (e) => {
      e.stopPropagation();
      if (confirm(`删除列表「${l.fields.name}」？`)) {
        api('/lists/' + l.id, { method: 'DELETE' }).then(load);
      }
    };
    right.append(count, del);
    li.append(name, right);
    li.onclick = () => selectList(l.id);
    ul.append(li);
  }

  const nodesBox = $('#nodes');
  nodesBox.innerHTML = '';
  const known = state.nodes && state.nodes.nodes ? state.nodes.nodes : [];
  if (!known.length) {
    nodesBox.textContent = '(暂无同步记录)';
  } else {
    for (const n of known) {
      const row = document.createElement('div');
      row.className = 'node-row';
      const host = document.createElement('div');
      host.className = 'host';
      const selfNode = state.nodes.self && state.nodes.self.node;
      host.textContent = (n.hostname || n.node.slice(0, 8)) + (n.node === selfNode ? ' · 本机' : '');
      const meta = document.createElement('div');
      meta.className = 'meta';
      const parts = [n.ips && n.ips[0], n.account, n.platform, n.username && ('user:' + n.username)];
      const peers = state.sync && state.sync.peers ? state.sync.peers : [];
      const peer = peers.find((p) => p.hostname === n.hostname);
      const rtt = rttLabel(peer);
      if (rtt) parts.push(rtt);
      meta.textContent = parts.filter(Boolean).join(' · ');
      row.append(host, meta);
      nodesBox.append(row);
    }
  }

  const cur = state.lists.find((x) => x.id === state.current);
  $('#current-name').textContent = cur ? cur.fields.name : 'Todo';
  const list = $('#todos');
  list.innerHTML = '';
  const todos = state.todos
    .filter((t) => !state.current || t.fields.list_id === state.current)
    .sort((a, b) => {
      if (!!a.fields.done !== !!b.fields.done) return a.fields.done ? 1 : -1;
      const pa = a.fields.priority ?? 2, pb = b.fields.priority ?? 2;
      if (pa !== pb) return pa - pb;
      return (a.fields.created_at || '').localeCompare(b.fields.created_at || '');
    });
  for (const t of todos) {
    const row = document.createElement('div');
    row.className = 'todo' + (t.fields.done ? ' done' : '');

    const cb = document.createElement('input');
    cb.type = 'checkbox';
    cb.checked = !!t.fields.done;
    cb.onchange = () => {
      api('/todos/' + t.id, json('PATCH', { done: cb.checked })).then(load);
    };

    const title = document.createElement('span');
    title.className = 'title';
    title.textContent = t.fields.title || '(空)';
    title.title = t.fields.notes || '';
    title.ondblclick = () => {
      const v = prompt('修改标题', t.fields.title || '');
      if (v !== null && v.trim()) {
        api('/todos/' + t.id, json('PATCH', { title: v.trim() })).then(load);
      }
    };

    const p = t.fields.priority ?? 2;
    const prio = document.createElement('select');
    prio.className = 'prio p' + p;
    prio.title = '点击设置优先级 P0（最高）– P3';
    for (let i = 0; i <= 3; i++) {
      const opt = document.createElement('option');
      opt.value = String(i);
      opt.textContent = 'P' + i;
      if (i === p) opt.selected = true;
      prio.append(opt);
    }
    prio.onchange = () => {
      api('/todos/' + t.id, json('PATCH', { priority: Number(prio.value) }))
        .then(load)
        .catch((e) => { $('#status').textContent = '更新优先级失败: ' + e.message; load(); });
    };

    const due = document.createElement('span');
    due.className = 'due';
    due.textContent = t.fields.due || '';

    const rm = document.createElement('button');
    rm.className = 'rm';
    rm.textContent = '✕';
    rm.title = '删除';
    rm.onclick = () => {
      api('/todos/' + t.id, { method: 'DELETE' }).then(load);
    };

    const rowParts = [cb, title, prio, due];
    const targetNode = state.nodes && state.nodes.targets ? state.nodes.targets[t.id] : null;
    if (targetNode) {
      const info = known.find((n) => n.node === targetNode);
      const label = info ? (info.hostname || info.node.slice(0, 8)) : targetNode.slice(0, 8);
      const origin = document.createElement('span');
      origin.className = 'origin';
      origin.textContent = '~' + label;
      origin.title = '最后修改来自 ' + label;
      rowParts.push(origin);
    }
    rowParts.push(rm);
    row.append(...rowParts);
    list.append(row);
  }

  const footer = $('#footer');
  footer.innerHTML = '';
  if (state.info) {
    const net = state.info.net || {};
    const sn = state.nodes && state.nodes.self ? state.nodes.self : null;
    const selfParts = [net.hostname, net.state];
    if (sn) {
      if (sn.ips && sn.ips.length) selfParts.push(sn.ips[0]);
      if (sn.account) selfParts.push(sn.account);
      if (sn.platform) selfParts.push(sn.platform);
      if (sn.username) selfParts.push('user:' + sn.username);
    }
    const self = selfParts.filter(Boolean).join(' · ');
    const peers = state.sync && state.sync.peers ? state.sync.peers : [];
    const online = peers.filter((p) => p.online).length;
    const peerDetail = peers
      .map((p) => `${p.hostname}${rttLabel(p) ? ' ' + rttLabel(p) : ''}`)
      .join(' · ');
    const span1 = document.createElement('span');
    span1.textContent = `本机: ${self}`;
    const span2 = document.createElement('span');
    span2.textContent = `peers: ${online}/${peers.length}` + (peerDetail ? ` (${peerDetail})` : '');
    footer.append(span1, span2);
    if (net.auth_url) {
      const a = document.createElement('a');
      a.href = net.auth_url;
      a.target = '_blank';
      a.rel = 'noreferrer';
      a.textContent = '需要登录 Tailscale →';
      footer.append(a);
    }
    if (state.info.warnings && state.info.warnings.length) {
      const span3 = document.createElement('span');
      span3.textContent = `warnings: ${state.info.warnings.length}`;
      span3.title = state.info.warnings.join('\n');
      footer.append(span3);
    }
  }
}

$('#add-todo').onsubmit = async (e) => {
  e.preventDefault();
  const input = $('#new-title');
  const title = input.value.trim();
  if (!title) return;
  input.value = '';
  try {
    await api('/todos', json('POST', { title, list_id: state.current || undefined }));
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
  const res = await api('/lists', json('POST', { name })).catch(() => null);
  if (res && res.list) state.current = res.list.id;
  load();
};

let reloadTimer = null;
function scheduleLoad() {
  if (reloadTimer) return;
  reloadTimer = setTimeout(() => { reloadTimer = null; load(); }, 80);
}

function connect() {
  const es = new EventSource('/events');
  es.addEventListener('snapshot', scheduleLoad);
  es.addEventListener('op', scheduleLoad);
  es.onopen = () => { $('#status').textContent = ''; };
  es.onerror = () => { $('#status').textContent = '实时连接重连中…'; };
}

connect();
load();
setInterval(() => { if (document.visibilityState === 'visible') load(); }, 15000);
