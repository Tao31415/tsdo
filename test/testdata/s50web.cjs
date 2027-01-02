// Invoked by TestS50Browser in a fresh test directory. No CLI daemon,
// downloads, user browser profiles, traces, page text or raw error logs.
'use strict';
const path = require('node:path');
const [phase, lang, id] = process.argv.slice(2);
const zh = lang === 'zh';
const msg = (en, cn) => zh ? cn : en;
const origin = 'http://127.0.0.1:' + process.env.TSDO_LOCAL_PORT;
let step = 'browser-launch';
let writes = 0;
let failed = false;
let context;
function check(ok, label) {
  if (!ok) { step = label; throw Error(label); }
}
const button = (page, key) => page.getByRole('button', { name: key, exact: true });
const history = page => page.locator('#history-content');
const pending = msg('Pending checks', '待核对');
const clear = msg('Clear reminder','清理提醒');
const end = msg('End','结束');
const localCheck = msg('Check','核对');
const empty = msg('No entries','暂无记录');
const changed = msg('Binding or progress changed','绑定或进度已变化');
const rows = page => page.evaluate(() => Submissions.list());
async function tab() {
  const page = await context.newPage();
  page.on('pageerror', () => { failed = true; });
  page.on('request', req => { if (req.method() !== 'GET') writes++; });
  step = 'initial-load';
  await page.goto(origin + '/web/', { waitUntil:'domcontentloaded' });
  step = 'wait-snapshot';
  await page.waitForFunction(() => state.loaded);
  check(await page.locator('html').getAttribute('data-lang') === lang, 'locale');
  return page;
}
async function show(page, label) {
  if (!await page.locator('#history-dialog').isVisible()) await page.locator('#history-open').click();
  if (label) await button(page.locator('#history-nav'), label).click();
}
async function checks(page, value) {
  step = 'pending-view';
  await show(page, pending);
  await history(page).getByText(value, { exact:false }).first().waitFor();
}
async function confirm(page, name, phrase) {
  step = 'dialog';
  let question;
  page.once('dialog', d => { question = d.message(); return d.accept(); });
  await button(history(page),name).click();
  check(question?.includes(phrase), 'unexpected-prompt');
}
async function add(page, title) {
  step = 'add';
  await page.locator('#new-title').fill(title);
  await page.locator('#add-todo [type=submit]').click();
}
async function idle(page) {
  await page.waitForFunction(() => !state.addBusy);
}
// Pause only the notification to the sender after IndexedDB has actually
// committed. The second tab remains free to read/advance the durable state.
async function pauseSender(page, abort = false) {
  await page.evaluate(abort => {
    const original = IDBDatabase.prototype.transaction;
    IDBDatabase.prototype.transaction = function(...args) {
      const tx = original.apply(this,args);
      if (this.name === 'tsdo-submissions' && tx.mode === 'readwrite') {
        IDBDatabase.prototype.transaction = original;
        if (abort) queueMicrotask(() => tx.abort());
        else tx.addEventListener('complete', e => {
          const resume = tx.oncomplete;
          tx.oncomplete = null;
          window.releaseCommit = () => resume.call(tx, e);
        });
      }
      return tx;
    };
  },abort);
}
async function race() {
  const a = await tab(), b = await tab();
  await pauseSender(a,true);
  await add(a,'aborted');
  await idle(a);
  check(!writes && !(await rows(b)).length,'aborted-transaction-sent');
  await a.reload();
  await a.waitForFunction(() => state.loaded);
  await pauseSender(a);
  await add(a,'clear-before-mark');
  step = 'prepared';
  await a.waitForFunction(() => !!window.releaseCommit);
  await checks(b,msg('Preparing to send','准备发送'));
  await confirm(b,clear,msg('only clue','唯一线索'));
  await history(b).getByText(empty).waitFor();
  await a.evaluate(() => window.releaseCommit());
  await idle(a);
  check(!writes && !(await rows(b)).length,'cleared-before-mark-sent');

  await a.reload();
  await a.waitForFunction(() => state.loaded);
  await pauseSender(a);
  const held = Promise.withResolvers();
  const arrived = Promise.withResolvers();
  await a.route('**/todos', async route => {
    arrived.resolve();
    await held.promise;
    await route.abort();
  });
  await add(a,'clear-after-mark');
  step = 'prepared-again';
  await a.waitForFunction(() => !!window.releaseCommit);
  await checks(b,msg('Preparing to send','准备发送'));
  await a.evaluate(() => window.releaseCommit());
  step = 'mark-did-not-send';
  const timer = setTimeout(() => arrived.reject(Error('send timeout')), 8000);
  try { await arrived.promise; } finally { clearTimeout(timer); }
  const [x] = await rows(b);
  check(x?.attempt.phase === 'maybe_sent' && !JSON.stringify(x).includes('clear-after-mark'),'mark-not-durable');
  await confirm(b,clear,msg('only clue','唯一线索'));
  step = 'old-clear-accepted';
  await b.locator('#history-error').filter({hasText:changed}).waitFor();
  check((await rows(b)).length === 1,'old-clear-deleted');
  held.resolve();
  await idle(a);
  await checks(a,msg('Possibly sent','可能已发出'));
  await checks(b,msg('Possibly sent','可能已发出'));
  await confirm(b,clear,msg('Clearing does not cancel','清理不能取消'));
  await history(b).getByText(empty).waitFor();
  await confirm(a,end,msg('remaining steps','结束全部'));
  step = 'stale-end-after-clear';
  await a.locator('#history-error').filter({hasText:changed}).waitFor();
  check(writes === 1 && !(await rows(b)).length,'stale-end-sent');
}

