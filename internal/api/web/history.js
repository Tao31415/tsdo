'use strict';

Object.assign(I18N.en, {
  "sub.history": "Submission history",
  "sub.deleted": "Deleted todos",
  "sub.pending": "Pending checks",
  "sub.storage": "Cannot safely access pending checks. No request sent.",
  "sub.changed": "Binding or progress changed, or an end is pending. Check again.",
  "sub.mismatch": "Supply exactly the original fields and values. Check the selected submission.",
  "sub.notFound": "No result found yet. This does not prove the write failed. Only the original local record may still identify it.",
  "sub.id": "Use the full submission ID.",
  "sub.refresh": "This page changed. Refresh from page one.",
  "sub.residual": "Client reminder may remain. Check history before taking further action.",
  "sub.skew": "The local clock trails history. Retry explicitly when the gap is at most five minutes.",
  "sub.unknown": "No verified reply for {0}. Check history or pending checks before acting.",
  "sub.loss": "This may erase the only clue. A request marked possibly sent may still arrive. Clearing does not cancel it. Continue? [y/N] ",
  "sub.confirmEnd": "End all remaining steps? Completed steps will remain. [y/N] ",
  "sub.confirmRetry": "Submit the verified original input and remaining steps? [y/N] ",
  "sub.confirmRestore": "Restore these current fields to the selected list? [y/N] ",
  "sub.required": "Required inputs",
  "sub.muted": "Muted",
  "sub.next": "Next page",
  "sub.previous": "Previous page",
  "sub.when": "Time unknown",
  "sub.live": "Running",
  "sub.completed": "Completed",
  "sub.unchanged": "No change",
  "sub.rejected_before_acceptance": "Rejected before acceptance",
  "sub.accepted": "Partially completed",
  "sub.ended": "Ended",
  "sub.recovered_absent": "No operation found after recovery. An earlier execution cannot be ruled out.",
  "sub.not_executed": "Step not executed",
  "sub.maybe_sent": "Possibly sent",
  "sub.prepared": "Preparing to send",
  "sub.send": "New",
  "sub.retry": "Retry / resume",
  "sub.resume": "Resume",
  "sub.end": "End",
  "sub.current": "Current todo",
  "sub.target": "Target",
  "sub.choose": "Select an existing list or supply a new name.",
  "sub.empty": "No entries",
  "sub.own": "Reminders are local to this storage. Other clients or ports may have additional records.",
  "sub.offline": "Pending checks cannot be read.",
  "sub.help": "h submissions · p pending · d deleted · [ / ] pages · g refresh · Enter details · Esc back",
  "sub.detail": "r retry · e end · Esc back",
  "sub.local": "Enter check · m mute / unmute · x clear · e end",
  "sub.field": "Enter next · Ctrl+F UTF-8 file · Ctrl+U clear · Esc back",
  "sub.restore": "r restore · Tab list · n new list · Esc back",
  "sub.file": "UTF-8 file",
  "sub.open": "History",
  "sub.mute": "Mute",
  "sub.unmute": "Unmute",
  "sub.showMuted": "Show muted",
  "sub.hideMuted": "Hide muted",
  "sub.forget": "Clear reminder",
  "sub.back": "Back",
  "sub.check": "Check",
  "sub.restoreBtn": "Restore",
  "sub.reload": "Refresh",
  "sub.restoreNew": "New list name",
  "sub.lookup": "Full submission ID",
  "sub.date": "Due date",
  "sub.priority": "Priority",
  "sub.done": "Done (true/false)",
  "sub.order": "Order",
  "sub.new_list": "New list name",
  "sub.title": "Title",
  "sub.notes": "Notes",
  "sub.name": "List name",
  "sub.due": "Due date"
});
Object.assign(I18N.zh, {
  "sub.history": "提交历史",
  "sub.deleted": "已删除待办",
  "sub.pending": "待核对",
  "sub.storage": "无法安全访问待核对记录，未发送请求。",
  "sub.changed": "绑定或进度已变化，或结束尚未核实。请重新核对。",
  "sub.mismatch": "请核对原提交，按原样补齐全部已提供的字段。",
  "sub.notFound": "暂未查到，无法据此判定未执行。原客户端记录可能是唯一线索。",
  "sub.id": "请使用完整提交 ID。",
  "sub.refresh": "页面已变化，请从首页刷新。",
  "sub.residual": "本端可能有提醒残留，请先核对历史。",
  "sub.skew": "本机时钟落后历史，请在偏差不超过五分钟后明确重试。",
  "sub.unknown": "提交 {0} 尚无可信回执，请先查看提交历史或待核对记录。",
  "sub.loss": "这可能删除唯一线索。标记为可能已发出的请求仍可能送达，清理不能取消请求。确认清理？[y/N] ",
  "sub.confirmEnd": "结束全部剩余步骤？已完成的步骤会保留。[y/N] ",
  "sub.confirmRetry": "确认按核对后的原输入执行剩余步骤？[y/N] ",
  "sub.confirmRestore": "按当前字段和所选清单恢复？[y/N] ",
  "sub.required": "需补输入",
  "sub.muted": "已静音",
  "sub.next": "下一页",
  "sub.previous": "上一页",
  "sub.when": "时间未知",
  "sub.live": "执行中",
  "sub.completed": "已完成",
  "sub.unchanged": "无变化",
  "sub.rejected_before_acceptance": "受理前已拒绝",
  "sub.accepted": "部分完成",
  "sub.ended": "已结束",
  "sub.recovered_absent": "恢复后当前未发现操作，不能证明从未执行。",
  "sub.not_executed": "本步未执行",
  "sub.maybe_sent": "可能已发出",
  "sub.prepared": "准备发送",
  "sub.send": "新提交",
  "sub.retry": "重试或续办",
  "sub.resume": "续办",
  "sub.end": "结束",
  "sub.current": "当前待办",
  "sub.target": "原目标",
  "sub.choose": "请选择有效清单或明确提供新清单名称。",
  "sub.empty": "暂无记录",
  "sub.own": "这里只显示本端存储的提醒，其他客户端或端口可能还有记录。",
  "sub.offline": "无法读取待核对记录。",
  "sub.help": "h 提交历史 · p 待核对 · d 已删除 · [ / ] 翻页 · g 刷新 · 回车详情 · Esc 返回",
  "sub.detail": "r 重试或续办 · e 结束 · Esc 返回",
  "sub.local": "回车核对 · m 静音或恢复 · x 清理 · e 结束",
  "sub.field": "回车下一项 · Ctrl+F 原文文件 · Ctrl+U 清空 · Esc 返回",
  "sub.restore": "r 恢复 · Tab 选清单 · n 新清单 · Esc 返回",
  "sub.file": "UTF-8 文件",
  "sub.open": "历史",
  "sub.mute": "静音",
  "sub.unmute": "恢复提醒",
  "sub.showMuted": "显示静音项",
  "sub.hideMuted": "隐藏静音项",
  "sub.forget": "清理提醒",
  "sub.back": "返回",
  "sub.check": "核对",
  "sub.restoreBtn": "恢复",
  "sub.reload": "刷新",
  "sub.restoreNew": "新清单名称",
  "sub.lookup": "完整提交 ID",
  "sub.date": "截止日期",
  "sub.priority": "优先级",
  "sub.done": "完成状态 (true/false)",
  "sub.order": "顺序",
  "sub.new_list": "新清单名称",
  "sub.title": "标题",
  "sub.notes": "备注",
  "sub.name": "清单名称",
  "sub.due": "截止日期"
});
Object.assign(I18N.en, {
  'sub.gap': 'Control history cannot be fully verified after sequence',
  'sub.retired': 'Retired generation · read-only',
  'sub.unverified': 'Overall result unknown',
  'sub.generation': 'Select a generation in history or enter ID@generation.'
});
Object.assign(I18N.zh, {
  'sub.gap': '以下控制序号之后的历史无法完整核验',
  'sub.retired': '旧代次 · 永久只读',
  'sub.unverified': '整体结果未知',
  'sub.generation': '请在历史中选择代次，或输入 ID@代次。'
});
I18N.en['sub.other'] = 'Different replica or generation. Read-only.';
I18N.zh['sub.other'] = '其他副本或代次，只读。';
applyStaticI18n();

