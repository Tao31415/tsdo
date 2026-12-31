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
  info: null, sync: null, nodes: null, origins: null,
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
    'near.title': 'Nearby devices', 'near.open': 'Open for 5 minutes', 'near.find': 'Find nearby devices',
    'near.choose': 'Select the ID shown on the administrator to request pairing. Discovery alone does not grant access.',
    'near.empty': 'No nearby devices. Open a window or use a private invitation.',
    'near.id': 'Window {0} · until {1}', 'near.wait': 'Choose this ID on the device you want to add.',
    'near.compare': 'Compare both screens. Cancel if the codes differ.',
    'near.pending': 'Waiting for administrator approval. Cancel if the codes differ.',
    'near.match': 'The codes match on both screens', 'near.approve': 'Approve pairing',
    'near.approved': 'Approved. Waiting for the device to join.', 'near.cancel': 'Cancel nearby pairing',
    'near.closed': 'Nearby pairing closed.', 'near.error': 'Window closed or unreachable. Search again or use a private invitation.',
    'near.busy': 'A request is already in progress. Check both devices.',
    'near.mismatch': 'Codes did not match. Window closed without pairing.',
    'near.unavailable': 'Discovery unavailable. Try a private invitation.',
    'group.remove': 'Remove', 'group.removeTarget': 'Remove device {0}',
    'transfer.start': 'Transfer admin',
    'transfer.accept': 'Accept',
    'transfer.cancel': 'Cancel transfer',
    'transfer.decline': 'Decline',
    'transfer.preparing': 'Waiting for {0}. Membership changes are frozen.',
    'transfer.offered': '{0} wants this device to manage the group.',
    'transfer.released': 'Released to {0}. Waiting for confirmation. Reconnect to finish. Keep this directory.',
    'transfer.accepted': 'Accepted. Reconnect to {0} to finish the transfer.',
    'transfer.declined': 'Declined. Waiting for {0} to reconnect.',
    'transfer.confirm.start': 'Transfer management to {0}? This closes pairing and migration, voids unused invitations and freezes changes. Once handed over, this device cannot take control back.',
    'transfer.confirm.accept': 'Take over from {0}? Only this device will manage members. Both keep syncing. In a rebuilt group, verify migrations again.',
    'transfer.confirm.cancel': 'Cancel the transfer to {0}? Old invitations and requests will stay invalid.',
    'transfer.confirm.decline': 'Decline the transfer from {0}?',
    'group.err.transfer_offline': 'Could not verify the other device. Bring both devices online and retry.',
    'group.replace': 'Replace', 'group.replaceTarget': 'Issue replacement invitation for {0}',
    'group.confirmReplace': 'Issue a private invitation to replace {0}? Redemption retires this identity without further approval.',
    'group.issueReplacement': 'Issue replacement invitation', 'group.replacementIssued': 'Replacement invitation created. Send it privately to the original device.',
    'near.target': 'Which member should this device replace?', 'near.ordinary': 'None · ordinary pairing',
    'near.replace': 'Approve replacement', 'near.confirmReplace': 'Both screens show {0}. Retire {1} and approve its replacement?',
    'group.err.replace_target': 'The selected identity has changed or this is a different replica. Check the roster and the original directory.',
    'group.confirmRemove': 'Remove member {0}? They keep received history. Other members may still sync with them until they receive the new roster.',
    'group.removed': 'Device removed from this group.', 'group.removedState': 'Removed from the group',
    'group.removedHelp': 'Group sync has stopped. You can still view history and edit offline.',
    'group.removedAck': 'Removal verified. Receipt confirmation pending.',
    'group.unconfirmed': 'Cannot connect. Membership unconfirmed. You can edit offline.',
    'group.noAck': 'Awaiting confirmation for v{0}',
    'ack.title': 'Roster confirmations',
    'ack.event': 'Removed {0} in v{1}',
    'ack.received': 'Confirmed (v{0})',
    'ack.waiting': 'No confirmation received',
    'ack.none': 'No remaining peers to confirm',
    'ack.hint': 'Members may have applied the removal before replying.',
    'group.leave': 'Leave on this device', 'group.left': 'Left locally. History kept.',
    'group.rejoin': 'Rejoin the original group',
    'group.err.replace_required': 'The old member is still listed. Ask the administrator to explicitly replace it or remove it before sending a new invitation.',
    'group.err.wrong_group': 'This directory can only rejoin its original group. Keep it and use an empty directory for another group.',
    'group.err.replica_proof': 'Cannot verify this replica’s original membership. Keep this directory and join from an empty one.',
    'group.leftHelp': 'Left locally. Pair again for a new identity in the original group. Use an empty directory for another group.',
    'group.rebuild': 'Rebuild group',
    "migration.title": "Move to a rebuilt group",
    "migration.open": "Open migration window",
    "migration.input": "Paste private migration entry",
    "migration.apply": "Verify previous group",
    "migration.approve": "Approve migration",
    "migration.confirm": "Disconnect and migrate",
    "migration.cancel": "Cancel migration",
    "migration.share": "Share this private entry only with the intended device. Verification closes in five minutes.",
    "migration.wait": "Waiting for a verified request. Refresh to review or cancel and reopen for a new entry.",
    "migration.review": "Check these identifiers on both devices before approving.",
    "migration.ready": "Check both screens. Continue after the new administrator approves.",
    "migration.approved": "Approved for five minutes. Confirm on the original device to finish.",
    "migration.verifyBy": "Approve by {0}.",
    "migration.redeemBy": "Redeem before {0}.",
    "migration.received": "Approved. Check the target and confirm on this device.",
    "migration.selection": "Old group {0}\nNew group {1}\nOriginal member {2}",
    "migration.warning": "The old group still exists. Only known removals can be ruled out. All lists, todos, deletions, offline edits, machine information and relayed history merge both ways. Shared data cannot be recalled.",
    "migration.ask.approve": "Approve this device for the new group?",
    "migration.ask.confirm": "Disconnect from the old group first, even if migration fails?",
    "migration.done": "Joined the rebuilt group. Sync follows your pause settings.",
    "migration.closed": "Migration window closed. No data was moved.",
    "migration.pending": "Migration incomplete. The old group is disconnected. Edit offline, resume the same request or cancel here. If the result has expired, cancel and verify again.",
    "migration.resume": "Resume migration",
    "migration.cancelPending": "Cancel here and work independently? The new group may still list this device. Canceling cannot revoke access already granted.",
    "migration.stopped": "Migration canceled on this device. Neither group will reconnect automatically.",
    "migration.residual": "The new group may still list this device as {0}. Ask its administrator to check, remove it or verify again for replacement after the result expires.",
    "migration.detached": "The old group remains disconnected. Use a new migration entry to verify again.",
    "migration.target": "Registration to replace {0}",
    "migration.replace": "Replace this registration",
    "migration.ask.replace": "Replace only this registration and retire its old identity?",
    "migration.ask.retry": "Migrate with this replacement and merge both histories?",
    "api.group_migration_retained": "The issuer still holds a result for this registration. Check with the administrator. Verify again after it expires.",
    "api.group_migration": "Migration unavailable or expired. Check the group and reopen verification.",
    "api.group_migration_proof": "Cannot verify the original identity in the direct predecessor. Keep this directory. Use an empty directory to join separately.",
    "api.group_migration_waiting": "Waiting for approval on the new administrator.",
    'group.confirmRebuild': 'If this is temporary, reconnect to finish. Rebuild only if the administrator is lost or the handoff cannot finish. This device will disconnect from group {0}, keep local todos and unsynced edits, and manage a new group alone. The old group still exists. Remaining devices may still sync with the lost device. A delayed handoff can still take effect there. Rebuild?',
    'group.rebuilt': 'New group created. This device is the only member. Verify previous members for migration or pair from empty directories.',
    'group.confirmLeave': 'Leave this group on this device? All contact stops. Local edits and history stay. The administrator’s roster is unchanged.',
    'group.add': 'Add device', 'group.title': 'Device group', 'group.loading': 'Loading…',
    'group.independent': 'Independent · local edits only',
    'group.previous': 'Previous group ended. Use a separate directory to join another group.',
    'group.pairing': 'Tailcat sync starts after membership checks.',
    'group.sync': 'Tailcat · {0}/{1} peers online',
    'pause.all': 'Pause all', 'pause.lift': 'Lift global pause', 'pause.global': 'All sync paused',
    'pause.stop': 'Pause', 'pause.resume': 'Resume', 'pause.device': '{0} device {1}',
    'group.paused': 'Paused individually', 'group.globalOnly': 'Global pause',
    'pause.help': 'Rosters still update. Other devices can relay edits. Individual pauses survive a global resume or re-pairing the same directory. Resume each device manually.',
    'pause.held': 'Saved. Global pause is still on.', 'pause.saved': 'Sync preferences saved.',
    'pause.error': 'Sync is paused. Resume it in Devices.',
    'group.members': 'Current members', 'group.adminLabel': 'Admin', 'group.memberLabel': 'Member',
    'group.online': 'Online', 'group.offline': 'Offline', 'group.disconnected': 'Not connected',
    'group.self': 'This device', 'group.conflict': 'Source conflict',
    'group.conflictHelp': 'Source conflict. Keep this directory. Join from an empty one.',
    'group.missingHistory': 'Awaiting records', 'group.handoffBlocked': 'Handoff conflict',
    'group.successionPending': 'Missing handoff records. Checking other devices automatically. Your pauses stay in effect.',
    'group.successionConflict': 'Trusted handoff records conflict. Sync stopped. Keep this directory and rebuild the group explicitly.',
    'group.waiting': 'Waiting for a verified peer. You can still edit locally.',
    'web.err.syncUnavailable': 'No sync peer is ready. Check pairing and network access.',
    'web.net.offline': 'local only', 'web.net.ready': 'Tailcat ready',
    'group.create': 'Create group and add a device', 'group.join': 'Join an existing group',
    'group.invite': 'Create one-time invitation', 'group.cancelInvite': 'Cancel unused invitations',
    'group.invitePlaceholder': 'Paste one-time invitation here',
    'group.inviteWarning': 'Sync includes edits made while apart. All lists, todos, deletions, machine information and relayed history merge both ways. Shared data cannot be recalled.',
    'group.invited': 'Invitation created. Send it through a private channel.',
    'group.inviteCancelled': 'Unused invitations cancelled.', 'group.joined': 'Joined. Sync starts after verification.',
    'group.err.invitation': 'The invitation is invalid or cannot be redeemed.',
    'group.err.used': 'This invitation was already redeemed.',
    'group.err.expired': 'This invitation has expired.',
    'group.err.cancelled': 'This invitation was cancelled.',
    'group.err.offline': 'Cannot reach the issuer or relay. Check the network and retry.',
    'group.pending': 'Join interrupted. Recover within 24 hours of redemption. If the issuer is unavailable, ask the administrator to check member {0} before pairing again.',
    'group.ackPending': 'Joined. Receipt confirmation is pending.',
    'group.recover': 'Recover join result', 'group.retryAck': 'Retry receipt confirmation',
    'group.recovered': 'Join result recovered.', 'group.ackDone': 'Receipt confirmed or no longer retained.',
    'group.discard': 'Discard pending application',
    'group.confirmDiscard': 'Stop recovery? The issuer may still list this device. Check registration with the administrator before pairing again.',
    'group.discarded': 'Recovery stopped. Check registration with the administrator.',
    'group.err.pending': 'The response was interrupted. Use the recovery action to retry.',
    'group.err.gone': 'No result available. After 24 hours, ask the administrator to check registration before pairing again.',
    'group.err.proof': 'Cannot verify the issuer or application. Check the original issuer and retry.',
    'group.err.grouped': 'This replica already has group history. Use an empty directory to join.',
    'group.err.notAdmin': 'Only the current administrator can invite, approve or remove devices.',
    'group.admin': 'This device · Administrator · Members {0}',
    'group.member': 'This device · Member · Members {0}',
    'group.roster': 'Group {0}\nRoster v{1} · Member {2}',
    'group.end': 'End group', 'group.confirm': 'End this group? Your local todos and history will be kept.',
    'group.accept': 'Confirm end', 'group.cancel': 'Cancel', 'group.cancelled': 'Cancelled. Group unchanged.',
    'group.created': 'Group created.', 'group.ended': 'Group ended. Local todos and history kept.',
    'group.changed': 'Group changed. Review the current roster.',
    'group.unavailable': 'Cannot verify group records or replica proof. Keep this directory. Check the records or join from an empty directory.',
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
    'web.nodes.sync': 'sync tunnel', 'web.nodes.verify': 'roster tunnel', 'web.nodes.candidates': 'public candidates',
    'web.list.untitled': 'Todo', 'web.empty.filtered': 'No matching todos',
    'web.empty.none': 'No todos here yet', 'web.empty.clearHint': 'Try clearing search or changing the filter',
    'web.empty.addHint': 'Press N to add one',
    'web.aria.complete': 'Complete {0}', 'web.aria.uncomplete': 'Mark incomplete {0}',
    'web.err.update': 'Update failed: {0}', 'web.empty.title': '(empty)',
    'web.prio.title': 'Set priority P0 (highest) – P3', 'web.aria.priority': 'Priority',
    'web.err.priority': 'Set priority failed: {0}', 'web.origin.title': 'Last edited by {0} · click for history',
    'web.origin.history': 'Operation history', 'web.origin.none': '(no changes for this item)', 'web.origin.time': 'time', 'web.origin.id': 'operation', 'web.origin.source': 'source', 'web.origin.addresses': 'addresses',
    'web.action.delete': 'Delete', 'web.aria.delete': 'Delete {0}',
    'web.err.delete': 'Delete failed: {0}',
    'web.footer.self': 'This device: ', 'web.footer.peers': 'peers: ',
    'web.footer.warnings': 'warnings: ',
    'web.footer.tz': 'Timezone', 'web.nodes.tz': 'Timezone',
    'web.aria.editTitle': 'Edit title', 'web.err.editTitle': 'Edit title failed: {0}',
    'web.msg.synced': 'Sync requested', 'web.err.sync': 'Sync failed: {0}',
    'web.msg.selectFirst': 'Select a todo first (J / K)',
    'web.err.generic': '{0} failed: {1}',
    'web.err.addTodo': 'Add todo failed: {0}', 'web.err.addList': 'Create list failed: {0}',
    'web.err.replica': 'The local server changed. Check the state directory and reopen tsdo web.',
    'web.label.update': 'Update',
  },
  zh: {
    'web.title': 'tsdo · 本地待办',
    'near.title': '附近设备', 'near.open': '开启配对窗口（5 分钟）', 'near.find': '查找附近设备',
    'near.choose': '选择管理设备上显示的临时编号，发起申请。发现设备不代表已获授权。',
    'near.empty': '未发现附近设备。请先开窗，或改用私密邀请。',
    'near.id': '窗口 {0} · 截至 {1}', 'near.wait': '请在要加入的设备上选择这个编号。',
    'near.compare': '请对照两屏，核对码不一致请取消。', 'near.pending': '等待管理设备批准。核对码不一致请取消。',
    'near.match': '两屏核对码一致', 'near.approve': '批准配对', 'near.approved': '已批准，等待对方完成加入。',
    'near.cancel': '取消附近配对', 'near.closed': '附近配对已关闭。', 'near.error': '窗口已关闭或无法连接。请重新查找，或改用私密邀请。',
    'near.busy': '已有申请正在办理。请核对两台设备。', 'near.mismatch': '核对码不一致，已关窗，未配对。',
    'near.unavailable': '附近发现不可用，请改用私密邀请。',
    'group.remove': '移除', 'group.removeTarget': '移除设备 {0}',
    'transfer.start': '转交管理权',
    'transfer.accept': '接任',
    'transfer.cancel': '取消转交',
    'transfer.decline': '拒绝接任',
    'transfer.preparing': '正在等待 {0} 接任。已暂停增删成员。',
    'transfer.offered': '{0} 希望把管理权交给本机。',
    'transfer.released': '已交出管理权，正在等待 {0} 的接任记录。请保留目录，重连后自动续办。',
    'transfer.accepted': '已同意接任，重新连接 {0} 后自动续办。',
    'transfer.declined': '已拒绝，正在等待 {0} 重连。',
    'transfer.confirm.start': '确认把管理权转交给 {0}？将关闭配对和迁移核验、作废未用邀请并冻结增删。交出后本机不能自行收回管理权。',
    'transfer.confirm.accept': '确认接替 {0}？接任后只有本机可管理成员，双方继续同步。重建组的迁移需重新核验。',
    'transfer.confirm.cancel': '确认取消向 {0} 转交管理权？旧邀请和请求仍然失效。',
    'transfer.confirm.decline': '确认拒绝 {0} 的转交请求？',
    'group.err.transfer_offline': '未能核实对方在线。请让双方联网后重试。',
    'group.replace': '替换', 'group.replaceTarget': '签发替换 {0} 的邀请',
    'group.confirmReplace': '确认签发替换 {0} 的私密邀请？兑换时旧身份失效，无需再次批准。',
    'group.issueReplacement': '签发替换邀请', 'group.replacementIssued': '已创建替换邀请，请私下发送给原设备。',
    'near.target': '这台设备要替换哪位成员？', 'near.ordinary': '不替换，普通配对',
    'near.replace': '批准替换', 'near.confirmReplace': '两屏核对码均为 {0}，确认批准替换并撤销旧身份 {1}？',
    'group.err.replace_target': '指定的旧身份已变化，或申请方并非原副本。请核对名单和原目录。',
    'group.confirmRemove': '确认移除成员 {0}？对方仍保留已收到的历史。其他成员收到新名单前仍可能与它同步。',
    'group.removed': '设备已从本组移除。', 'group.removedState': '已被移除',
    'group.removedHelp': '已停止组同步。仍可查看历史、离线编辑。',
    'group.removedAck': '已核实移除，尚未确认收到历史回执。',
    'group.unconfirmed': '无法连接，成员资格未确认。仍可离线编辑。',
    'group.noAck': '第 {0} 版移除尚未收到确认',
    'ack.title': '名单确认',
    'ack.event': '第 {1} 版移除 {0}',
    'ack.received': '已确认（第 {0} 版）',
    'ack.waiting': '尚未收到确认',
    'ack.none': '无需等待其他成员确认',
    'ack.hint': '尚未收到确认时，成员也可能已经执行了移除。',
    'group.leave': '本机退组', 'group.left': '已在本机退组，历史已保留。',
    'group.rejoin': '重新加入原组',
    'group.err.replace_required': '旧身份仍在名单中。请管理设备明确替换，或先移除旧身份再发新邀请。',
    'group.err.wrong_group': '此目录只能回到原组。请保留原目录，另用空目录加入其他组。',
    'group.err.replica_proof': '无法核实原副本证明。请保留原目录，另用空目录加入。',
    'group.leftHelp': '已在本机退组。重新配对可用新身份回到原组。加入其他组请使用空目录。',
    'group.rebuild': '重建组',
    "migration.title": "迁入重建组",
    "migration.open": "开启迁移核验",
    "migration.input": "粘贴私密迁移入口",
    "migration.apply": "核验前一组",
    "migration.approve": "批准迁移",
    "migration.confirm": "断开旧组并迁移",
    "migration.cancel": "取消迁移",
    "migration.share": "仅私下发给要迁移的设备。请在五分钟内核验并批准。",
    "migration.wait": "等待核验申请。刷新查看，或取消后重新开启入口。",
    "migration.review": "批准前，请在两台设备上核对以下标识。",
    "migration.ready": "请核对两端标识，待新管理设备批准后继续。",
    "migration.approved": "已批准，五分钟内请在原设备上确认迁移。",
    "migration.verifyBy": "请于 {0} 前批准。",
    "migration.redeemBy": "请于 {0} 前兑换。",
    "migration.received": "已获批准，请核对目标并在本机确认迁移。",
    "migration.selection": "旧组 {0}\n新组 {1}\n原成员 {2}",
    "migration.warning": "旧组仍存在。双方只能排除已知的移除。双向合并全部清单、待办、删除记录、离线修改、机器信息和转交历史。已交付的数据无法收回。",
    "migration.ask.approve": "批准此设备迁入新组？",
    "migration.ask.confirm": "先断开旧组，即使中断也不自动回连。确认迁移？",
    "migration.done": "已迁入重建组，按原暂停设置同步。",
    "migration.closed": "已关闭迁移核验，未迁移数据。",
    "migration.pending": "迁移未完成。旧组已断开，可离线编辑、续办原申请或在本机取消。结果过期后，请取消并重新核验。",
    "migration.resume": "续办迁移",
    "migration.cancelPending": "取消迁移并独立使用？新组可能仍列有本机。本机取消无法撤销新组已生效的授权。",
    "migration.stopped": "本机已取消迁移，不会自动连接任一组。",
    "migration.residual": "新组可能仍列有本机，待核对身份为 {0}。请新组管理设备核对、移除，或在结果过期后重新核验并指定替换。",
    "migration.detached": "旧组已断开。可用新的迁移入口重新核验。",
    "migration.target": "将替换的登记 {0}",
    "migration.replace": "替换这条登记",
    "migration.ask.replace": "仅替换这条登记并撤销原身份？",
    "migration.ask.retry": "确认按此登记替换并合并双方历史？",
    "api.group_migration_retained": "签发端仍保留此登记的结果。请联系管理设备核对，待结果过期后再重新核验。",
    "api.group_migration": "无法迁移或入口已失效。请核实组状态，重新开启核验。",
    "api.group_migration_proof": "无法核实直接前一组的原身份。请保留此目录，可另用空目录加入。",
    "api.group_migration_waiting": "请先在新管理设备上批准。",
    'group.confirmRebuild': '临时断网请先重连续办。仅在管理设备遗失或交接无法完成时重建。本机将断开组 {0}，保留本地待办和未同步修改，独自管理新组。旧组仍存在，未离开的成员仍可能与遗失设备同步，迟到的交接仍可在旧组生效。确认重建？',
    'group.rebuilt': '已重建组，本机是唯一成员。可核验前组成员并迁移，或另用空目录配对。',
    'group.confirmLeave': '确认在本机退组？将停止全部联系，保留本地修改和历史。管理设备的名单不变。',
    'group.add': '添加设备', 'group.title': '个人设备组', 'group.loading': '加载中…',
    'group.independent': '独立使用 · 仅本地编辑', 'group.previous': '原组已结束。加入其他组请使用独立目录。',
    'group.pairing': '核验双方成员身份后，Tailcat 会自动同步。',
    'group.sync': 'Tailcat · {0}/{1} 台对端在线',
    'pause.all': '暂停全部', 'pause.lift': '解除全局暂停', 'pause.global': '已全局暂停',
    'pause.stop': '暂停', 'pause.resume': '恢复', 'pause.device': '{0}设备 {1}',
    'group.paused': '逐台暂停', 'group.globalOnly': '全局暂停',
    'pause.help': '暂停不影响名单更新，其他设备仍可转交修改。解除全局暂停或原目录重配后，逐台暂停仍生效，可手动恢复。',
    'pause.held': '已保存。全局暂停仍生效。', 'pause.saved': '已保存同步设置。',
    'pause.error': '同步已暂停。可在设备页恢复。',
    'group.members': '当前成员', 'group.adminLabel': '管理设备', 'group.memberLabel': '普通成员',
    'group.online': '在线', 'group.offline': '离线', 'group.disconnected': '未连接',
    'group.self': '本机', 'group.conflict': '来源冲突',
    'group.conflictHelp': '来源冲突。请保留原目录，另用空目录加入。',
    'group.missingHistory': '待补齐交接记录', 'group.handoffBlocked': '交接冲突',
    'group.successionPending': '交接记录不完整，正在向组内设备补齐。核验通过后自动解除阻塞，保留原有暂停。',
    'group.successionConflict': '可信交接记录冲突，同步已停止。保留目录，手动重建组。',
    'group.waiting': '等待与对端核验身份，仍可本地编辑。',
    'web.err.syncUnavailable': '暂无可同步的设备，请检查配对和网络。仍可本地编辑。',
    'web.net.offline': '仅本机', 'web.net.ready': 'Tailcat 已就绪',
    'group.create': '创建组并添加设备', 'group.join': '加入已有组',
    'group.invite': '创建一次性邀请', 'group.cancelInvite': '取消未使用的邀请',
    'group.invitePlaceholder': '在此粘贴一次性邀请',
    'group.inviteWarning': '双向合并全部清单、待办、删除记录、转交历史和机器信息，包括离组期间的修改。已交付的数据无法收回。',
    'group.invited': '邀请已创建，请通过私密渠道发送。',
    'group.inviteCancelled': '未使用的邀请已取消。', 'group.joined': '已入组，核验后自动同步。',
    'group.err.invitation': '邀请无效或无法兑换。',
    'group.err.used': '邀请已经兑换过。',
    'group.err.expired': '邀请已过期。',
    'group.err.cancelled': '邀请已取消。',
    'group.err.offline': '无法连接签发设备或中继，请检查网络后重试。',
    'group.pending': '加入中断，请在兑换成功后 24 小时内取回结果。签发端不可达时，请管理设备核对成员 {0} 后再重配。',
    'group.ackPending': '已加入，尚未确认收到结果。',
    'group.recover': '取回入组结果', 'group.retryAck': '重试收件确认',
    'group.recovered': '已取回入组结果。', 'group.ackDone': '收件已确认或结果已清理。',
    'group.discard': '放弃本次申请',
    'group.confirmDiscard': '停止取回？对方可能仍登记了本机，请联系管理设备核对登记后再重配。',
    'group.discarded': '已停止取回，请联系管理设备核对登记。',
    'group.err.pending': '响应中断，请重试取回或确认。',
    'group.err.gone': '无可取回的结果。超过 24 小时请联系管理设备核对登记后再重配。',
    'group.err.proof': '无法核实签发设备或本次申请，请核对原签发设备后重试。',
    'group.err.grouped': '此副本已有组历史，请使用独立目录加入。',
    'group.err.notAdmin': '只有现任管理设备可以签发邀请、批准配对或移除设备。',
    'group.admin': '本机 · 管理设备 · {0} 名成员', 'group.member': '本机 · 普通成员 · {0} 名成员', 'group.roster': '组 {0}\n名单第 {1} 版 · 成员 {2}',
    'group.end': '结束组', 'group.confirm': '确认结束该组？将保留本地待办和历史。',
    'group.accept': '确认结束', 'group.cancel': '取消', 'group.cancelled': '已取消，组未变更。',
    'group.created': '已创建组。', 'group.ended': '组已结束，已保留本地待办和历史。',
    'group.changed': '组已变更，请核对当前名单。',
    'group.unavailable': '无法核实组记录或原副本证明。请保留原目录，检查记录或另用空目录加入。',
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
    'web.nodes.sync': '同步隧道', 'web.nodes.verify': '名单验证隧道', 'web.nodes.candidates': '公网候选地址',
    'web.list.untitled': 'Todo', 'web.empty.filtered': '没有匹配的待办',
    'web.empty.none': '这里还没有待办', 'web.empty.clearHint': '试试清除搜索或切换筛选',
    'web.empty.addHint': '按 N 新建一条',
    'web.aria.complete': '完成 {0}', 'web.aria.uncomplete': '取消完成 {0}',
    'web.err.update': '更新失败：{0}', 'web.empty.title': '（空）',
    'web.prio.title': '设置优先级 P0（最高）– P3', 'web.aria.priority': '优先级',
    'web.err.priority': '更新优先级失败：{0}', 'web.origin.title': '最后修改来自 {0} · 点击查看历史',
    'web.origin.history': '操作历史', 'web.origin.none': '（该项暂无操作）', 'web.origin.time': '时间', 'web.origin.id': '操作', 'web.origin.source': '来源', 'web.origin.addresses': '地址',
    'web.action.delete': '删除', 'web.aria.delete': '删除 {0}',
    'web.err.delete': '删除失败：{0}',
    'web.footer.self': '本机：', 'web.footer.peers': '对端：',
    'web.footer.warnings': 'warnings: ',
    'web.footer.tz': '时区', 'web.nodes.tz': '时区',
    'web.aria.editTitle': '编辑标题', 'web.err.editTitle': '修改标题失败：{0}',
    'web.msg.synced': '已请求同步', 'web.err.sync': '同步失败：{0}',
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
    if (deviceDialog.open) renderDeviceSync();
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

async function openOriginHistory(target, label) {
  const dlg = $('#origin-dialog');
  const title = $('#origin-title');
  const body = $('#origin-body');
  title.textContent = tr('web.origin.history') + (label ? ' · ' + label : '');
  body.replaceChildren();
  const loading = document.createElement('div');
  loading.className = 'meta';
  loading.textContent = tr('tui.status.loading');
  body.append(loading);
  dlg.showModal();
  try {
    const page = await api('/origins?target=' + encodeURIComponent(target));
    body.replaceChildren();
    if (!page.entries || !page.entries.length) {
      const empty = document.createElement('div');
      empty.className = 'meta';
      empty.textContent = tr('web.origin.none');
      body.append(empty);
      return;
    }
    for (const e of page.entries) {
      const row = document.createElement('div');
      row.className = 'origin-history-row';
      const dt = new Date(e.wall || 0);
      const stamp = isNaN(dt.getTime()) ? String(e.wall || '') : formatLocal(dt.toISOString());
      const host = e.hostname || e.node || '';
      const details = [host, e.platform, e.username && ('user:' + e.username), e.account,
        ...(e.ips || []), e.sync_ip && (tr('web.nodes.sync') + ': ' + e.sync_ip),
        e.verify_ip && (tr('web.nodes.verify') + ': ' + e.verify_ip),
        e.candidates && e.candidates.length && (tr('web.nodes.candidates') + ': ' + e.candidates.join(', '))].filter(Boolean);
      row.textContent = stamp + ' · ' + e.id + ' · ' + details.join(' · ');
      body.append(row);
    }
  } catch (err) {
    body.replaceChildren();
    const failed = document.createElement('div');
    failed.className = 'meta';
    failed.textContent = err.message;
    body.append(failed);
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
    host.textContent = originLabel(n) + (isSelf ? tr('web.nodes.self') : '');
    const meta = document.createElement('div');
    meta.className = 'meta';
    const parts = [n.ips && n.ips[0], n.account, n.platform, n.username && ('user:' + n.username)];
    if (n.sync_ip) parts.push(tr('web.nodes.sync') + ': ' + n.sync_ip);
    if (n.verify_ip) parts.push(tr('web.nodes.verify') + ': ' + n.verify_ip);
    if (n.candidates && n.candidates.length) parts.push(tr('web.nodes.candidates') + ': ' + n.candidates.join(', '));
    const peers = (state.sync && state.sync.peers) || [];
    const peer = peers.find((p) => p.node === n.node);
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
      const label = info ? originLabel(info) : targetNode;
      const origin = document.createElement('span');
      origin.className = 'origin';
      origin.textContent = '~' + label;
      origin.title = tr('web.origin.title', label);
      origin.tabIndex = 0;
      origin.setAttribute('role', 'button');
      origin.onclick = (e) => { e.stopPropagation(); openOriginHistory(t.id, label); };
      origin.onkeydown = (e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); e.stopPropagation(); openOriginHistory(t.id, label); } };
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
  const selfParts = [net.hostname, tr(net.state === 'ready' ? 'web.net.ready' : 'web.net.offline')];
  if (sn) {
    if (sn.ips && sn.ips.length) selfParts.push(sn.ips[0]);
    if (sn.account) selfParts.push(sn.account);
    if (sn.platform) selfParts.push(sn.platform);
    if (sn.username) selfParts.push('user:' + sn.username);
    if (sn.sync_ip) selfParts.push(tr('web.nodes.sync') + ': ' + sn.sync_ip);
    if (sn.verify_ip) selfParts.push(tr('web.nodes.verify') + ': ' + sn.verify_ip);
    if (sn.candidates && sn.candidates.length) selfParts.push(tr('web.nodes.candidates') + ': ' + sn.candidates.join(', '));
  }
  const peers = (state.sync && state.sync.peers) || [];
  const online = peers.filter((p) => p.online).length;
  const peerDetail = peers
    .map((p) => p.node + (p.paused ? ' ' + tr('group.paused') : rttLabel(p) ? ' ' + rttLabel(p) : ''))
    .join(' · ');
  const span1 = document.createElement('span');
  span1.textContent = tr('web.footer.self') + selfParts.filter(Boolean).join(' · ');
  const span2 = document.createElement('span');
  span2.textContent = state.sync?.paused_all ? tr('pause.global') : tr('web.footer.peers') + online + '/' + peers.length + (peerDetail ? ' (' + peerDetail + ')' : '');
  const spanTz = document.createElement('span');
  spanTz.textContent = tr('web.footer.tz') + ': ' + TZ;
  footer.append(span1, span2, spanTz);
  if (peers.some((p) => p.last_error === 'source_conflict')) {
    const warning = document.createElement('span');
    warning.className = 'source-conflict';
    warning.textContent = tr('group.conflictHelp');
    footer.prepend(warning);
  }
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
    const message = e.message === 'sync_paused' ? tr('pause.error') :
      ['source_conflict', 'group_succession_conflict', 'group_succession_pending'].includes(e.message) ? tr(groupNoticeForError(e)) :
      e.message === 'sync_unavailable' ? tr('web.err.syncUnavailable') : tr('web.err.sync', e.message);
    showToast(message, 'error');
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
let confirmTarget = null;
let deviceNotice = '';
let deviceSaving = false;
let deviceRevision = 0;
let deviceInviteToken = '';
let nearbyTargets = null;
let comparedRequest = null;

function renderNearby(g, admin, canApply) {
  const w = g?.nearby;
  const canApprove = admin && !!w?.code && !w.approved;
  const key = canApprove ? [w.id, w.request, w.code].join('/') : null;
  const target = $('#nearby-target');
  const choices = canApprove ? g.members.filter(m => m.role === 'member') : [];
  $('#nearby-replacement').hidden = choices.length === 0;
  const options = [new Option(tr('near.ordinary'), '')];
  for (const m of choices) options.push(new Option(memberLabel(g, m.id) + ' · ' + m.node, m.id));
  const previous = key === comparedRequest ? target.value : '';
  if (target.options.length !== options.length ||
      options.some((o, i) => o.value !== target.options[i].value || o.text !== target.options[i].text)) {
    target.replaceChildren(...options);
  }
  target.value = previous;
  target.disabled = deviceSaving || instanceChanged;
  if (key !== comparedRequest || target.value !== previous) $('#nearby-match').checked = false;
  comparedRequest = key;
  $('#nearby-approve').textContent = tr(target.value ? 'near.replace' : 'near.approve');
  $('#nearby').hidden = !!confirmTarget || !(admin || canApply || w);
  $('#nearby-open').hidden = !admin || !!w;
  $('#nearby-find').hidden = !canApply || !!w;
  $('#nearby-cancel').hidden = !w;
  $('#nearby-check').hidden = $('#nearby-approve').hidden = !canApprove;
  $('#nearby-approve').disabled = !canApprove || !$('#nearby-match').checked || deviceSaving || instanceChanged;
  $('#nearby-id').hidden = !w;
  $('#nearby-id').textContent = w ? tr('near.id', w.id.slice(0, 12), new Date(w.expires_at).toLocaleTimeString(jsLang)) : '';
  $('#nearby-code').hidden = !w?.code || w.approved;
  $('#nearby-code').textContent = w?.code || '';
  const note = w?.approved ? 'near.approved' : w?.code ? (admin ? 'near.compare' : 'near.pending') :
    w ? 'near.wait' : nearbyTargets ? (nearbyTargets.length ? 'near.choose' : 'near.empty') : '';
  $('#nearby-note').hidden = !note;
  $('#nearby-note').textContent = note ? tr(note) : '';
  const results = $('#nearby-results');
  results.replaceChildren();
  if (canApply && !w) for (const id of nearbyTargets || []) {
    const btn = document.createElement('button');
    btn.type = 'button';
    btn.disabled = deviceSaving || instanceChanged;
    btn.textContent = id.slice(0, 12);
    btn.setAttribute('aria-describedby', 'device-warning nearby-note');
    btn.onclick = () => nearbyAction('nearby/apply', { id, confirm: true });
    results.append(btn);
  }
}

async function nearbyAction(action, body) {
  if (deviceSaving || instanceChanged || confirmTarget) return;
  ++deviceRevision;
  deviceSaving = true;
  deviceNotice = '';
  nearbyTargets = null;
  renderDevices();
  try {
    const value = await api('/group/' + action, json('POST', body));
    if (action === 'nearby/browse') nearbyTargets = value;
    else acceptGroup(value);
    if (action === 'nearby/cancel') deviceNotice = 'near.closed';
  } catch (err) {
    deviceNotice = groupNoticeForError(err);
  } finally {
    deviceSaving = false;
    renderDevices();
    refreshDevices();
  }
}

$('#nearby-find').onclick = () => nearbyAction('nearby/browse', {});
$('#nearby-open').onclick = () => nearbyAction('nearby/open', { id: deviceGroup.id, version: deviceGroup.version });
$('#nearby-match').onchange = () => renderDevices();
$('#nearby-target').onchange = () => {
  $('#nearby-match').checked = false;
  renderDevices();
};
$('#nearby-approve').onclick = () => {
  const w = deviceGroup?.nearby;
  if (w && $('#nearby-match').checked && comparedRequest === [w.id, w.request, w.code].join('/')) {
    const target = $('#nearby-target').value;
    if (target) confirmDevice(deviceGroup, 'approve-replacement', target, memberLabel(deviceGroup, target));
    else nearbyAction('approve', { id: w.id, request: w.request, code: w.code, confirm: true });
  }
};
$('#nearby-cancel').onclick = () => {
  const w = deviceGroup.nearby;
  nearbyAction('nearby/cancel', { id: w.id, request: w.request || '' });
};


function originLabel(n) {
  return n.hostname ? n.node + ' · ' + n.hostname : n.node;
}

async function setPause(shown, target, paused) {
  if (deviceSaving || instanceChanged || confirmTarget) return;
  ++deviceRevision;
  deviceSaving = true;
  deviceNotice = '';
  renderDevices();
  try {
    const g = await api('/group/pause', json('POST', {
      id: shown.id, version: shown.version, target, paused,
    }));
    acceptGroup(g);
    deviceNotice = target !== 'all' && g.paused_all ? 'pause.held' : 'pause.saved';
  } catch (err) {
    deviceNotice = groupNoticeForError(err);
  } finally {
    deviceSaving = false;
    renderDevices();
    const btn = target === 'all' ? $('#pause-all') :
      Array.from(document.querySelectorAll('[data-pause]')).find((b) => b.dataset.pause === target);
    btn?.focus({ preventScroll: true });
    refreshDevices();
    scheduleLoad();
  }
}

function memberLabel(group, id) {
  const ids = [...group.members.map((m) => m.id), ...(group.removals || []).map((x) => x.member_id)];
  let n = 8;
  while (n < id.length && ids.some((other) => other !== id && other.startsWith(id.slice(0, n)))) n++;
  return id.slice(0, n);
}

function renderRemovals(group) {
  const section = $('#device-removals');
  const list = section.querySelector('div');
  const events = group?.role === 'admin' ? group.removals || [] : [];
  section.hidden = !events.length || !!confirmTarget;
  // Reuse the disclosure controls so a sync refresh preserves focus and
  // the reader's choice of expanded events.
  const existing = new Map(Array.from(list.children, (item) => [item.dataset.member, item]));
  for (const event of events) {
    let item = existing.get(event.member_id);
    if (!item) {
      item = document.createElement('details');
      item.dataset.member = event.member_id;
      item.open = event === events.at(-1);
      item.append(document.createElement('summary'), document.createElement('ul'));
      list.prepend(item);
    }
    existing.delete(event.member_id);
    const rows = event.confirmations;
    const summary = item.querySelector('summary');
    summary.textContent = tr('ack.event', memberLabel(group, event.member_id), event.version);
    if (rows.length) {
      const total = document.createElement('span');
      total.className = 'total';
      total.textContent = ' (' + rows.filter((c) => c.version).length + '/' + rows.length + ')';
      summary.append(total);
    }
    const members = item.querySelector('ul');
    members.replaceChildren();
    if (!rows.length) {
      const empty = document.createElement('li');
      empty.textContent = tr('ack.none');
      members.append(empty);
    }
    for (const c of rows) {
      const row = document.createElement('li');
      const label = document.createElement('span');
      label.className = 'identity mono';
      label.textContent = memberLabel(group, c.member_id);
      const status = document.createElement('span');
      status.textContent = c.version ? tr('ack.received', c.version) : tr('ack.waiting');
      if (c.version) status.className = 'confirmed';
      row.append(label, status);
      members.append(row);
    }
  }
  for (const item of existing.values()) item.remove();
}

function successionNotice(g) {
  return g?.succession_conflict ? 'group.successionConflict' : g?.succession_pending ? 'group.successionPending' : '';
}

function renderDeviceSync() {
  const g = deviceGroup;
  const members = g?.members || [];
  const peers = new Map((state.sync?.peers || []).map((p) => [p.member_id, p]));
  const origins = state.nodes?.nodes || [];
  const memberList = $('#device-members ul');
  const originList = $('#device-origins ul');
  const focused = document.activeElement?.dataset;
  const access = g?.state === 'removed' ? 'group.removedHelp' :
    g?.role === 'member' && !successionNotice(g) && state.sync?.membership_unconfirmed ? 'group.unconfirmed' : '';
  $('#device-access').hidden = !access || !!confirmTarget;
  $('#device-access').textContent = access ? tr(access) : '';
  const toggleAll = $('#pause-all');
  toggleAll.textContent = tr(g?.paused_all ? 'pause.lift' : 'pause.all');
  toggleAll.onclick = () => setPause(g, 'all', !g.paused_all);
  memberList.replaceChildren();
  originList.replaceChildren();
  let online = 0;
  let conflict = false;
  for (const m of members) {
    const peer = peers.get(m.id);
    const self = m.id === g.member_id;
    const origin = self ? state.nodes?.self : origins.find((n) => n.node === m.node);
    const row = document.createElement('li');
    const id = document.createElement('span');
    id.className = 'identity';
    id.textContent = origin?.hostname || m.node;
    const note = document.createElement('span');
    note.className = 'mono';
    const role = tr(m.role === 'admin' ? 'group.adminLabel' : 'group.memberLabel');
    const short = memberLabel(g, m.id);
    note.textContent = [role, short, m.unconfirmed && tr('group.noAck', g.last_removal), origin?.hostname && m.node].filter(Boolean).join(' · ');
    id.append(note);
    const contact = document.createElement('span');
    const status = self ? 'self' : g.succession_conflict ? 'handoffBlocked' : m.succession_pending ? 'missingHistory' :
      m.paused ? 'paused' : g.paused_all ? 'globalOnly' :
      peer?.last_error === 'source_conflict' ? 'conflict' :
      peer?.online ? 'online' : peer?.last_ok ? 'offline' : 'disconnected';
    if (status === 'online') online++;
    if (peer?.last_error === 'source_conflict') conflict = true;
    contact.className = 'contact ' + status;
    contact.textContent = tr('group.' + status) + (m.paused && status !== 'paused' ? ' · ' + tr('group.paused') : '');
    const actions = document.createElement('span');
    actions.className = 'device-actions';
    actions.append(contact);
    if (!self) {
      const btn = document.createElement('button');
      btn.type = 'button';
      btn.dataset.pause = m.id;
      btn.textContent = tr(m.paused ? 'pause.resume' : 'pause.stop');
      btn.setAttribute('aria-label', tr('pause.device', btn.textContent, short));
      btn.setAttribute('aria-describedby', 'pause-help');
      btn.disabled = deviceSaving || instanceChanged;
      btn.onclick = () => setPause(g, m.id, !m.paused);
      actions.append(btn);
      if (g.role === 'admin' && !g.transfer && !successionNotice(g) && m.role === 'member') {
        const transfer = document.createElement('button');
        transfer.type = 'button';
        transfer.dataset.transfer = m.id;
        transfer.textContent = tr('transfer.start');
        transfer.setAttribute('aria-label', transfer.textContent + ' · ' + short);
        transfer.onclick = () => confirmDevice(g, 'transfer.start', m.id, short);
        actions.append(transfer);
        const replace = document.createElement('button');
        replace.type = 'button';
        replace.dataset.replace = m.id;
        replace.textContent = tr('group.replace');
        replace.setAttribute('aria-label', tr('group.replaceTarget', short));
        replace.disabled = deviceSaving || instanceChanged;
        replace.onclick = () => confirmDevice(g, 'replace', m.id, short);
        actions.append(replace);
        const remove = document.createElement('button');
        remove.type = 'button';
        remove.dataset.remove = m.id;
        remove.textContent = tr('group.remove');
        remove.setAttribute('aria-label', tr('group.removeTarget', short));
        remove.disabled = deviceSaving || instanceChanged;
        remove.onclick = () => confirmDevice(g, 'remove', m.id, short);
        actions.append(remove);
      }
    }
    row.append(id, actions);
    memberList.append(row);
    if (focused?.pause === m.id) actions.querySelector('[data-pause]')?.focus({ preventScroll: true });
    if (focused?.transfer === m.id) actions.querySelector('[data-transfer]')?.focus({ preventScroll: true });
    if (focused?.replace === m.id) actions.querySelector('[data-replace]')?.focus({ preventScroll: true });
    if (focused?.remove === m.id) actions.querySelector('[data-remove]')?.focus({ preventScroll: true });
  }
  for (const origin of origins) {
    const row = document.createElement('li');
    const label = document.createElement('span');
    label.className = 'identity';
    label.textContent = originLabel(origin);
    row.append(label);
    originList.append(row);
  }
  $('#device-members').hidden = !members.length || !!confirmTarget;
  renderRemovals(g);
  $('#device-origins').hidden = !members.length || !origins.length || !!confirmTarget;
  const notice = successionNotice(g);
  $('#device-succession').hidden = !notice;
  $('#device-succession').textContent = notice ? tr(notice) : '';
  $('#device-conflict').hidden = !conflict;
  const count = members.length - 1;
  const waiting = !access && !online && !conflict && !notice && members.some((m) => m.id !== g.member_id && !m.paused);
  $('#device-pairing').textContent = g?.paused_all ? tr('pause.global') : count > 0
    ? tr('group.sync', online, count) + (waiting ? ' · ' + tr('group.waiting') : '')
    : tr('group.pairing');
}

function canPair(g) {
  return !g?.pending_join && !g?.migration && !g?.nearby && !g?.rejoin_blocked &&
    (g?.state === 'removed' || (g?.state === 'independent' && (!g.previous_group || g.left)));
}

let enteringMigration = false;
function clearMigrationInput() {
  enteringMigration = false;
  $('#migration-entry').value = '';
}

function migrationSelection(m) {
  const lines = [tr('migration.selection', m.source, m.target, m.member)];
  if (m.replace) lines.push(tr('migration.target', m.replace));
  return lines.join('\n');
}

function renderMigration(g) {
  const m = g?.migration;
  const host = !!g?.can_host_migration;
  const entry = $('#migration-entry');
  $('#migration').hidden = !!confirmTarget || !!g?.nearby || !(host || g?.can_migrate);
  $('#migration-open').hidden = !host || !!m;
  $('#migration-input').hidden = host || !!m || enteringMigration;
  $('#migration-apply').hidden = !enteringMigration;
  $('#migration-cancel').hidden = !m && !enteringMigration;
  $('#migration-review').hidden = !m?.request || (host && m.approved);
  $('#migration-review').textContent = tr(host ? (m?.replace ? 'migration.replace' : 'migration.approve') : 'migration.confirm');
  $('#migration-selection').hidden = !m?.request;
  $('#migration-selection').textContent = m?.request ? migrationSelection(m) : '';
  entry.readOnly = host;
  entry.hidden = !(enteringMigration || (host && m && !m.request && entry.value));
  const note = enteringMigration ? 'migration.input' : !m ? '' : m.approved ? (host ? 'migration.approved' : 'migration.received') :
    m.request ? (host ? 'migration.review' : 'migration.ready') : entry.value ? 'migration.share' : 'migration.wait';
  $('#migration-note').hidden = !note;
  const deadline = m ? tr(m.approved ? 'migration.redeemBy' : 'migration.verifyBy', new Date(m.expires_at).toLocaleTimeString(jsLang)) : '';
  $('#migration-note').textContent = note ? [tr(note), deadline].filter(Boolean).join(' ') : '';
}

async function changeMigration(step) {
  const g = deviceGroup;
  if (!g || deviceSaving || instanceChanged) return;
  const m = g.migration;
  const entry = $('#migration-entry');
  let body = { id: g.id, version: g.version };
  if (step === 'apply') {
    body = { ...body, member_id: g.member_id, entry: entry.value.trim() };
  } else if (step !== 'open') {
    if (!m || (step !== 'cancel' && confirmTarget?.action !== 'migration.' + step)) return;
    const shown = step === 'cancel' ? m : confirmTarget.migration;
    body = { id: shown.id, request: shown.request || '' };
    if (step !== 'cancel') {
      body.confirm = true;
      if (shown.replace) body.replace = shown.replace;
    }
  }
  ++deviceRevision;
  deviceSaving = true;
  confirmTarget = null;
  deviceNotice = '';
  clearMigrationInput();
  renderDevices();
  try {
    const response = await api('/group/migration/' + step, json('POST', body));
    if (step === 'open') {
      const current = await api('/group');
      if (!deviceDialog.open) return;
      acceptGroup(current);
      if (current.migration && !current.migration.request && current.migration.expires_at === response.expires_at) {
        entry.value = response.token;
      }
    } else {
      acceptGroup(response);
      if (step === 'confirm' && response.state === 'active') deviceNotice = 'migration.done';
      if (step === 'cancel') deviceNotice = 'migration.closed';
    }
  } catch (err) {
    deviceNotice = groupNoticeForError(err);
  } finally {
    deviceSaving = false;
    renderDevices();
    if (!entry.hidden) entry.focus();
    refreshDevices();
  }
}

function renderDevices() {
  renderDeviceSync();
  const g = deviceGroup;
  const independent = g?.state === 'independent';
  const pending = !!g?.pending_join;
  const canStart = independent && !pending && !g.nearby && !g.migration;
  const pair = canPair(g);
  const active = g?.state === 'active';
  const transfer = g?.transfer;
  const admin = active && !transfer && !successionNotice(g) && g.role === 'admin';
  const panel = $('#device-transfer');
  panel.hidden = !transfer || !!confirmTarget;
  if (transfer) {
    const label = memberLabel(g, transfer.peer);
    $('#transfer-state').textContent = tr('transfer.' + transfer.phase, label);
    for (const button of panel.querySelectorAll('button')) {
      const step = button.dataset.step;
      button.hidden = !!successionNotice(g) || transfer.phase !== (step === 'cancel' ? 'preparing' : 'offered');
      button.onclick = () => confirmDevice(g, 'transfer.' + step, transfer.peer, label);
    }
  }
  const removed = g?.state === 'removed';
  const canLeave = removed || (active && !transfer && !g.succession_conflict && g.role === 'member');
  const canEnd = admin && g.members?.length === 1 &&
    g.members[0].id === g.member_id;
  $('#device-title').textContent = tr(active || removed ? 'group.title' : 'group.add');
  $('#device-state').textContent = !g ? tr('group.loading') :
    removed ? tr('group.removedState') : independent ? tr('group.independent') :
    active && g.role === 'admin' && transfer?.phase !== 'released' ? tr('group.admin', g.members.length) :
    active ? tr('group.member', g.members.length) : tr('group.unavailable');
  $('#device-roster').hidden = !active;
  $('#device-roster').textContent = active ?
    tr('group.roster', g.id, g.version, g.member_id.slice(0, 8)) : '';
  $('#device-previous').hidden = pending || !(g?.previous_group || g?.rejoin_blocked);
  $('#device-previous').textContent = g?.rejoin_blocked ? tr('group.conflictHelp') :
    g?.migration_residual ? tr('migration.residual', g.migration_residual) :
    tr(g?.can_migrate ? 'migration.detached' : g?.left ? 'group.leftHelp' : 'group.previous');
  $('#device-pending').hidden = !pending && !g?.ack_pending;
  $('#device-pending').textContent = g?.migration_pending ? tr('migration.pending') : pending ? tr('group.pending', g.pending_join.slice(0, 8)) : tr(removed ? 'group.removedAck' : 'group.ackPending');
  $('#device-recover').hidden = (!pending && !g?.ack_pending) || !!confirmTarget;
  $('#device-recover').textContent = tr(g?.migration_pending ? 'migration.resume' : pending ? 'group.recover' : 'group.retryAck');
  const discard = g?.migration_pending ? 'migration.cancel' : 'group.discard';
  $('#device-discard').textContent = tr(discard);
  $('#device-discard').hidden = !pending || !!confirmTarget;
  const action = confirmTarget?.action;
  const moving = action?.startsWith('migration.');
  const replacing = moving && !!confirmTarget.migration.replace;
  const question = replacing ? (action === 'migration.approve' ? 'replace' : 'retry') : action?.slice('migration.'.length);
  const transferStep = action?.startsWith('transfer.') ? action.slice('transfer.'.length) : '';
  $('#device-confirm-text').textContent = moving ?
    [migrationSelection(confirmTarget.migration), tr('migration.warning'), tr('migration.ask.' + question)].join('\n\n') :
    transferStep ? tr('transfer.confirm.' + transferStep, confirmTarget.label) :
    action === 'rebuild' ? tr('group.confirmRebuild', confirmTarget.id) :
    action === 'replace' ? tr('group.confirmReplace', confirmTarget.label) :
    action === 'approve-replacement' ? tr('near.confirmReplace', confirmTarget.nearby.code, confirmTarget.label) :
    action === 'remove' ? tr('group.confirmRemove', confirmTarget.label) :
    tr(action === 'leave' ? 'group.confirmLeave' : g?.migration_pending ? 'migration.cancelPending' : pending ? 'group.confirmDiscard' : 'group.confirm');
  $('#device-accept').textContent = tr(replacing && action === 'migration.approve' ? 'migration.replace' : moving || transferStep ? action : action === 'replace' ? 'group.issueReplacement' :
    action === 'approve-replacement' ? 'near.replace' : action === 'remove' ? 'group.remove' :
    action === 'rebuild' ? 'group.rebuild' : action === 'leave' ? 'group.leave' : pending ? discard : 'group.accept');
  $('#device-rebuild').hidden = !active || !g.rebuild_revision || !!g.nearby || !!confirmTarget;
  $('#device-leave').hidden = !canLeave || !!g?.nearby || !!confirmTarget;
  $('#device-pairing').hidden = !(pair || active) || !!confirmTarget;
  $('#device-warning').hidden = !(pair || admin || g?.nearby) ||
    (!!confirmTarget && action !== 'replace' && action !== 'approve-replacement');
  $('#device-invitation').readOnly = admin;
  $('#device-invitation').hidden = !(pair || (admin && deviceInviteToken)) || !!confirmTarget;
  $('#device-create').hidden = !canStart;
  $('#device-join').hidden = !pair || !!confirmTarget;
  $('#device-join').textContent = tr(g?.left || removed ? 'group.rejoin' : 'group.join');
  $('#device-invite').hidden = !admin || !!confirmTarget;
  $('#device-cancel-invite').hidden = !admin || !!confirmTarget;
  $('#device-end').hidden = !canEnd || !!confirmTarget;
  $('#device-confirm').hidden = !confirmTarget;
  $('#device-retry').hidden = canStart || canEnd || !g || !!confirmTarget;
  const pauseNotice = deviceNotice.startsWith('pause.');
  $('#pause-notice').textContent = pauseNotice ? tr(deviceNotice) : '';
  $('#device-notice').textContent = deviceNotice && !pauseNotice ? tr(deviceNotice) : '';
  for (const btn of deviceDialog.querySelectorAll('button')) {
    btn.disabled = deviceSaving || instanceChanged && btn.id !== 'device-close';
  }
  renderMigration(g);
  renderNearby(g, admin && !g?.migration, pair);
}

function groupNoticeForError(error) {
  if (instanceChanged) return 'web.err.replica';
  const code = error && error.message;
  if (code === 'group_changed' || code === 'group_exists') return 'group.changed';
  return ({
    group_migration: 'api.group_migration', group_migration_waiting: 'api.group_migration_waiting',
    group_migration_proof: 'api.group_migration_proof', group_migration_retained: 'api.group_migration_retained',
    group_save: 'group.retryHint', group_unavailable: 'group.unavailable', nearby_closed: 'near.error', nearby_busy: 'near.busy', nearby_mismatch: 'near.mismatch',
    nearby_unavailable: 'near.unavailable',
    source_conflict: 'group.conflictHelp',
    group_succession_pending: 'group.successionPending',
    group_succession_conflict: 'group.successionConflict',
    group_join_pending: 'group.err.pending',
    group_join_changed: 'group.changed',
    group_result_gone: 'group.err.gone',
    group_result_proof: 'group.err.proof',
    group_invitation: 'group.err.invitation',
    group_invitation_used: 'group.err.used',
    group_invitation_expired: 'group.err.expired',
    group_invitation_cancelled: 'group.err.cancelled',
    group_invitation_offline: 'group.err.offline',
    group_already_grouped: 'group.err.grouped',
    group_wrong_group: 'group.err.wrong_group',
    group_replica_proof: 'group.err.replica_proof',
    group_transfer_offline: 'group.err.transfer_offline',
    group_replace_required: 'group.err.replace_required',
    group_replace_target: 'group.err.replace_target',
    group_not_admin: 'group.err.notAdmin',
  })[code] || 'group.retryHint';
}

function acceptGroup(g) {
  if (g.id !== deviceGroup?.id || g.member_id !== deviceGroup?.member_id || g.migration?.request ||
      deviceGroup?.migration?.id !== g.migration?.id || (!g.can_migrate && !g.can_host_migration)) {
    clearMigrationInput();
  }
  if (confirmTarget?.action.startsWith('migration.') && (!g.migration || (g.can_host_migration && g.migration.approved) ||
      g.migration.id !== confirmTarget.migration.id || g.migration.request !== confirmTarget.migration.request ||
      g.migration.replace !== confirmTarget.migration.replace)) {
    confirmTarget = null;
    deviceNotice = 'group.changed';
  }
  if (deviceGroup?.nearby && !g.nearby && !deviceSaving && g.state !== 'unavailable') {
    deviceNotice = g.state === 'active' && deviceGroup.state !== 'active' ? 'group.joined' : 'near.closed';
  }
  if (g.nearby_error && !g.pending_join && !deviceNotice.startsWith('group.err.')) {
    deviceNotice = groupNoticeForError({ message: g.nearby_error });
  }
  if (!canPair(g)) nearbyTargets = null;
  const transferChanged = (a, b) => a?.rebuild_revision !== b?.rebuild_revision || successionNotice(a) !== successionNotice(b) ||
    a?.transfer?.id !== b?.transfer?.id || a?.transfer?.phase !== b?.transfer?.phase;
  if (deviceGroup && (transferChanged(g, deviceGroup) || g.id !== deviceGroup.id || g.version !== deviceGroup.version || g.pending_join !== deviceGroup.pending_join)) {
    deviceInviteToken = '';
    $('#device-invitation').value = '';
  }
  const staleApproval = confirmTarget?.action === 'approve-replacement' &&
    (!g.nearby || g.nearby.approved || g.nearby.id !== confirmTarget.nearby.id ||
      g.nearby.request !== confirmTarget.nearby.request || g.nearby.code !== confirmTarget.nearby.code);
  if (confirmTarget && (transferChanged(g, confirmTarget) || staleApproval || g.state !== confirmTarget.state || g.member_id !== confirmTarget.member_id || g.id !== confirmTarget.id || g.version !== confirmTarget.version || g.pending_join !== confirmTarget.pending_join)) {
    confirmTarget = null;
    deviceNotice = 'group.changed';
  }
  if (g.state === 'removed' && deviceGroup?.state === 'active' && !g.nearby_error) deviceNotice = '';
  if (deviceNotice === 'pause.held' && !g.paused_all) deviceNotice = '';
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
    confirmTarget = null;
    deviceNotice = instanceChanged ? 'web.err.replica' : 'group.retryHint';
    acceptGroup({ state: 'unavailable' });
  }
}

