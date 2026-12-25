export const settings = () => chrome.storage.local.get({ server: '', key: '' });

// The key can only add pages and tab sets. It cannot read anything back.
export async function send(path, body) {
  const { server, key } = await settings();
  if (!server || !key) throw new Error('Connect the extension to your server first.');
  let r;
  try {
    r = await fetch(server + '/api/v1/clip/' + path, { method: 'POST', credentials: 'omit', headers: { 'Content-Type': 'application/json', Authorization: 'Bearer ' + key }, body: JSON.stringify(body) });
  } catch {
    throw new Error('Your server could not be reached.');
  }
  const data = await r.json().catch(() => ({}));
  if (!r.ok) throw new Error(data.error || 'The server answered with status ' + r.status + '.');
  return { ...data, server };
}
