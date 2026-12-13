import assert from 'node:assert/strict'
import { describe, it } from 'node:test'

// A tiny DOM stand-in: enough to boot main.js offline and assert that both
// views, the language menu and the theme toggle render without throwing.
const ids = new Map()

class FakeElement {
  constructor(tag) {
    this.tagName = String(tag).toUpperCase()
    this.children = []
    this.attributes = {}
    this.dataset = {}
    this.style = {}
    this.listeners = new Map()
    this._text = ''
    this._className = ''
    this._classes = new Set()
    const self = this
    this.classList = {
      add(...names) {
        for (const name of names) self._classes.add(name)
        self._syncClassName()
      },
      remove(...names) {
        for (const name of names) self._classes.delete(name)
        self._syncClassName()
      },
      toggle(name, force) {
        const wanted = force === undefined ? !self._classes.has(name) : Boolean(force)
        if (wanted) self._classes.add(name)
        else self._classes.delete(name)
        self._syncClassName()
        return wanted
      },
      contains(name) {
        return self._classes.has(name)
      },
    }
  }

  _syncClassName() {
    this._className = [...this._classes].join(' ')
  }

  get className() {
    return this._className
  }

  set className(value) {
    this._className = String(value ?? '')
    this._classes = new Set(this._className.split(/\s+/).filter(Boolean))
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
    if (name === 'class') {
      this._classes = new Set(String(value).split(/\s+/).filter(Boolean))
      this._syncClassName()
    }
    if (name === 'id') ids.set(String(value), this)
  }

  getAttribute(name) {
    return Object.prototype.hasOwnProperty.call(this.attributes, name)
      ? this.attributes[name]
      : null
  }

  appendChild(node) {
    this.children.push(node)
    return node
  }

