'use strict';

// Local only. No request payload, file name, title or note enters IndexedDB.
const Submissions = (() => {
  const randomID = () => Array.from(crypto.getRandomValues(new Uint8Array(16)),
    x => x.toString(16).padStart(2, '0')).join('');
  const key = x => [x.replica, x.generation, x.id].join('/');
  const sameAction = (x,y) => x?.local === y?.local && x?.phase === y?.phase &&
    x?.kind === y?.kind && x?.base === y?.base;
  const same = (x, y) => !!x && !!y && key(x) === key(y) && x.digest === y.digest &&
    sameAction(x.attempt, y.attempt) && sameAction(x.end, y.end);
  const terminal = r => r.state === 'rejected_before_acceptance' && r.version === '0' ||
    ['completed','ended','unchanged'].includes(r.state) && BigInt(r.version) > 0n;
  const settled = (x, r) => key(x) === key(r) && x.digest === r.digest &&
    (terminal(r) || !x.end && r.state === 'not_executed' && !r.results?.some(z => z.operation) &&
      BigInt(r.version) > BigInt(x.attempt.base));
  function prepare(old, binding, kind, base, shown) {
    // A pending-panel confirmation is tied to the action that was displayed.
    // Only explicit takeover from history may proceed without a local row.
    if (shown && !same(old, shown)) throw new Error('sub.changed');
    if (old && (key(old) !== key(binding) || old.digest !== binding.digest || kind === 'send' ||
        old.end && kind !== 'end')) throw new Error('sub.changed');
    const { replica, generation, id, digest } = binding;
    const next = old ? { ...old } : { replica, generation, id, digest };
    next[kind === 'end' ? 'end' : 'attempt'] = { local: randomID(), kind, base, phase: 'prepared' };
    return next;
  }
  function mark(old, expected) {
    if (!same(old, expected)) throw new Error('sub.changed');
    const field = old.end ? 'end' : 'attempt';
    if (old[field].phase !== 'prepared') throw new Error('sub.changed');
    return { ...old, [field]: { ...old[field], phase: 'maybe_sent' } };
  }

  // Resolve only from oncomplete. Success of the individual put is too early.
  function transaction(binding, transform) {
    return new Promise((resolve, reject) => {
      const fail = () => reject(new Error('sub.storage'));
      const req = indexedDB.open('tsdo-submissions', 1);
      // A blocked open can still succeed after another tab closes. Never
      // execute a delayed mutation after reporting failure to the user.
      let blocked = false;
      req.onblocked = () => { blocked = true; fail(); };
      req.onerror = fail;
      req.onupgradeneeded = () => {
        if (blocked) req.transaction.abort();
        else req.result.createObjectStore('pending');
      };
      req.onsuccess = () => {
        const db = req.result;
        if (blocked) { db.close(); return; }
        let result, error;
        try {
          const tx = db.transaction('pending', transform ? 'readwrite' : 'readonly', { durability: 'strict' });
          const store = tx.objectStore('pending');
          tx.oncomplete = () => resolve(result);
          tx.onabort = () => error ? reject(error) : fail();
          const read = binding ? store.get(key(binding)) : store.getAll();
          read.onsuccess = () => {
            try {
              result = read.result;
              if (!transform) return;
              result = transform(result);
              if (result) store.put(result, key(binding));
              else store.delete(key(binding));
            } catch (e) { error = e; tx.abort(); }
          };
        } catch (_) { fail(); }
        finally { db.close(); }
      };
    });
  }

  const list = () => transaction();
  async function start(binding, kind, base, shown) {
    const prepared = await transaction(binding, old => prepare(old, binding, kind, base, shown));
    return transaction(binding, old => mark(old, prepared));
  }
  function change(shown, remove) {
    return transaction(shown, old => {
      if (!same(old, shown)) throw new Error('sub.changed');
      return remove ? null : { ...old, muted: !shown.muted };
    });
  }
  function observe(shown, result) {
    return transaction(shown, old => same(old, shown) && settled(old, result) ? null : old);
  }

  function due(raw) {
    if (!raw) return '';
    if (/^\d{4}-\d\d-\d\d$/.test(raw)) raw += 'T00:00:00Z';
    const match = /^(\d{4}-\d\d-\d\d)T([01]\d|2[0-3]):[0-5]\d:[0-5]\d(?:\.0+)?(?:Z|[+-](?:[01]\d|2[0-3]):[0-5]\d)$/.exec(raw);
    if (!match || isNaN(Date.parse(raw)) || new Date(match[1]).toISOString().slice(0,10) !== match[1])
      throw new Error('sub.mismatch');
    return new Date(raw).toISOString().replace('.000Z','Z');
  }
  async function digest(kind, target, undoID, fields) {
    const sorted = {};
    for (const k of Object.keys(fields).sort()) sorted[k] = fields[k];
    const data = new TextEncoder().encode(JSON.stringify([kind, target, undoID, sorted]));
    const hash = await crypto.subtle.digest('SHA-256', data);
    return Array.from(new Uint8Array(hash), x => x.toString(16).padStart(2, '0')).join('');
  }
  async function resume(r, values, trim) {
    const { submission_id = '', ...fields } = r.plan.conditions || {};
    const names = Object.keys(r.plan.fields || {});
    if (names.length !== Object.keys(values).length) throw new Error('sub.mismatch');
    for (const k of names) {
      const v = values[k];
      if (typeof v !== 'string') throw new Error('sub.mismatch');
      if (['name','title','new_list'].includes(k)) fields[k] = trim(v);
      else if (k === 'due') fields[k] = due(trim(v));
      else if (k === 'priority' || k === 'order') {
        if (!Number.isSafeInteger(Number(v)) || String(Number(v)) !== v) throw new Error('sub.mismatch');
        fields[k] = Number(v);
      } else if (k === 'done') {
        if (!['true','false'].includes(v)) throw new Error('sub.mismatch');
        fields[k] = v === 'true';
      } else fields[k] = v;
    }
    if (await digest(r.plan.kind, r.plan.target || '', submission_id, fields) !== r.digest)
      throw new Error('sub.mismatch');
    return fields;
  }

  async function send(path, opts, scope, fetcher, warn) {
    const id = opts.headers['X-Tsdo-Submission-ID'];
    const [, type, encoded = '', restore] = path.split('/');
    const action = restore ? 'restore' : ({ POST:'create', DELETE:'delete', PATCH:'update' })[opts.method];
    const kind = type.slice(0,-1) + '.' + action;
    const fields = JSON.parse(opts.body);
    const business = { ...fields };
    for (const k of ['assignment','entity_version','list_version','delete_operation','selection']) delete business[k];
    const bytes = s => new TextEncoder().encode(s).length;
    if (bytes(JSON.stringify(business)) > 1048576 || bytes(opts.body) > 2097152) throw new Error('web.err.requestSize');
    if (!scope?.replica || !scope.generation) throw new Error('sub.changed');
    const hash = await digest(kind, decodeURIComponent(encoded), opts.headers['X-Tsdo-Delete-ID'] || '', fields);
    const binding = { ...scope, id, digest: hash };
    Object.assign(opts.headers, { 'X-Tsdo-Replica': scope.replica, 'X-Tsdo-Generation':scope.generation, 'X-Tsdo-Digest':hash });
    return request(binding, 'send', '0', () => fetcher(path, opts), warn);
  }
  async function request(binding, kind, version, fetcher, warn, shown) {
    const item = await start(binding, kind, version, shown);
    let res;
    try { res = await fetcher(); } catch (_) { throw new Error('sub.unknown'); }
    const h = k => res.headers.get('X-Tsdo-' + k);
    if (h('Submission-ID') === item.id && h('Digest') === item.digest && h('Version') &&
        (h('Result') !== 'not_executed' || h('Completed') === '0')) {
      await observe(item, { ...binding, state:h('Result'), version:h('Version'), results:[] }).catch(warn);
    }
    return res;
  }
  return { key, same, terminal, settled, prepare, mark, list, change, observe, digest, resume, send, request };
})();
if (typeof module !== 'undefined') module.exports = Submissions;
