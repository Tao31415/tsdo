'use strict';
const test = require('node:test');
const assert = require('node:assert/strict');
const vm = require('node:vm');
const fs = require('node:fs');
const S = require('./submission.js');

// Run the shipped dialog handlers with controlled responses, including
// requests that finish after another view has replaced their buttons.
function dialog(lang) {
  class Element {
    constructor(tag) {
      this.tag = tag;
      this.children = [];
      this.textContent = '';
      this.isConnected = true;
    }
    append(el) { this.children.push(el); }
    replaceChildren() {
      for (const el of this.all()) el.isConnected = false;
      this.children = [];
    }
    all() { return this.children.flatMap(el => [el, ...el.all()]); }
    setAttribute() {}
    showModal() { this.open = true; }
    close() { this.open = false; this.onclose(); }
    focus() {}
  }
  const root = new Map();
  const $ = selector => {
    if (!root.has(selector)) root.set(selector,new Element(selector));
    return root.get(selector);
  };
  const body = $('#history-content'), nav = $('#history-nav');
  const I18N = { en:{},zh:{} };
  const tr = key => I18N[lang][key];
  const scope = { replica:'one',generation:'first' };
  const ctx = {
    $, I18N, tr, state:{scope}, applyStaticI18n() {}, reminderWarning() {},
    document:{createElement:tag => new Element(tag)}, formatLocal:s => s,
    Submissions:{...S}, confirm:() => {throw new Error('unexpected confirmation');}
  };
  vm.runInNewContext(fs.readFileSync(require.resolve('./history.js'),'utf8'),ctx);
  const button = key => [...nav.all(),...body.all()].find(x => x.tag==='button' && x.textContent===tr('sub.'+key));
  async function click(key) {
    const b = button(key);
    assert.ok(b,'missing '+key);
    await b.onclick();
  }
  return { ctx,body,button,click,tr,scope,open:() => $('#history-open').onclick(),
    error:() => $('#history-error').textContent, lines:() => body.all().filter(x => x.className==='line') };
}
const flush = () => new Promise(resolve => setImmediate(resolve));
const id = i => String(i).padStart(32,'0');
for (const lang of ['en','zh']) {
  test('history order, expired cursor, refresh and stale results · '+lang,async () => {
    const d = dialog(lang);
    const rows = Array.from({length:21},(_,i)=>({id:id(i),generation:'a',version:'1',state:'ended',
      updated_at:i===20?'0001-01-01T00:00:00Z':'2027-01-01T00:00:00Z'}));
    let changed=false;
    d.ctx.api = async path => {
      if (path==='/submissions/history') return {entries:rows.slice(0,20),next:'opaque+page'};
      if (path==='/submissions/history?cursor=opaque%2Bpage') {
        if (changed) throw new Error('sub.refresh');
        return {entries:rows.slice(20)};
      }
      throw new Error('unexpected route');
    };
    d.open();
    await flush();
    assert.deepEqual(d.lines().map(el=>el.textContent.slice(0,32)),rows.slice(0,20).map(x=>x.id));
    await d.click('next');
    assert.equal(d.lines().length,1);
    assert.ok(d.lines()[0].textContent.includes(lang==='en'?'Time unknown':'时间未知'));
    assert.equal(d.button('next'),undefined);
    await d.click('previous');
    changed=true;
    await d.click('next');
    assert.equal(d.error(),d.tr('sub.refresh'));
    assert.equal(d.lines().length,0);
    await d.click('reload');
    assert.equal(d.lines().length,20);
    let release;
    d.ctx.api = path => path==='/deleted/todos' ? {entries:[{id:'deleted',title:'removed'}]} :
      new Promise(resolve=>{release=resolve;});
    const stale = d.click('next');
    await d.click('deleted');
    release({entries:rows.slice(20)});
    await stale;
    assert.equal(d.lines().length,1);
    assert.ok(d.lines()[0].textContent.includes('removed'));
    assert.equal(d.error(),'');
  });

  test('pending end, mute and loss confirmation · '+lang,async () => {
    const d = dialog(lang);
    const binding = {...d.scope,id:id(5),digest:'sample'};
    const prepared=S.prepare(null,binding,'retry','1');
    const sent=S.mark(prepared,prepared);
    let row=S.prepare(sent,binding,'end','1');
    row=S.mark(row,row);
    let writes=0,fail=false,confirm=false,prompt='';
    d.ctx.api=async path=>{
      if (path==='/submissions/history') return {entries:[]};
      if (path==='/submissions/'+binding.id+'?generation='+binding.generation) return {...binding,plan:{steps:[],normalization:'1',version:'1'},version:'2',state:'not_executed'};
      writes++;
      throw new Error('unexpected request');
    };
    d.ctx.Submissions.list=async()=>row?[{...row}]:[];
    d.ctx.Submissions.observe=async (x,r)=>{if(S.settled(x,r)) row=null;};
    d.ctx.Submissions.change=async(x,remove)=>{
      if (fail || !S.same(x,row)) throw new Error('sub.changed');
      row=remove?null:{...x,muted:!x.muted};
    };
    d.ctx.confirm=msg=>{prompt=msg;return confirm;};
    d.open();
    await d.click('pending');
    await d.click('check');
    assert.ok(d.button('end'));
    assert.equal(d.button('retry'),undefined);
    assert.ok(row.end && row.attempt);
    await d.click('pending');
    await d.click('mute');
    await flush();
    assert.equal(d.button('check'),undefined);
    await d.click('showMuted');
    await d.click('unmute');
    await flush();
    row.generation='old';
    await d.click('pending');
    assert.equal(d.button('check'),undefined);
    assert.equal(d.button('end'),undefined);
    assert.ok(d.body.all().some(el=>el.textContent===d.tr('sub.other')));
    await d.click('forget');
    assert.ok(prompt.includes(lang==='zh'?'唯一线索':'only clue'));
    assert.ok(prompt.includes(lang==='zh'?'清理不能取消请求':'Clearing does not cancel it'));
    assert.ok(row);
    confirm=true;
    fail=true;
    await d.click('forget');
    assert.equal(d.error(),d.tr('sub.changed'));
    assert.ok(row);
    fail=false;
    await d.click('forget');
    await flush();
    assert.equal(row,null);
    assert.equal(writes,0);
  });
}