const finished = msg('Completed','已完成');
const retry = msg('Retry / resume','重试或续办');
const sent = msg('Possibly sent','可能已发出');
const historyLabel = msg('Submission history','提交历史');
async function lookup(page, key, result) {
  step = 'lookup';
  await show(page,historyLabel);
  await history(page).locator('input').fill(key);
  await button(history(page),localCheck).click();
  await history(page).getByText(result,{exact:false}).first().waitFor();
}
async function unreachable() {
  const page = await tab();
  let blocked = 0;
  await page.route('**/*', route => {
    if (route.request().method() === 'POST') blocked++;
    return route.abort('connectionrefused');
  });
  await add(page,'unreachable');
  await idle(page);
  await checks(page,sent);
  step = 'offline-local-actions';
  await button(history(page),msg('Mute','静音')).click();
  await history(page).getByText(empty).waitFor();
  await button(history(page),msg('Show muted','显示静音项')).click();
  await button(history(page),msg('Unmute','恢复提醒')).click();
  await button(history(page),msg('Mute','静音')).waitFor();
  await confirm(page,clear,msg('Clearing does not cancel','清理不能取消'));
  await history(page).getByText(empty).waitFor();
  check(blocked === 1 && writes === 1 && !(await rows(page)).length,'offline-local-send');
}
async function lost() {
  const page = await tab();
  await page.route('**/todos', async route => {
    const response = await route.fetch();
    if (response.status() !== 201) failed = true;
    await route.abort();
  });
  await add(page,'lost-browser-reply');
  await idle(page);
  const list = await rows(page);
  check(list.length === 1 && writes === 1 && !JSON.stringify(list).includes('lost-browser-reply'),'lost-write');
  await checks(page,sent);
  await button(history(page),msg('Mute','静音')).click();
  await history(page).getByText(empty).waitFor();
  check((await rows(page))[0]?.muted,'mute');
}
async function retired() {
  const page = await tab();
  const [key, gen] = id.split('@');
  const body = history(page);
  await show(page);
  step = 'retired-gap';
  await body.locator('p').filter({hasText:gen}).filter({hasText:msg('cannot be fully verified','无法完整核验')}).waitFor();
  await body.locator('input').fill(key);
  await button(body,localCheck).click();
  await page.locator('#history-error').filter({hasText:msg('ID@generation','ID@代次')}).waitFor();
  await lookup(page,id,msg('Retired generation','永久只读'));
  await body.locator('section').filter({hasText:gen}).filter({hasText:msg('Overall result unknown','整体结果未知')}).waitFor();
  check(!await button(body,retry).count() && !await button(body,end).count() && !writes,'retired-action');
}
async function reopen() {
  const page = await tab();
  await checks(page,empty);
  if (phase === 'newport' || phase === 'independent') {
    check(!(await rows(page)).length,'shared-across-stores');
    await lookup(page,id,finished);
  } else {
    const [item] = await rows(page);
    check(item.id === id && item.muted,'missing-after-restart');
    await button(history(page),msg('Show muted','显示静音项')).click();
    await history(page).getByText(sent,{exact:false}).waitFor();
    if (phase === 'foreign') {
      step = 'foreign-port';
      await history(page).getByText(msg('Different replica','其他副本'),{exact:false}).waitFor();
      check(!await button(history(page),localCheck).count() && !await button(history(page),end).count(),'foreign-action');
    } else {
      step = 'restore-reminder';
      await button(history(page),msg('Unmute','恢复提醒')).click();
      await button(history(page),msg('Mute','静音')).waitFor();
      await button(history(page),localCheck).click();
      await history(page).getByText(finished,{exact:false}).first().waitFor();
      check(!(await rows(page)).length,'terminal-not-reconciled');
    }
  }
  check(!writes,'replayed-on-read');
}
async function raw(page) {
  const body = history(page);
  const field = key => body.locator('textarea[data-field="'+key+'"]');
  step = 'raw-input';
  await field('due').fill('2090-01-01T08:00:00.000+08:00');
  await field('priority').fill('0');
  await field('title').fill('\u0085 resume-example ');
  await field('notes').fill('\ufeffsample\nline\nfinal\n');
  const before = writes;
  await button(body,retry).click();
  await page.locator('#history-error').filter({hasText:msg('exactly','按原样')}).waitFor();
  check(writes === before,'line-breaks-not-checked');
  await field('notes').locator('..').locator('input[type=file]').setInputFiles(path.resolve('notes.txt'));
  await body.locator('pre').filter({hasText:'\\r\\n'}).waitFor();
}
async function unresolved() {
  const a = await tab(), b = await tab();
  await lookup(a,id,msg('Step not executed','本步未执行'));
  await raw(a);
  await a.route('**/retry', route => route.abort());
  await confirm(a,retry,msg('verified original','原输入'));
  step = 'missing-retry';
  await a.locator('#history-error').filter({hasText:id}).waitFor();
  await checks(b,sent);
  await button(history(b),localCheck).click();
  await button(history(b),retry).waitFor();
  check((await rows(b))[0]?.attempt?.base === '1','old-result-cleared-retry');
  await b.route('**/end', route => route.abort());
  await confirm(b,end,msg('remaining steps','结束全部'));
  step = 'lost-end';
  await b.locator('#history-error').filter({hasText:id}).waitFor();
  await confirm(a,retry,msg('verified original','原输入'));
  await a.locator('#history-error').filter({hasText:changed}).waitFor();
  const [row] = await rows(a);
  check(writes === 2 && row.end?.phase === 'maybe_sent' && row.attempt?.phase === 'maybe_sent' &&
    !JSON.stringify(row).includes('sample') && !JSON.stringify(row).includes('notes.txt'),'lost-end-suppression');
  await checks(b,sent);
  await button(history(b),localCheck).click();
  await button(history(b),end).waitFor();
  check(!await button(history(b),retry).count() && (await rows(b))[0]?.end,'pending-end-ignored');
}
async function resume() {
  const page = await tab();
  check(!(await rows(page)).length,'wrong-retry-store');
  await lookup(page,id,msg('Step not executed','本步未执行'));
  await raw(page);
  await confirm(page,retry,msg('verified original','原输入'));
  step = 'resume';
  await history(page).getByText(finished,{exact:false}).first().waitFor();
  check(writes === 1 && !(await rows(page)).length,'retry-did-not-settle');
}
async function reconcile() {
  const page = await tab();
  await checks(page,sent);
  const [row] = await rows(page);
  check(row.id === id && row.end && row.attempt,'end-after-restart');
  await button(history(page),localCheck).click();
  step = 'end-reconciliation';
  await history(page).getByText(finished,{exact:false}).first().waitFor();
  check(!writes && !(await rows(page)).length,'stale-end-left');
}