  replaceChildren(...nodes) {
    this.children = []
    for (const node of nodes) this.appendChild(node)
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

  click() {
    for (const fn of this.listeners.get('click') || []) fn({ stopPropagation() {} })
  }

  querySelectorAll(selector) {
    const name = selector.startsWith('.') ? selector.slice(1) : null
    const out = []
    const visit = (node) => {
      for (const child of node.children) {
        if (name && child._classes.has(name)) out.push(child)
        visit(child)
      }
    }
    visit(this)
    return out
  }

  getBoundingClientRect() {
    return { top: 0 }
  }

  scrollIntoView() {}
}

function descendants(node) {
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

function findByText(root, className, text) {
  return descendants(root).find(
    (node) => node._classes.has(className) && node.textContent === text,
  )
}

function findByAttr(root, name, value) {
  return descendants(root).find((node) => node.attributes[name] === value)
}

function findByClass(root, className) {
  return descendants(root).find((node) => node._classes.has(className))
}

function findAll(root, predicate) {
  return descendants(root).filter(predicate)
}

const html = new FakeElement('html')
const app = new FakeElement('div')
app.id = 'app'
const storage = new Map()

globalThis.document = {
  documentElement: html,
  createElement: (tag) => new FakeElement(tag),
  createElementNS: (namespace, tag) => {
    const node = new FakeElement(tag)
    node.namespaceURI = String(namespace)
    return node
  },
  createTextNode: (text) => {
    const node = new FakeElement('#text')
    node._text = String(text)
    return node
  },
  getElementById: (id) => ids.get(id) || (id === 'app' ? app : null),
}

globalThis.window = {
  location: { search: '?lang=en' },
  localStorage: {
    getItem: (key) => storage.get(key) ?? null,
    setItem: (key, value) => storage.set(key, value),
  },
  matchMedia: () => ({ matches: false, addEventListener() {} }),
  addEventListener() {},
  removeEventListener() {},
  scrollTo() {},
  scrollY: 0,
}

const GRAPH_NODE = {
  concept_id: 'metrics/gross_margin',
  node_type: 'metric',
  label: 'Gross Margin',
  trust: 'unverified',
  stale: false,
  visibility: 'private',
  content_hash: 'sha256:placeholder',
  commit_sha: '0abcdef',
  sources: [],
  out: [
    {
      from_id: 'metrics/gross_margin',
      to_id: 'tables/fact_sales',
      edge_type: 'computed_from',
      origin: 'declared',
    },
  ],
  in: [],
  warnings: [],
}

function graphPayload(path) {
  if (path === '/v1/graph') {
    return { nodes: 1, edges: 1, node_types: { metric: 1 }, edge_types: { computed_from: 1 }, stale: 0 }
  }
  if (path === '/v1/graph/schema') {
    return {
      node_types: { metric: {} },
      edge_types: { computed_from: { From: ['metric'], To: ['table'] } },
      warnings: [],
    }
  }
  if (path === '/v1/graph/search') return [GRAPH_NODE]
  if (path === '/v1/graph/node') return GRAPH_NODE
  if (path === '/v1/graph/neighbors') {
    return {
      root: 'metrics/gross_margin',
      nodes: [GRAPH_NODE],
      edges: [],
      depths: { 'metrics/gross_margin': 1 },
      truncated: false,
    }
  }
  if (path === '/v1/graph/answerability') {
    return {
      question: 'gross margin',
      verdict: 'partial',
      coverage: 0.5,
      minimum: 0.6,
      matched: [],
      gaps: [{ kind: 'stale', concept_id: 'metrics/gross_margin', detail: 'stale body' }],
      terms: ['gross', 'margin'],
    }
  }
  return { nodes: 1, edges: 1, pruned: 0, warnings: [] }
}

globalThis.fetch = async (url) => {
  const target = String(url)
  const path = target.split('?')[0]
  if (path === '/healthz') {
    return {
      ok: true,
      json: async () => ({
        status: 'ok',
        postgres: 'fake (offline)',
        version: 'v1.5.0',
        commit: 'cd9a8b9ffffffff',
      }),
    }
  }
  if (path === '/v1/backup') {
    return {
      ok: true,
      status: 200,
      json: async () => ({
        status: {
          scheduled: true,
          interval_ms: 21600000,
          keep: 7,
          running: false,
          last: { at: '2026-12-02T10:15:00Z', status: 'ok', bytes: 1234 },
          max_upload_bytes: 4294967296,
        },
        archives: [
          {
            name: 'agentmem-backup-20261202T101500123Z.tar.gz',
            created_at: '2026-12-02T10:15:00.123Z',
            size_bytes: 1234,
            counts: { bodies: 2 },
          },
        ],
      }),
    }
  }
  if (path.startsWith('/v1/graph')) {
    return { ok: true, status: 200, json: async () => graphPayload(path) }
  }
  return {
    ok: true,
    status: 200,
    json: async () => [
      { concept_id: 'concepts/example', rule_id: 'R1', source: 'rule', targets: ['okf'], confidence: 1 },
    ],
  }
}

describe('console shell', () => {
  it('boots the status view with the shared shell', async () => {
    await import('../src/main.js')
    await new Promise((resolve) => setTimeout(resolve, 0))

    assert.ok(findByAttr(app, 'aria-label', 'Refresh'), 'refresh control is missing')
    assert.equal(html.lang, 'en')
    assert.equal(html.dir, 'ltr')
    assert.equal(html.dataset.theme, 'dark')
    const mark = descendants(app).find((node) => node._classes.has('brand-mark'))
    assert.ok(mark, 'the Aria Compute brand mark is missing')
    // The mark is assembled from SVG nodes, not parsed markup: assert on the
    // tree and its attributes so a regression to string parsing fails here.
    const glyph = findByClass(mark, 'brand-glyph')
    assert.ok(glyph, 'the brand glyph is missing')
    assert.equal(glyph.tagName, 'SVG')
    assert.equal(glyph.namespaceURI, 'http://www.w3.org/2000/svg')
    assert.equal(glyph.getAttribute('viewBox'), '1 1 62 62')
    assert.equal(glyph.getAttribute('aria-hidden'), 'true')
    assert.equal(glyph.getAttribute('width'), '28')
    assert.equal(findByClass(glyph, 'brand-badge-bg').getAttribute('rx'), '18')
    const inks = findByClass(glyph, 'brand-badge-fg')
    assert.equal(inks.getAttribute('fill'), 'none')
    assert.deepEqual(
      findAll(glyph, (node) => node.tagName === 'PATH').map((node) => node.getAttribute('d')),
      ['M12 53 23 11', 'M51 54V27'],
    )
    assert.equal(findAll(glyph, (node) => node.tagName === 'CIRCLE')[0].getAttribute('r'), '11')
    assert.equal(
      descendants(app).find((node) => node._classes.has('brand-name'))?.textContent,
      'AgentMem',
    )
    assert.ok(findByText(app, 'footer-build', 'v1.5.0@cd9a8b9'), 'footer build stamp is missing')
    const footerInner = descendants(app).find((node) => node._classes.has('footer-inner'))
    const texts = footerInner.children.map((node) => node.textContent)
    const buildIndex = texts.indexOf('v1.5.0@cd9a8b9')
    const subtitleIndex = texts.findIndex((text) => text.startsWith('OKF+Git canonical bodies'))
    assert.ok(buildIndex >= 0 && subtitleIndex >= 0, 'footer build stamp or subtitle is missing')
    assert.ok(buildIndex < subtitleIndex, 'the build stamp must sit to the left of the subtitle')
    assert.ok(descendants(app).some((node) => node.textContent === 'Service health'))
    assert.ok(descendants(app).some((node) => node.textContent.includes('concepts/example')))
    assert.equal(descendants(app).filter((node) => node._classes.has('footer')).length, 1)
  })

  it('switches to the docs view and expands an endpoint sample', () => {
    const docsTab = findByText(app, 'tab', 'API docs')
    assert.ok(docsTab, 'API docs tab is missing')
    docsTab.click()

    assert.ok(ids.get('sec-overview'), 'overview section is missing')
    assert.ok(ids.get('sec-endpoints'), 'endpoints section is missing')
    assert.ok(ids.get('sec-errors'), 'errors section is missing')
    assert.equal(
      descendants(app).filter((node) => node._classes.has('endpoint-row')).length,
      28,
    )

    const row = descendants(app).find((node) => node._classes.has('endpoint-row'))
    row.click()
    assert.ok(
      descendants(app).some((node) => node._classes.has('endpoint-detail')),
      'request/response sample did not expand',
    )
  })

  it('renders the graph view with index status, results and node detail', async () => {
    const graphTab = findByText(app, 'tab', 'Graph')
    assert.ok(graphTab, 'graph tab is missing')
    graphTab.click()
    await new Promise((resolve) => setTimeout(resolve, 0))

    assert.ok(findByText(app, 'card-title', 'Query and index'), 'the query card is missing')
    assert.ok(
      descendants(app).some((node) => node.tagName === 'H1' && node.textContent === 'Knowledge graph'),
      'the page title did not follow the view',
    )
    assert.ok(
      descendants(app).some((node) => node._classes.has('chip') && node.textContent === 'fresh'),
      'index freshness is missing',
    )
    assert.ok(
      descendants(app).some((node) => node._classes.has('status-line')),
      'the live status line is missing',
    )
    assert.ok(
      descendants(app).filter((node) => node._classes.has('data-table')).length >= 1,
      'no data table rendered',
    )

    const link = descendants(app).find(
      (node) => node._classes.has('link-btn') && node.textContent === 'metrics/gross_margin',
    )
    assert.ok(link, 'the search result is missing')
    link.click()
    await new Promise((resolve) => setTimeout(resolve, 0))
    assert.ok(
      descendants(app).some(
        (node) => node._classes.has('link-btn') && node.textContent === 'tables/fact_sales',
      ),
      'the edge target did not render',
    )
  })

  it('renders the backup view with scheduler state, archives and a restore form', async () => {
    const backupTab = findByText(app, 'tab', 'Backup')
    assert.ok(backupTab, 'backup tab is missing')
    backupTab.click()
    await new Promise((resolve) => setTimeout(resolve, 0))

    assert.ok(
      descendants(app).some((node) => node.tagName === 'H1' && node.textContent === 'Backup and restore'),
      'the page title did not follow the view',
    )
    assert.ok(findByText(app, 'card-title', 'Backup status'), 'the status card is missing')
    assert.ok(
      descendants(app).some((node) => node.textContent === 'agentmem-backup-20261202T101500123Z.tar.gz'),
      'the archive row is missing',
    )
    assert.ok(findByText(app, 'card-title', 'Restore'), 'the restore card is missing')
    assert.ok(findByText(app, 'card-title', 'Restore report'), 'the report card is missing')
  })

  it('shows the target theme on the toggle in every language', async () => {
    const { LANGUAGES } = await import('../src/lib/languages.js')
    const { setLang } = await import('../src/lib/i18n.js')
    const { setTheme } = await import('../src/lib/theme.js')
    const { shellCopy } = await import('../src/lib/copy/shell-copy.js')

    const labelOf = (code, actionKey) => {
      const toggle = findByAttr(app, 'aria-label', shellCopy[code][actionKey])
      assert.ok(toggle, `${code}: theme toggle is missing`)
      const label = toggle.children.find((child) => child._classes.has('label'))
      assert.ok(label, `${code}: theme label is missing`)
      return label.textContent
    }

    setTheme('dark', false)
    for (const [code] of LANGUAGES) {
      setLang(code)
      assert.equal(
        labelOf(code, 'themeToLight'),
        shellCopy[code].themeLight,
        `${code}: dark theme must offer Light`,
      )
    }

    setTheme('light', false)
    for (const [code] of LANGUAGES) {
      setLang(code)
      assert.equal(
        labelOf(code, 'themeToDark'),
        shellCopy[code].themeDark,
        `${code}: light theme must offer Dark`,
      )
    }

    setTheme('dark', false)
    setLang('en')
  })

  it('switches language to Arabic and mirrors RTL', () => {
    const trigger = findByAttr(app, 'aria-label', 'Language')
    assert.ok(trigger, 'language switcher is missing')
    trigger.click()
    const arabic = findByText(app, 'lang-item', 'العربية')
    assert.ok(arabic, 'Arabic option is missing')
    arabic.click()

    assert.equal(html.lang, 'ar')
    assert.equal(html.dir, 'rtl')
    assert.equal(storage.get('agentmem.lang'), 'ar')
  })

  it('toggles the theme with an explicit stored choice', async () => {
    const { shellCopy } = await import('../src/lib/copy/shell-copy.js')
    const toggle = findByAttr(app, 'aria-label', shellCopy.ar.themeToLight)
    assert.ok(toggle, 'theme toggle is missing')
    toggle.click()
    assert.equal(html.dataset.theme, 'light')
    assert.equal(storage.get('agentmem.theme'), 'light')
  })
})