(() => {
  const dialog = $('#history-dialog');
  const body = $('#history-content');
  const error = $('#history-error');
  let revision = 0, busy = false;
  const current = id => id === revision && dialog.open;
  function report(e) {
    const msg = e?.message || '';
    error.textContent = msg.startsWith('sub.') ? tr(msg) : msg || tr('sub.offline');
  }
  function node(tag, parent, value, cls) {
    const el = document.createElement(tag);
    if (value !== undefined) el.textContent = value;
    if (cls) el.className = cls;
    parent.append(el);
    return el;
  }
  function button(parent, text, run, cls = 'lang-btn') {
    const el = node('button',parent,text,cls);
    el.type = 'button';
    el.onclick = async () => {
      if (busy || !el.isConnected) return;
      error.textContent = '';
      try { await run(); } catch (e) { if (el.isConnected) report(e); }
    };
    return el;
  }
  function clear() {
    error.textContent = '';
    body.replaceChildren();
    return ++revision;
  }
  function timeOf(raw) {
    return raw && !raw.startsWith('0001-') ? formatLocal(raw) : tr('sub.when');
  }
  function summary(r) {
    const count = r.completed ?? r.results?.filter(x => x.operation).length ?? 0;
    const total = r.total ?? r.plan?.steps?.length ?? 0;
    return [r.id, r.generation, r.kind || r.plan?.kind, 'v'+r.version, count+'/'+total,
      r.state==='unknown' ? tr('sub.unverified') : tr('sub.'+r.state), r.read_only && tr('sub.retired'), r.running && tr('sub.live'), timeOf(r.updated_at)].filter(Boolean).join(' · ');
  }
  function search() {
    const box = node('input',body);
    box.placeholder = tr('sub.lookup');
    box.setAttribute('aria-label',box.placeholder);
    const find = () => {
      const [id, generation, extra] = box.value.trim().split('@');
      if (extra !== undefined || (generation !== undefined && !/^[a-f0-9]{32}$/.test(generation))) throw new Error('sub.generation');
      if (!/^[a-f0-9]{32}$/.test(id)) throw new Error('sub.id');
      return detail(id,generation);
    };
    const check = button(body,tr('sub.check'),find);
    box.onkeydown = e => { if (e.key === 'Enter') check.click(); };
  }
  async function page(view, stack = [], showMuted = false) {
    const seq = clear();
    dialog.scrollTop = 0;
    const reload = () => page(view, [], showMuted);
    const cursor = stack.at(-1);
    if (view === 'pending') {
      node('p',body,tr('sub.own'));
      let items;
      try { items = await Submissions.list(); } catch (_) { if (current(seq)) report(new Error('sub.offline')); return; }
      if (!current(seq)) return;
      if (items.some(x => x.muted)) {
        button(body,tr(showMuted?'sub.hideMuted':'sub.showMuted'),() => page(view,[],!showMuted));
        if (!showMuted) items = items.filter(x => !x.muted);
      }
      if (!items.length) node('p',body,tr('sub.empty'));
      for (const x of items) {
        const section = node('section',body,x.id+' · '+x.generation+(x.muted?' · '+tr('sub.muted'):''));
        for (const a of [x.attempt,x.end].filter(Boolean)) {
          node('div',section,tr('sub.'+a.kind)+' · '+tr('sub.'+a.phase)+' · v'+a.base);
        }
        const actions = node('div',section,'','actions');
        const same = x.replica === state.scope?.replica && x.generation === state.scope?.generation;
        if (!same) node('div',section,tr('sub.other'));
        if (same) {
          button(actions,tr('sub.check'),() => detail(x.id,x.generation));
          button(actions,tr('sub.end'),() => execute(x,'end',null,seq,x));
        }
        button(actions,tr(x.muted?'sub.unmute':'sub.mute'), async () => {
          await Submissions.change(x,false);
          if (current(seq)) await reload();
        });
        button(actions,tr('sub.forget'),async () => {
          if (!confirm(tr('sub.loss'))) return;
          await Submissions.change(x,true);
          if (current(seq)) await reload();
        });
      }
      return;
    }
    if (view === 'history') search();
    const path = view === 'deleted' ? '/deleted/todos' : '/submissions/history';
    try {
      const response = await api(path + (cursor ? '?cursor='+encodeURIComponent(cursor) : ''));
      if (!current(seq)) return;
      const actions = node('div',body,'','actions');
      if (stack.length) button(actions,tr('sub.previous'),() => page(view,stack.slice(0,-1)));
      button(actions,tr('sub.reload'),reload);
      if (response.next) button(actions,tr('sub.next'),() => page(view,[...stack,response.next]));
      for (const gap of response.gaps || []) node('p',body,gap.generation+' · '+tr('sub.gap')+' '+gap.after);
      if (!response.entries.length) node('p',body,tr('sub.empty'));
      for (const item of response.entries) {
        if (view === 'deleted') {
          const time = item.deleted_at == null ? tr('sub.when') : formatLocal(new Date(item.deleted_at).toISOString());
          button(body,[item.title,item.id,time,item.assignment,item.list_id].filter(Boolean).join(' · '),
            () => removed(item.id),'line');
        } else button(body,summary(item),() => detail(item.id,item.generation),'line');
      }
    } catch (e) {
      if (!current(seq)) return;
      report(e);
      button(body,tr('sub.reload'),reload);
    }
  }
  function field(k) {
    const label = node('label',body,tr('sub.'+k));
    const input = node('textarea',label);
    input.rows = k === 'notes' ? 3 : 1;
    input.dataset.field = k;
    const file = node('input',label);
    file.type = 'file';
    file.accept = 'text/*,.txt,.md';
    const preview = node('pre',body);
    let raw, rev = 0;
    function update(value) {
      raw = value;
      input.value = raw;
      preview.textContent = TodoInput.preview(raw,['title','name','new_list'].includes(k));
    }
    input.oninput = () => { ++rev; update(input.value); };
    file.onchange = async () => {
      const ticket = ++rev;
      const f = file.files[0];
      if (!f) return;
      raw = undefined;
      try {
        if (f.size > 2097152) throw new Error();
        const value = TodoInput.decode(await f.arrayBuffer());
        if (ticket === rev && file.isConnected) update(value);
      } catch (_) {
        if (ticket === rev && file.isConnected) report(new Error(tr('input.error')));
      } finally { file.value = ''; }
    };
    return () => raw;
  }
  async function detail(id,generation) {
    const seq = clear();
    try {
      const pending = await Submissions.list().catch(() => []);
      const r = await api('/submissions/'+encodeURIComponent(id)+(generation ? '?generation='+encodeURIComponent(generation) : ''));
      if (!current(seq) || r.id !== id || (generation && generation !== r.generation) || r.replica !== state.scope?.replica) return;
      const item = pending.find(x => Submissions.key(x) === Submissions.key(r) && x.digest === r.digest);
      if (item) await Submissions.observe(item,r).catch(reminderWarning);
      if (!current(seq)) return;
      node('section',body,summary(r));
      for (const step of r.plan.steps || []) node('div',body,[step.index,step.kind,step.target,step.selection,step.list_id].filter(Boolean).join(' · '));
      for (const z of r.results || []) node('div',body,[z.index,tr('sub.'+z.outcome),z.reason,z.operation,z.entity_id,z.list_id,z.entity_version].filter(Boolean).join(' · '));
      if (r.read_only || r.replica !== state.scope?.replica || r.generation !== state.scope?.generation || Submissions.terminal(r)) return;
      button(body,tr('sub.end'),() => execute(r,'end',null,seq));
      if (item?.end || r.running || r.plan.normalization !== '1' || r.plan.version !== '1' ||
          !['not_executed','recovered_absent','accepted'].includes(r.state)) return;
      node('section',body,tr('sub.required'));
      const inputs = Object.entries(r.plan.fields || {}).map(([k]) => [k,field(k)]);
      button(body,tr('sub.retry'),async () => {
        const values = Object.fromEntries(inputs.map(([k,get]) => [k,get()]));
        const fields = await Submissions.resume(r,values,TodoInput.trim);
        if (current(seq)) await execute(r,'retry',fields,seq);
      });
    } catch (e) { if (current(seq)) report(e); }
  }
  async function execute(r,kind,fields,seq,shown) {
    if (!current(seq) || busy || !confirm(tr(kind === 'end'?'sub.confirmEnd':'sub.confirmRetry'))) return;
    const { replica,generation,digest } = r;
    const version = r.version || '0';
    const action = { binding:r,kind,version,shown };
    const payload = { replica,generation,digest,version,plan_digest:r.plan_digest || '',confirm:true };
    if (fields) payload.fields = fields;
    const opts = json('POST',payload);
    if (new TextEncoder().encode(opts.body).length > 2097152) throw new Error(tr('web.err.requestSize'));
    busy = true;
    try {
      await api('/submissions/'+r.id+'/'+kind,{ ...opts,action });
      if (current(seq)) await detail(r.id,generation);
      load();
    } catch (e) { if (current(seq)) report(e); }
    finally { busy = false; }
  }
  async function removed(id) {
    const seq = clear();
    try {
      const d = await api('/todos/'+encodeURIComponent(id));
      if (!current(seq) || d.todo.id !== id) return;
      const t = d.todo;
      node('section',body,[t.id,t.assignment,t.fields.list_id,d.delete_operation].filter(Boolean).join(' · '));
      for (const [k,v] of Object.entries(t.fields)) node('div',body,k+'  '+TodoInput.preview(String(v),false));
      if (!t.fields.deleted || !d.delete_operation) { node('p',body,tr('input.incomplete')); return; }
      if (state.info?.protection) return;
      let select, newName;
      const lists = state.lists;
      if (t.assignment !== 'active') {
        select = node('select',body);
        select.append(new Option(tr('sub.choose'),''), ...lists.map(l => new Option(listLabel(l),l.id)));
        newName = field('new_list');
      }
      button(body,tr('sub.restoreBtn'),async () => {
        const fields = { entity_version:t.entity_version,delete_operation:d.delete_operation,assignment:t.assignment };
        if (select) {
          const target = lists.find(x => x.id === select.value);
          const name = TodoInput.trim(newName() || '');
          if (!!target === !!name) throw new Error('sub.choose');
          if (target) Object.assign(fields,TodoInput.bind(target));
          else fields.new_list = name;
        } else fields.list_version = t.list_version;
        if (!current(seq) || !confirm(tr('sub.confirmRestore'))) return;
        busy = true;
        try {
          await api('/todos/'+encodeURIComponent(id)+'/restore',mutation('POST',fields));
          await load();
          if (current(seq)) {
            dialog.close();
            showToast(tr('web.msg.restored'),'',{ label:tr('input.find'),run:() => locateTodo(id) });
          }
        } finally { busy = false; }
      });
    } catch (e) { if (current(seq)) report(e); }
  }
  function open() {
    const nav = $('#history-nav');
    nav.replaceChildren();
    for (const view of state.info?.protection ? ['deleted'] : ['history','pending','deleted']) button(nav,tr('sub.'+view),() => page(view));
    dialog.showModal();
    page(state.info?.protection ? 'deleted' : 'history');
  }
  $('#history-open').onclick = open;
  $('#history-close').onclick = () => dialog.close();
  dialog.onclose = () => { clear(); $('#history-open').focus(); };
})();
