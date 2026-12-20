// A small, dependency-free DOM used by the console view tests.
//
// The console is deliberately rendered with plain `document.createElement`
// calls, so a structural stand-in is enough: nodes know their children, class
// list, attributes, dataset, listeners and value. Tests dispatch input/change/
// click/keydown themselves and then assert on the resulting tree.

export class FakeNode {
  constructor(tag, registry) {
    this.tagName = String(tag).toUpperCase()
    this.children = []
    this.attributes = {}
    this.dataset = {}
    this.style = {}
    this.listeners = new Map()
    this._text = ''
    this._classes = new Set()
    this._value = undefined
    this._rect = { top: 0 }
    this._registry = registry || null
    this.files = null
    this.disabled = false
    this.checked = false
    this.selected = false
    this.focused = false
    this.scrolledIntoView = null
    const self = this
    this.classList = {
      add(...names) {
        for (const name of names) self._classes.add(name)
      },
      remove(...names) {
        for (const name of names) self._classes.delete(name)
      },
      toggle(name, force) {
        const wanted = force === undefined ? !self._classes.has(name) : Boolean(force)
        if (wanted) self._classes.add(name)
        else self._classes.delete(name)
        return wanted
      },
      contains(name) {
        return self._classes.has(name)
      },
    }
  }

  get className() {
    return [...this._classes].join(' ')
  }

  set className(value) {
    this._classes = new Set(String(value ?? '').split(/\s+/).filter(Boolean))
  }

  get textContent() {
    return this._text + this.children.map((child) => child.textContent).join('')
  }

  set textContent(value) {
    this._text = String(value ?? '')
    this.children = []
  }

  get id() {
    return this.attributes.id || ''
  }

  set id(value) {
    this.setAttribute('id', value)
  }

  setAttribute(name, value) {
    this.attributes[name] = String(value)
    if (name === 'class') this._classes = new Set(String(value).split(/\s+/).filter(Boolean))
    if (name === 'id' && this._registry) this._registry.set(String(value), this)
  }

  getAttribute(name) {
    return Object.prototype.hasOwnProperty.call(this.attributes, name)
      ? this.attributes[name]
      : null
  }

  hasAttribute(name) {
    return Object.prototype.hasOwnProperty.call(this.attributes, name)
  }

  removeAttribute(name) {
    delete this.attributes[name]
  }

  get value() {
    if (this._value !== undefined) return this._value
    if (this.tagName === 'SELECT') {
      const chosen = this.children.find((child) => child.selected)
      if (chosen) return chosen.value
      return this.children[0] ? this.children[0].value : ''
    }
    return ''
  }

  set value(next) {
    this._value = String(next ?? '')
  }

  appendChild(node) {
    this.children.push(node)
    return node
  }

  replaceChildren(...nodes) {
    this.children = []
    for (const node of nodes) this.appendChild(node)
  }

  remove() {
    // Detach from a parent when one was recorded by the helper below.
    if (this.parent && Array.isArray(this.parent.children)) {
      this.parent.children = this.parent.children.filter((child) => child !== this)
    }
  }

  addEventListener(type, fn) {
    if (!this.listeners.has(type)) this.listeners.set(type, [])
    this.listeners.get(type).push(fn)
  }

  removeEventListener(type, fn) {
    const list = this.listeners.get(type) || []
    const index = list.indexOf(fn)
    if (index >= 0) list.splice(index, 1)
  }

  /** Dispatches one event and returns it, so callers can assert on defaults. */
  dispatch(type, event = {}) {
    const payload = {
      type,
      target: this,
      currentTarget: this,
      defaultPrevented: false,
      stopPropagation() {
        payload.propagationStopped = true
      },
      preventDefault() {
        payload.defaultPrevented = true
      },
      ...event,
    }
    for (const fn of [...(this.listeners.get(type) || [])]) fn(payload)
    return payload
  }

  click() {
    return this.dispatch('click')
  }

  focus() {
    this.focused = true
  }

  scrollIntoView(options) {
    this.scrolledIntoView = options ?? {}
  }

  getBoundingClientRect() {
    return this._rect
  }

