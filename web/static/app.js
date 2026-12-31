(() => {
  const $ = (s, r = document) => r.querySelector(s), $$ = (s, r = document) => [...r.querySelectorAll(s)];
  $$('[data-toggle]').forEach(b => b.onclick = () => document.getElementById(b.dataset.toggle).classList.toggle('open'));
  $$('[data-submit]').forEach(s => s.onchange = () => s.form.submit());
  $$('[data-print]').forEach(b => b.onclick = () => print());
  const sent = new WeakMap();
  document.addEventListener('submit', e => {
    const b = e.submitter, f = e.target; if (b && b.dataset.confirm && !confirm(b.dataset.confirm)) return e.preventDefault();
    if (e.defaultPrevented || f.getAttribute('method') !== 'post') return;
    const what = [b?.getAttribute('formaction') || f.getAttribute('action'), ...[...new FormData(f)].map(([k, v]) => k + '=' + (v.name ?? v)), b?.name, b?.value].join('\n');
    if (sent.get(f) === what) return e.preventDefault(); // a double click sends the same form only once
    setTimeout(() => { if (!e.defaultPrevented) { sent.set(f, what); setTimeout(() => sent.delete(f), 10000); } });
  });
  const links = $$('aside nav a').filter(a => location.pathname === a.pathname || (!['/app', '/admin'].includes(a.pathname) && location.pathname.startsWith(a.pathname + '/')));
  if (links.length) links.at(-1).classList.add('on');
  if (document.body.classList.contains('app')) {
    const es = new EventSource('/app/live'); window.live = es;
    addEventListener('pagehide', () => es.close()); addEventListener('pageshow', e => { if (e.persisted) location.reload(); });
    es.addEventListener('notification', e => {
      const d = JSON.parse(e.data), u = $('#unread'); u.hidden = false; u.textContent = +(u.textContent || 0) + 1;
      const t = document.createElement('a'); t.className = 'toast'; t.textContent = d.title; t.href = d.href || '/app/notifications'; document.body.append(t); setTimeout(() => t.remove(), 6000);
    });
  }
})();
(() => {
  const $ = id => document.getElementById(id), $$ = s => [...document.querySelectorAll(s)];
  document.addEventListener('click', e => {
    const c = e.target.closest('a.cite'), t = c && $(c.hash.slice(1)); if (!t) return;
    e.preventDefault(); $$('.tab.lit').forEach(x => x.classList.remove('lit')); t.classList.add('lit'); t.scrollIntoView({ block: 'nearest' }); t.focus({ preventScroll: true });
  });
  // The number on a chosen tab is the number used in the answer.
  const order = new Set($$('[name=p]:checked')), count = $('count'), max = 12;
  const tally = () => { if (!count) return; const boxes = $$('[name=p]'); if (boxes[0]?.closest('.pick')) boxes.filter(b => b.checked).forEach((b, i) => { b.nextElementSibling.textContent = i + 1; }); boxes.forEach(b => { if (!b.checked && b.nextElementSibling?.classList.contains('mark')) b.nextElementSibling.textContent = ''; }); count.textContent = order.size ? order.size + (order.size === 1 ? ' tab chosen.' : ' tabs chosen.') : 'Choose up to ' + max + '.'; };
  $$('[name=p]').forEach(b => { b.onchange = () => { if (b.checked && order.size >= max) b.checked = false; else if (b.checked) order.add(b); else order.delete(b); tally(); }; }); tally();
  const openall = $('openall');
  if (openall) openall.onclick = () => { let held = 0; $$('[data-tab]').forEach(a => { const w = open(a.href, '_blank'); if (w) w.opener = null; else held++; }); $('popups').hidden = !held; };
  const drag = $('drag'); if (drag) drag.onclick = e => { e.preventDefault(); alert('Drag this button to your bookmarks bar, then click it there.'); };
  const copy = $('copy'); if (copy) document.addEventListener('selectionchange', () => { const s = getSelection(), t = String(s).trim(); if (t.length > 1 && copy.contains(s.anchorNode) && copy.contains(s.focusNode)) $('mark').elements.text.value = t.slice(0, 5000); });
  const add = $('add');
  if (add) {
    const h = new URLSearchParams(location.hash.slice(1)); ['url', 'title', 'selection'].forEach(k => { if (h.get(k)) add.elements[k].value = h.get(k); });
    if (h.get('selection')) $('selbox').hidden = false;
    if (h.get('url') && opener) {
      addEventListener('message', e => { if (e.source !== opener || typeof e.data?.casement !== 'string' || add.elements.html) return; const i = document.createElement('input'); i.type = 'hidden'; i.name = 'html'; i.value = e.data.casement; add.append(i); $('textbox').hidden = true; $('got').hidden = false; });
      opener.postMessage('casement-ready', '*');
    }
  }
  const form = $('ask'); if (!form) return;
  const box = form.elements.text, log = $('log'), go = $('go');
  const fit = () => { box.style.height = 'auto'; box.style.height = Math.min(220, box.scrollHeight + 2) + 'px'; }, down = () => scrollTo(0, document.body.scrollHeight);
  let busy = null;
  box.addEventListener('input', fit); box.addEventListener('keydown', e => { if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) { e.preventDefault(); if (!busy) form.requestSubmit(go); } });
  form.addEventListener('submit', async e => {
    e.preventDefault(); if (busy) { if (e.submitter === go) busy.abort(); return; }
    const skill = e.submitter?.name === 'skill' ? e.submitter : null, text = box.value.trim(); if (!text && !skill) { box.focus(); return; }
    const body = new URLSearchParams(new FormData(form)); if (skill) body.set('skill', skill.value);
    const mk = (tag, cls, t) => { const x = document.createElement(tag); x.className = cls; x.textContent = t; log.append(x); return x; };
    log.hidden = false; const q = mk('div', 'q', [skill?.textContent, text].filter(Boolean).join('\n')), a = mk('article', 'a wait raw', ''), md = document.createElement('div'); md.className = 'md'; a.append(md);
    box.value = ''; fit(); down(); busy = new AbortController(); go.textContent = 'Stop'; let got = '', id = form.elements.question?.value;
    const on = { question: d => { id = d.id; }, text: t => { const low = innerHeight + scrollY > document.body.scrollHeight - 120; got += t; md.textContent = got; if (low) down(); }, problem: t => { md.className = 'md problem'; md.textContent = t; box.value = text; fit(); }, done: d => { a.classList.remove('raw'); a.innerHTML = d.html; if (!form.elements.question) location.href = '/app?question=' + Number(id); } };
    try {
      const r = await fetch('/app/ask', { method: 'POST', headers: { accept: 'text/event-stream' }, body, signal: busy.signal }); if (r.redirected) { location.reload(); return; }
      if (!(r.headers.get('content-type') || '').includes('event-stream')) throw new Error('bad');
      const rd = r.body.pipeThrough(new TextDecoderStream()).getReader(); let buf = '';
      for (;;) { const { done, value } = await rd.read(); if (done) break; buf += value; let i; while ((i = buf.indexOf('\n\n')) >= 0) { const [n, d] = buf.slice(0, i).split('\ndata: '); buf = buf.slice(i + 2); on[n.replace('event: ', '')]?.(JSON.parse(d)); } }
    } catch (x) { if (x.name === 'AbortError') { if (id) setTimeout(() => { location.href = '/app?question=' + id; }, 400); else q.remove(); } else on.problem('The question could not be sent. Please try again.'); }
    a.classList.remove('wait'); busy = null; go.textContent = 'Ask'; box.focus();
  });
})();
