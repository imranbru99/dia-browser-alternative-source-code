// Runs inside the page after a click. It has to be self-contained and changes nothing on the page.
export function extract() {
  const skip = new Set(['SCRIPT', 'STYLE', 'NOSCRIPT', 'TEMPLATE', 'SVG', 'NAV', 'FOOTER', 'ASIDE', 'FORM', 'BUTTON', 'SELECT', 'TEXTAREA', 'INPUT', 'IFRAME', 'CANVAS', 'VIDEO', 'AUDIO', 'DIALOG']);
  const block = new Set(['P', 'DIV', 'SECTION', 'ARTICLE', 'MAIN', 'BLOCKQUOTE', 'PRE', 'FIGCAPTION', 'TR', 'DT', 'DD', 'UL', 'OL', 'TABLE', 'HEADER', 'BODY']);
  const out = [];
  let line = '';
  const flush = (lead = '') => { const t = line.replace(/\s+/g, ' ').trim(); if (t) out.push(lead + t); line = ''; };
  const walk = node => {
    if (node.nodeType === 3) { line += node.nodeValue; return; }
    if (node.nodeType !== 1 || skip.has(node.tagName.toUpperCase()) || node.hidden || node.getAttribute('aria-hidden') === 'true') return;
    const css = getComputedStyle(node);
    if (css.display === 'none' || css.visibility === 'hidden') return;
    const tag = node.tagName, h = /^H([1-6])$/.exec(tag);
    if (tag === 'BR') { flush(); return; }
    if (h || tag === 'LI' || block.has(tag)) flush();
    node.childNodes.forEach(walk);
    if (tag === 'TD' || tag === 'TH') line += ' ';
    if (h) flush('#'.repeat(Math.max(2, +h[1])) + ' '); else if (tag === 'LI') flush('- '); else if (block.has(tag)) flush();
  };
  const articles = document.querySelectorAll('article');
  walk((articles.length === 1 && articles[0]) || document.querySelector('main, [role=main]') || document.body);
  return { url: location.href, title: document.title, text: out.join('\n\n').slice(0, 900000), selection: String(getSelection()).trim().slice(0, 5000) };
}