test('protected web client blocks writes before reminders, requests or input', async () => {
  const js = fs.readFileSync(__dirname + '/app.js', 'utf8');
  const start = js.indexOf('function offlineNotice');
  const end = js.indexOf('\n}', js.indexOf('async function api(', start)) + 2;
  assert.ok(start >= 0 && end > start);
  for (const jsLang of ['zh', 'en']) {
    for (const reason of ['upgradeRequired','control','history','state']) {
      let calls = 0;
      const context = { jsLang, state: {info: {protection:reason}}, instanceChanged:false,
        fetch(){calls++;}, Submissions:{send(){calls++;}},localPrefix:'' };
      vm.runInNewContext(js.slice(start,end),context);
      for (const path of ['/todos','/group/create','/sync/now']) {
        await assert.rejects(context.api(path,{method:'POST',headers:{'X-Tsdo-Submission-ID':'item'}}),
          reason === 'upgradeRequired' ? /upgrade-format/ : /doctor/);
      }
      assert.equal(calls,0);
    }
  }
});

for (const lang of ['en','zh']) {
  test('select exact generation and keep archived results read-only · '+lang,async () => {
    const d=dialog(lang);
    const old={...d.scope,generation:id(12),id:id(7),read_only:true,state:'unknown',version:'1',completed:1,total:2};
    const active={...old,generation:d.scope.generation,read_only:false,state:'accepted'};
    const requests=[];
    d.ctx.Submissions.list=async()=>[];
    d.ctx.api=async path=>{
      requests.push(path);
      if(path==='/submissions/history') return {entries:[active,old],gaps:[{generation:old.generation,after:'1'}]};
      if(path==='/submissions/'+old.id+'?generation='+old.generation)
        return {...old,plan:{steps:[]},results:[{index:1,operation:'op',outcome:'completed'}]};
      throw new Error('unexpected request');
    };
    d.open();
    await flush();
    assert.ok(d.body.all().some(x=>x.textContent.includes(d.tr('sub.gap'))));
    assert.ok(d.lines()[1].textContent.includes(d.tr('sub.retired')));
    await d.lines()[1].onclick();
    assert.ok(d.body.all().some(x=>x.textContent.includes(d.tr('sub.unverified'))));
    assert.equal(d.button('retry'),undefined);
    assert.equal(d.button('end'),undefined);
    assert.equal(requests.length,2);
  });
}