async function protectedView() {
  const page = await tab();
  step = 'readonly';
  await page.locator('#protection').filter({hasText:msg('Offline, read-only','离网只读')}).waitFor();
  check(!await page.locator('#add-todo').isVisible(),'readonly-add');
  for (const key of ['n','l','s','x','e','Delete']) await page.keyboard.press(key);
  await show(page);
  await history(page).locator('button.line').filter({hasText:'removed'}).click();
  await history(page).getByText('title',{exact:false}).first().waitFor();
  check(!await button(history(page),msg('Restore','恢复')).count() &&
    !await button(page.locator('#history-nav'),pending).count() && !writes,'readonly-action');
}
async function limits() {
  for (const name of ['large','exact']) {
    const page = await tab();
    step = 'file-'+name;
    await page.locator('#new-title').fill('size');
    await page.locator('#add-options').click();
    const picker = page.waitForEvent('filechooser');
    await page.locator('#notes-file').click();
    await (await picker).setFiles(path.resolve(name+'.txt'));
    await page.waitForFunction(() => document.querySelector('#new-notes').value.length > 1000000);
    await page.locator('#add-todo [type=submit]').click();
    await idle(page);
    if (name === 'large') {
      await page.getByText('1 MiB',{exact:false}).first().waitFor();
      check(!writes,'oversize-sent');
    } else check(writes === 1,'exact-size-blocked');
    check(!(await rows(page)).length,'size-reminder');
    await page.close();
  }
}
async function paging() {
  const a = await tab(), b = await tab();
  const next = msg('Next page','下一页');
  const prev = msg('Previous page','上一页');
  const lines = history(a).locator('.line');
  step = 'first-page';
  await show(a);
  await button(history(a),next).waitFor();
  check(await lines.count() === 20,'first-page-size');
  await button(history(a),next).click();
  await button(history(a),prev).waitFor();
  check(await lines.count() === 1,'last-page-size');
  await button(history(a),prev).click();
  await button(history(a),next).waitFor();
  if (phase === 'progress') {
    await lookup(b,id,msg('Step not executed','本步未执行'));
    await confirm(b,end,msg('remaining steps','结束全部'));
    await history(b).getByText(msg('Ended','已结束'),{exact:false}).first().waitFor();
  } else {
    await add(b,'cursor-change');
    await idle(b);
  }
  step = 'stale-cursor';
  await button(history(a),next).click();
  await a.locator('#history-error').filter({hasText:msg('Refresh from page one','从首页刷新')}).waitFor();
  check(!await lines.count(),'stale-page-visible');
  await button(history(a),msg('Refresh','刷新')).click();
  if (phase === 'progress') {
    await lines.first().filter({hasText:id}).filter({hasText:'v2'}).waitFor();
  }
  await button(history(a),next).click();
  await button(history(a),prev).waitFor();
  check(writes === 1 && await lines.count() === (phase === 'progress' ? 1 : 2),'fresh-page-size');
}