function openDevices() {
  if (deviceDialog.open) return;
  deviceNotice = '';
  deviceInviteToken = '';
  nearbyTargets = comparedRequest = null;
  deviceGroup = confirmTarget = null;
  renderDevices();
  deviceDialog.showModal();
  refreshDevices();
}

async function changeGroup(action) {
  if (deviceSaving || instanceChanged || !action) return;
  if (action.startsWith('migration.')) return changeMigration(action.slice('migration.'.length));
  if (['remove', 'leave', 'rebuild', 'end', 'join/cancel'].includes(action) && confirmTarget?.action !== action) return;
  if (action === 'replace' || action === 'approve-replacement') {
    if (confirmTarget?.action !== action) return;
    const { id, version, target, nearby } = confirmTarget;
    confirmTarget = null;
    if (action === 'replace') return issueInvitation('replace', { id, version, target, confirm: true });
    return nearbyAction(action, { id: nearby.id, request: nearby.request, code: nearby.code, target, confirm: true });
  }
  const retryAck = deviceGroup?.ack_pending;
  const migrationPending = deviceGroup?.migration_pending;
  let body = {};
  if (action.startsWith('transfer.')) {
    if (confirmTarget?.action !== action) return;
    const { id, version, target, transfer } = confirmTarget;
    body = { id, version, target, request: transfer?.id || '', action: action.slice('transfer.'.length), confirm: true };
    action = 'transfer';
  }
  if (action === 'rebuild') {
    const { id, version, member_id, rebuild_revision } = confirmTarget;
    body = { id, version, member_id, rebuild_revision, confirm: true };
  }
  if (action === 'remove' || action === 'leave') {
    body = { id: confirmTarget.id, version: confirmTarget.version, confirm: true };
    if (action === 'remove') body.target = confirmTarget.target;
    else body.member_id = confirmTarget.member_id;
  }
  if (action === 'end') body = { id: confirmTarget.id, version: confirmTarget.version, confirm: true };
  if (action === 'join/cancel') body = { pending_join: confirmTarget.pending_join, confirm: true };
  if (action === 'join') {
    body = { invitation: $('#device-invitation').value.trim() };
    if (!body.invitation) {
      deviceNotice = 'group.inviteWarning';
      renderDevices();
      return;
    }
  }
  ++deviceRevision;
  deviceSaving = true;
  deviceNotice = '';
  renderDevices();
  try {
    deviceGroup = await api('/group/' + action, json('POST', body));
    nearbyTargets = null;
    deviceNotice = {
      create: 'group.created', join: 'group.joined', end: 'group.ended', 'join/cancel': migrationPending ? 'migration.stopped' : 'group.discarded',
      remove: 'group.removed', leave: 'group.left', rebuild: 'group.rebuilt', transfer: '',
      recover: retryAck ? 'group.ackDone' : migrationPending ? 'migration.done' : 'group.recovered',
    }[action];
    if (deviceGroup.state === 'removed') deviceNotice = '';
  } catch (err) {
    deviceGroup = { state: 'unavailable' };
    deviceNotice = groupNoticeForError(err);
  } finally {
    deviceSaving = false;
    deviceInviteToken = '';
    $('#device-invitation').value = '';
    confirmTarget = null;
    renderDevices();
    $('#device-close').focus();
    refreshDevices();
  }
}

