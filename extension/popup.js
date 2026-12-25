import { extract } from './extract.js';
import { send, settings } from './api.js';

const $ = id => document.getElementById(id), status = $('status'), buttons = [...document.querySelectorAll('button')];
const say = (text, link) => {
  status.textContent = text;
  if (link) { const a = document.createElement('a'); a.href = link; a.target = '_blank'; a.textContent = 'Open'; status.append(' ', a); }
};
const run = fn => async () => {
  buttons.forEach(b => { b.disabled = true; });
  say('Sending');
  try { await fn(); } catch (e) { say(e.message); }
  buttons.forEach(b => { b.disabled = false; });
};

async function read() {
  const [tab] = await chrome.tabs.query({ active: true, currentWindow: true });
  try {
    const [r] = await chrome.scripting.executeScript({ target: { tabId: tab.id }, func: extract });
    if (!r.result) throw new Error();
    return r.result;
  } catch {
    throw new Error('This page cannot be read. Browser pages and the extension store are off limits.');
  }
}

$('page').onclick = run(async () => {
  const p = await read();
  const r = await send('page', { url: p.url, title: p.title, text: p.text });
  say(r.updated ? 'Updated.' : 'Saved.', `${r.server}/app/pages/${r.page}`);
});

$('selection').onclick = run(async () => {
  const p = await read();
  if (!p.selection) throw new Error('Select some text on the page first.');
  const r = await send('page', p);
  say('Highlight saved.', `${r.server}/app/pages/${r.page}`);
});

// The permission to read the addresses of all tabs is asked for only here.
$('tabs').onclick = async () => {
  const ok = await chrome.permissions.request({ permissions: ['tabs'] }).catch(() => false);
  if (!ok) { say('Without this permission only single pages can be saved.'); return; }
  await run(async () => {
    const tabs = (await chrome.tabs.query({ currentWindow: true })).filter(t => /^https?:/.test(t.url || '')).map(t => ({ url: t.url, title: t.title || '' }));
    if (!tabs.length) throw new Error('No web pages are open in this window.');
    const r = await send('session', { name: $('name').value.trim(), tabs });
    say(r.tabs + (r.tabs === 1 ? ' tab saved.' : ' tabs saved.'), `${r.server}/app/sessions/${r.session}`);
  })();
};

$('options').onclick = () => chrome.runtime.openOptionsPage();
settings().then(s => { if (!s.server || !s.key) { document.body.classList.add('new'); say('Connect the extension to your server first.'); } });