  querySelectorAll(selector) {
    const out = []
    const matches = selectorMatcher(selector)
    const visit = (node) => {
      for (const child of node.children) {
        if (matches(child)) out.push(child)
        visit(child)
      }
    }
    visit(this)
    return out
  }
}

function selectorMatcher(selector) {
  const text = String(selector || '').trim()
  if (text.startsWith('.')) {
    const name = text.slice(1)
    return (node) => node._classes.has(name)
  }
  if (text.startsWith('#')) {
    const id = text.slice(1)
    return (node) => node.id === id
  }
  if (text.startsWith('[') && text.endsWith(']')) {
    const attr = text.slice(1, -1)
    return (node) => node.getAttribute(attr) !== null
  }
  const tag = text.toUpperCase()
  return (node) => node.tagName === tag
}

function memoryStorage(store) {
  return {
    getItem: (key) => (store.has(key) ? store.get(key) : null),
    setItem: (key, value) => store.set(key, String(value)),
    removeItem: (key) => store.delete(key),
    clear: () => store.clear(),
  }
}

/**
 * Installs fresh document/window (and optionally fetch) globals.
 *
 * `search` seeds `window.location.search`; `storage` and `session` seed the two
 * web storages. Returns the roots plus a `restore()` that puts the previous
 * globals back, so a test file cannot leak its DOM into a sibling file.
 */
export function installDom(options = {}) {
  const previous = {
    document: globalThis.document,
    window: globalThis.window,
    fetch: globalThis.fetch,
  }
  const registry = new Map()
  const html = new FakeNode('html', registry)
  const app = new FakeNode('div', registry)
  app.id = 'app'

  const storage = options.storage ?? new Map()
  const session = options.session ?? new Map()
  const documentStub = {
    documentElement: html,
    createElement: (tag) => new FakeNode(tag, registry),
    createElementNS: (namespace, tag) => {
      const node = new FakeNode(tag, registry)
      node.namespaceURI = String(namespace)
      return node
    },
    createTextNode: (text) => {
      const node = new FakeNode('#text', registry)
      node._text = String(text)
      return node
    },
    getElementById: (id) => registry.get(id) || null,
    activeElement: null,
    addEventListener() {},
    removeEventListener() {},
  }
  const windowListeners = new Map()
  const windowStub = {
    location: { search: options.search ?? '' },
    localStorage: memoryStorage(storage),
    sessionStorage: memoryStorage(session),
    matchMedia:
      options.matchMedia ?? (() => ({ matches: false, addEventListener() {}, removeEventListener() {} })),
    confirm: options.confirm ?? (() => true),
    addEventListener(type, fn) {
      if (!windowListeners.has(type)) windowListeners.set(type, [])
      windowListeners.get(type).push(fn)
    },
    removeEventListener(type, fn) {
      const list = windowListeners.get(type) || []
      const index = list.indexOf(fn)
      if (index >= 0) list.splice(index, 1)
    },
    dispatchEvent(type, event = {}) {
      for (const fn of [...(windowListeners.get(type) || [])]) fn({ type, ...event })
    },
    scrollTo() {},
    scrollY: 0,
    setTimeout,
    clearTimeout,
  }

  globalThis.document = documentStub
  globalThis.window = windowStub
  if (options.fetch) globalThis.fetch = options.fetch

  return {
    document: documentStub,
    window: windowStub,
    html,
    app,
    storage,
    session,
    restore() {
      globalThis.document = previous.document
      globalThis.window = previous.window
      if (options.fetch) globalThis.fetch = previous.fetch
    },
  }
}

export function descendants(node) {
  const out = []
  const visit = (current) => {
    for (const child of current.children) {
      out.push(child)
      visit(child)
    }
  }
  visit(node)
  return out
}

export function findAll(root, predicate) {
  return descendants(root).filter(predicate)
}

export function findByClass(root, className) {
  return descendants(root).find((node) => node._classes.has(className))
}

export function findByText(root, className, text) {
  return descendants(root).find(
    (node) => node._classes.has(className) && node.textContent === text,
  )
}

export function findByAttr(root, name, value) {
  return descendants(root).find((node) => node.attributes[name] === value)
}

/** The node's own text without its children, which is what a label cell has. */
export function ownText(node) {
  return node._text
}
