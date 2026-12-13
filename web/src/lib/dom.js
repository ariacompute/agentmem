// Shared, dependency-free DOM helpers for both views.

const SVG_NS = 'http://www.w3.org/2000/svg'

export function el(tag, className, text) {
  const node = document.createElement(tag)
  if (className) node.className = className
  if (text !== undefined && text !== null) node.textContent = String(text)
  return node
}

/**
 * Builds one SVG node from attributes. `className` is read-only on SVG
 * elements, so class goes through `setAttribute` like everything else. The
 * console assembles graphics node by node and never parses markup strings,
 * so the HTML-injection sinks stay absent from `web/src/`; that absence is a
 * machine-checked invariant in `web/tests/security.test.mjs`.
 */
export function svgEl(tag, attrs = {}) {
  const node = document.createElementNS(SVG_NS, tag)
  for (const [name, value] of Object.entries(attrs)) node.setAttribute(name, String(value))
  return node
}

export function section(title) {
  const box = el('section', 'card')
  box.appendChild(el('h2', 'card-title', title))
  return box
}

/** A two-column key/value line used by the health card and decision list. */
export function kvRow(key, value, mono = false) {
  const row = el('div', 'kv')
  row.appendChild(el('b', null, key))
  row.appendChild(el('span', mono ? 'mono' : null, value))
  return row
}

export function codeBlock(text) {
  return el('pre', 'code mono', text)
}

export function chip(text, extra = '') {
  return el('span', `chip ${extra}`.trim(), text)
}

export function button(text, className, onClick) {
  const node = el('button', className, text)
  node.type = 'button'
  if (typeof onClick === 'function') node.addEventListener('click', onClick)
  return node
}
