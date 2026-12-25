import { send, settings } from './api.js';

const form = document.querySelector('form'), status = document.getElementById('status');
settings().then(s => { form.server.value = s.server; form.key.value = s.key; });

form.addEventListener('submit', async e => {
  e.preventDefault();
  let origin;
  try { origin = new URL(form.server.value.trim()).origin; } catch { status.textContent = 'Write the full address, like https://casement.example.com'; return; }
  if (!/^https?:/.test(origin)) { status.textContent = 'The address has to start with https:// or http://'; return; }
  // Access is requested for this one server, never for all sites.
  if (!await chrome.permissions.request({ origins: [origin + '/*'] })) { status.textContent = 'Without this permission the extension cannot reach your server.'; return; }
  await chrome.storage.local.set({ server: origin, key: form.key.value.trim() });
  status.textContent = 'Checking';
  try { const r = await send('check', {}); status.textContent = `Connected as ${r.name} in ${r.workspace}.`; } catch (x) { status.textContent = x.message; }
});
