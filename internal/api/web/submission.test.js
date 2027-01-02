'use strict';
const test = require('node:test');
const assert = require('node:assert/strict');
const S = require('./submission.js');
const I = require('./input.js');
const binding = { replica:'dir', generation:'gen', id:'id', digest:'hash' };

test('a pending end outlives retry and a newer refusal', () => {
  const retry = S.prepare(null,binding,'retry','9007199254740992');
  const sent = S.mark(retry,retry);
  const result = { ...binding, state:'not_executed', version:'9007199254740992' };
  assert.equal(S.settled(sent,result),false);
  result.version='9007199254740993';
  assert.equal(S.settled(sent,result),true);
  const end = S.prepare(sent,binding,'end',result.version);
  assert.ok(end.attempt && end.end);
  assert.equal(S.settled(end,result),false);
  assert.throws(() => S.prepare(end,binding,'retry',result.version));
  assert.equal(S.settled(end,{ ...result,state:'ended' }),true);
  assert.equal(S.settled(end,{ ...result,state:'ended',generation:'old' }),false);
});
test('cleanup invalidates unsent work and requires a new confirmation after marking', () => {
  const p = S.prepare(null,binding,'send','0');
  assert.throws(() => S.mark(null,p));
  const sent = S.mark(p,p);
  assert.equal(S.same(sent,p),false);
  assert.throws(() => S.mark(sent,p));
  assert.equal(S.same(sent,{ ...sent,muted:true }),true);
  assert.equal(S.settled(sent,{...binding,state:'rejected_before_acceptance',version:'0'}),true);
});
test('resume checks original field presence, UTC seconds, BOM and exact line endings',async () => {
  const values = { title:'\ufeffa',notes:'a\r\nb\n',due:'2026-03-01T00:00:00Z',priority:0 };
  const r = { plan:{kind:'todo.create',fields:values},digest:await S.digest('todo.create','','',values) };
  const input = { ...values,priority:'0',due:'2026-03-01T08:00:00.000+08:00' };
  assert.deepEqual(await S.resume(r,input,I.trim),values);
  for (const bad of [{ title:'a' },{ notes:'a\nb\n' },{ due:'2026-03-01T00:00:00.0000000001Z' },{ priority:undefined }])
    await assert.rejects(S.resume(r,{ ...input,...bad },I.trim));
});

test('an end from pending rechecks the exact displayed action, including its send phase', () => {
  const shown = S.prepare(null,binding,'retry','1');
  const sent = S.mark(shown,shown);
  for (const changed of [null, sent, S.prepare(null,binding,'retry','1'),
      {...shown,attempt:{...shown.attempt,base:'2'}}, {...shown,attempt:{...shown.attempt,kind:'send'}}]) {
    assert.throws(() => S.prepare(changed,binding,'end','0',shown), /sub.changed/);
  }
  const valid = S.prepare({...sent,muted:true},binding,'end','0',sent);
  assert.ok(valid.muted && valid.end && valid.attempt);
  assert.ok(S.prepare(null,binding,'end','1').end);
});

test('a blocked database open cannot mutate reminders after reporting failure', async () => {
  const original = Object.getOwnPropertyDescriptor(globalThis,'indexedDB');
  let req, transactions = 0, closed = false;
  Object.defineProperty(globalThis,'indexedDB',{configurable:true,value:{open:() => req = {}}});
  try {
    const operation = S.change(S.prepare(null,binding,'send','0'),true);
    req.onblocked();
    await assert.rejects(operation,/sub.storage/);
    req.result = {transaction:() => { transactions++; throw Error('unexpected transaction'); },close:() => { closed = true; }};
    req.onsuccess();
    assert.equal(transactions,0);
    assert.ok(closed);
  } finally {
    if (original) Object.defineProperty(globalThis,'indexedDB',original);
    else delete globalThis.indexedDB;
  }
});