function cancelDeviceConfirmation() {
  const previous = confirmTarget;
  confirmTarget = null;
  deviceNotice = 'group.cancelled';
  renderDevices();
  if (previous?.action === 'transfer.start') {
    [...deviceDialog.querySelectorAll('[data-transfer]')].find((b) => b.dataset.transfer === previous.target)?.focus();
  } else if (previous?.action.startsWith('transfer.')) {
    $('#device-transfer button:not([hidden])')?.focus();
  } else if (previous?.action === 'approve-replacement') {
    $('#nearby-approve').focus();
  } else if (previous?.action === 'replace') {
    [...deviceDialog.querySelectorAll('[data-replace]')].find((b) => b.dataset.replace === previous.target)?.focus();
  } else if (previous?.action.startsWith('migration.')) {
    $('#migration-review').focus();
  } else if (previous?.action === 'rebuild') {
    $('#device-rebuild').focus();
  } else if (previous?.action === 'remove') {
    [...deviceDialog.querySelectorAll('[data-remove]')].find((b) => b.dataset.remove === previous.target)?.focus();
  } else {
    $(previous?.action === 'leave' ? '#device-leave' : deviceGroup?.pending_join ? '#device-discard' : '#device-end').focus();
  }
}

$('#migration-open').onclick = () => changeMigration('open');
$('#migration-input').onclick = () => {
  enteringMigration = true;
  renderDevices();
  $('#migration-entry').focus();
};
$('#migration-apply').onclick = () => changeMigration('apply');
$('#migration-review').onclick = () => confirmDevice(deviceGroup, deviceGroup.can_host_migration ? 'migration.approve' : 'migration.confirm');
$('#migration-cancel').onclick = () => {
  if (deviceGroup.migration) return changeMigration('cancel');
  clearMigrationInput();
  renderDevices();
};
$('#device-open').onclick = openDevices;
$('#device-close').onclick = () => deviceDialog.close();
$('#device-retry').onclick = () => { deviceNotice = ''; refreshDevices(); };
$('#device-create').onclick = () => changeGroup('create');
$('#device-join').onclick = () => changeGroup('join');
$('#device-invite').onclick = () => issueInvitation('invite', {});
async function issueInvitation(action, body) {
  if (deviceSaving || instanceChanged || confirmTarget) return;
  const revision = ++deviceRevision;
  deviceInviteToken = $('#device-invitation').value = '';
  deviceSaving = true;
  renderDevices();
  try {
    const invite = await api('/group/' + action, json('POST', body));
    if (revision !== deviceRevision || !deviceDialog.open) return;
    deviceInviteToken = $('#device-invitation').value = invite.token || '';
    deviceNotice = action === 'replace' ? 'group.replacementIssued' : 'group.invited';
  } catch (e) {
    deviceNotice = groupNoticeForError(e);
  } finally {
    deviceSaving = false;
    renderDevices();
    refreshDevices();
  }
}
$('#device-cancel-invite').onclick = async () => {
  if (deviceSaving) return;
  deviceSaving = true; renderDevices();
  try {
    await api('/group/invite/cancel', json('POST', {}));
    deviceInviteToken = '';
    $('#device-invitation').value = '';
    deviceNotice = 'group.inviteCancelled';
  }
  catch (e) { deviceNotice = groupNoticeForError(e); }
  finally { deviceSaving = false; renderDevices(); }
};
$('#device-recover').onclick = () => changeGroup('recover');
$('#device-discard').onclick = () => confirmDevice(deviceGroup, 'join/cancel');
$('#device-end').onclick = () => confirmDevice(deviceGroup, 'end');
$('#device-rebuild').onclick = () => confirmDevice(deviceGroup, 'rebuild');
$('#device-leave').onclick = () => confirmDevice(deviceGroup, 'leave');
function confirmDevice(shown, action, target, label) {
  if (deviceSaving || instanceChanged || confirmTarget || shown !== deviceGroup) return;
  confirmTarget = { ...shown, action, target, label };
  deviceNotice = '';
  renderDevices();
  $('#device-cancel').focus();
}
$('#device-cancel').onclick = cancelDeviceConfirmation;
$('#device-accept').onclick = () => changeGroup(confirmTarget?.action);
// A browser can make repeated native dialog cancellation non-cancelable.
// Handle Escape on the inner prompt before it can dismiss the whole panel.
deviceDialog.addEventListener('keydown', (event) => {
  if (event.key !== 'Escape' || event.isComposing || !(deviceSaving || confirmTarget)) return;
  event.preventDefault();
  if (!deviceSaving && !event.repeat) cancelDeviceConfirmation();
});
deviceDialog.oncancel = (event) => {
  if (deviceSaving || confirmTarget) event.preventDefault();
  if (!deviceSaving && confirmTarget) cancelDeviceConfirmation();
};
deviceDialog.onclose = () => {
  clearMigrationInput();
  ++deviceRevision;
  deviceInviteToken = '';
  $('#device-invitation').value = '';
  $('#device-open').focus();
};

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
  es.addEventListener('group', scheduleLoad);
  es.addEventListener('op', scheduleLoad);
  es.addEventListener('sync', scheduleLoad);
  es.onopen = () => setConnection('ok', '');
  es.onerror = () => setConnection('degraded', tr('web.conn.degraded'));
}

// Language + theme controls.
$('#lang-toggle').onclick = () => applyLang(jsLang === 'zh' ? 'en' : 'zh', true);
applyLang(detectLang(), false);

connect();
load();
setInterval(() => { if (document.visibilityState === 'visible') load(); }, 15000);