async function main() {
  const {chromium} = require(process.env.TSDO_PLAYWRIGHT_CORE);
  context = await chromium.launchPersistentContext(path.resolve(['independent','resume'].includes(phase) ? 'other' : 'browser'), {
    headless:true, locale:zh?'zh-CN':'en-US', viewport:{width:zh?390:1120,height:800},
    serviceWorkers:'block',args:['--disable-background-networking','--no-proxy-server','--host-resolver-rules=MAP * ~NOTFOUND, EXCLUDE 127.0.0.1']
  });
  context.setDefaultTimeout(6000);
  try {
    await context.route('**/*', route => new URL(route.request().url()).origin === origin ? route.continue() : route.abort());
    const run = {limits,paging,progress:paging,retired,protected:protectedView,race,unreachable,lost,foreign:reopen,newport:reopen,independent:reopen,restart:reopen,unresolved,resume,reconcile};
    await run[phase]();
    check(!failed,'uncaught-page-error');
  } finally { await context.close(); }
}
main().catch(e => {
  const category = e.message.match(/net::ERR_([A-Z_]+)/)?.[1] || e.name;
  const line = e.stack?.match(/s50web[.]cjs:(\d+)/)?.[1] || '0';
  process.stdout.write(step+'-'+category.toLowerCase().replaceAll('_','-')+'-'+line+'\n');
  process.exitCode = 1;
});
