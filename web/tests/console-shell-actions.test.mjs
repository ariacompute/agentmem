import assert from 'node:assert/strict'
import { after, before, describe, it } from 'node:test'
import { descendants, findByAttr, findByText, installDom } from './helpers/dom.mjs'

const NODE = {
  concept_id: 'metrics/gross_margin',
  node_type: 'metric',
  label: 'Gross Margin',
  trust: 'unverified',
  stale: false,
  visibility: 'private',
  content_hash: 'sha256:abc',
  commit_sha: '0abcdef',
  sources: [],
  out: [{ to_id: 'tables/fact_sales', edge_type: 'computed_from', origin: 'declared' }],
  in: [],
  warnings: [],
}

const json = (status, body) => ({ ok: status >= 200 && status < 300, status, json: async () => body })
const noJson = (status) => ({
  ok: false,
  status,
  json: async () => {
    throw new Error('no body')
  },
})

let dom
let flush
let calls
let overrides

function flushMicrotasks() {
  return new Promise((resolve) => setTimeout(resolve, 0))
}

function base(url, init) {
  const method = (init && init.method) || 'GET'
  const path = String(url).split('?')[0]
  if (path === '/healthz') return json(200, { status: 'ok', postgres: 'fake (offline)' })
  if (path === '/v1/decisions') {
    return json(200, [
      { concept_id: 'metrics/gross_margin', rule_id: 'rule', source: 'rule', targets: ['okf'], confidence: 1 },
    ])
  }
  if (path === '/v1/graph' && method === 'GET') {
    return json(200, { nodes: 2, edges: 1, stale: 0 })
  }
  if (path === '/v1/graph/schema') {
    return json(200, { node_types: { metric: {}, table: {} }, edge_types: { computed_from: {} }, warnings: [] })
  }
  if (path === '/v1/graph/search') return json(200, [NODE])
  if (path === '/v1/graph/node' && method === 'GET') return json(200, NODE)
  if (path === '/v1/graph/node' && method === 'PUT') {
    return json(200, { concept_id: 'metrics/gross_margin', content_hash: 'sha256:def' })
  }
  if (path === '/v1/graph/neighbors') {
    return json(200, {
      root: NODE.concept_id,
      nodes: [NODE],
      edges: [],
      depths: { 'metrics/gross_margin': 1 },
      truncated: false,
    })
  }
  if (path === '/v1/graph/answerability') {
    return json(200, {
      question: 'gross margin',
      verdict: 'partial',
      coverage: 0.5,
      minimum: 0.6,
      matched: [],
      gaps: [{ kind: 'stale', concept_id: 'metrics/gross_margin', detail: 'stale' }],
      terms: ['gross', 'margin'],
    })
  }
  if (path === '/v1/graph/index') return json(200, { nodes: 2, edges: 1, pruned: 0, warnings: [] })
  if (path === '/v1/backup' && method === 'GET') {
    return json(200, {
      status: { scheduled: true, interval_ms: 3600000, keep: 3, running: false },
      archives: [
        {
          name: 'agentmem-backup-20261202T101500123Z.tar.gz',
          created_at: '2026-12-02T10:15:00Z',
          size_bytes: 10,
          counts: { bodies: 1 },
        },
      ],
    })
  }
  return json(404, {})
}

function fetchStub(url, init) {
  const method = (init && init.method) || 'GET'
  const path = String(url).split('?')[0]
  calls.push(`${method} ${path}`)
  const key = `${method} ${path}`
  if (overrides.has(key)) {
    const fn = overrides.get(key)
    overrides.delete(key)
    return fn()
  }
  return base(url, init)
}

function app() {
  return dom.app
}

function texts() {
  return descendants(app()).map((node) => node.textContent)
}

function click(className, text) {
  const node = findByText(app(), className, text)
  assert.ok(node, `missing ${className} "${text}"`)
  node.click()
  return node
}

function selectOf(index) {
  const all = descendants(app()).filter((node) => node.tagName === 'SELECT')
  assert.ok(all[index], `missing select ${index}`)
  return all[index]
}

function inputsOf(type) {
  return descendants(app()).filter((node) => node.tagName === 'INPUT' && node.type === type)
}

before(async () => {
  dom = installDom({ search: '?lang=en', confirm: () => true })
  calls = []
  overrides = new Map()
  globalThis.fetch = fetchStub
  flush = flushMicrotasks
})

after(() => {
  dom.restore()
})

describe('console shell actions', () => {
  it('boots the status view and refreshes it', async () => {
    await import('../src/main.js?console=status')
    await flush()
    assert.ok(texts().some((text) => text === 'Service health'))
    assert.equal(calls.filter((call) => call === 'GET /healthz').length, 1)

    findByAttr(app(), 'aria-label', 'Refresh').click()
    await flush()
    assert.equal(calls.filter((call) => call === 'GET /healthz').length, 2)
  })

  it('restores keyboard focus to the same keyed control after a full re-render', async () => {
    const tab = findByText(app(), 'tab', 'Status')
    assert.ok(tab)
    assert.equal(tab.getAttribute('data-focus-key'), 'tab:status')
    dom.document.activeElement = tab
    tab.click()
    const restored = findByAttr(app(), 'data-focus-key', 'tab:status')
    assert.ok(restored, 'the keyed tab must survive the rebuild')
    assert.equal(restored.focused, true, 'focus must return to the same control')
    dom.document.activeElement = null
  })

  it('opens the language menu and switches to French and back', async () => {
    const { setLang, getLang } = await import('../src/lib/i18n.js')
    findByAttr(app(), 'aria-label', 'Language').click()
    assert.ok(descendants(app()).some((node) => node._classes.has('lang-menu')))
    findByText(app(), 'lang-item', 'Français').click()
    assert.equal(getLang(), 'fr')
    assert.equal(dom.html.lang, 'fr')
    setLang('en')
    assert.equal(dom.html.lang, 'en')
  })

  it('opens the docs, expands a row and keeps the typed draft', async () => {
    click('tab', 'API docs')
    const { tryMeta } = await import('../src/lib/api-content.js')
    const [key] = Object.entries(tryMeta).find(
      ([, meta]) => meta && meta.query && Object.keys(meta.query).length > 0,
    )
    const [method, ...rest] = key.split(' ')
    const path = rest.join(' ')
    const row = descendants(app()).find(
      (node) =>
        node._classes.has('endpoint-row') &&
        node.children[0].textContent === method &&
        node.children[1].textContent === path,
    )
    assert.ok(row, 'the endpoint row is missing')
    row.click()
    assert.ok(descendants(app()).some((node) => node._classes.has('endpoint-detail')))

    const query = descendants(app()).find(
      (node) => node.tagName === 'INPUT' && node.dataset.name,
    )
    assert.ok(query, 'the query field is missing')
    query.value = '1'
    query.dispatch('input')
    assert.ok(descendants(app()).some((node) => node._classes.has('endpoint-detail')))
    dom.session.clear()
  })

  it('loads the graph, searches, selects a node and expands it', async () => {
    click('tab', 'Graph')
    await flush()
    assert.ok(texts().some((text) => text === 'Knowledge graph'))
    assert.equal(calls.filter((call) => call === 'GET /v1/graph').length, 1)

    // The filter, the depth and the direction render in place before any walk.
    selectOf(0).value = 'table'
    selectOf(0).dispatch('change')
    await flush()
    assert.ok(calls.filter((call) => call === 'GET /v1/graph/search').length >= 1)

    selectOf(1).value = '2'
    selectOf(1).dispatch('change')
    await flush()

    const direction = (text) =>
      descendants(app()).find((node) => node._classes.has('seg') && node.textContent === text)
    direction('out').click()
    await flush()

    const chipOf = () =>
      descendants(app()).find(
        (node) => node._classes.has('chip') && node.textContent === 'computed_from',
      )
    chipOf().click()
    await flush()
    chipOf().click()
    await flush()

    const search = inputsOf('search')[0]
    search.dispatch('input', { target: { value: 'gross' } })
    search.dispatch('keydown', { key: 'Enter' })
    await flush()
    assert.ok(calls.filter((call) => call === 'GET /v1/graph/search').length >= 3)

    const link = descendants(app()).find(
      (node) => node._classes.has('link-btn') && node.textContent === NODE.concept_id,
    )
    link.click()
    await flush()
    assert.ok(calls.includes('GET /v1/graph/node'))
    assert.ok(texts().some((text) => text === 'sha256:abc'))

    click('btn', 'Neighbours')
    await flush()
    assert.ok(calls.includes('GET /v1/graph/neighbors'))
    assert.ok(texts().some((text) => text === 'tables/fact_sales'))

    selectOf(1).value = '3'
    selectOf(1).dispatch('change')
    await flush()
    assert.ok(calls.filter((call) => call === 'GET /v1/graph/neighbors').length >= 2)

    direction('out').click()
    await flush()
    chipOf().click()
    await flush()

    const question = inputsOf('search')[1]
    question.dispatch('input', { target: { value: 'gross margin' } })
    click('btn', 'Check coverage')
    await flush()
    assert.ok(calls.includes('POST /v1/graph/answerability'))
    assert.ok(descendants(app()).some((node) => node.tagName === 'PROGRESS'))
  })

  it('clears the coverage panel when the question is empty', async () => {
    const [search, question] = inputsOf('search')
    question.dispatch('input', { target: { value: '   ' } })
    const before = calls.filter((call) => call === 'POST /v1/graph/answerability').length
    click('btn', 'Check coverage')
    await flush()
    assert.equal(
      calls.filter((call) => call === 'POST /v1/graph/answerability').length,
      before,
      'an empty question must not be sent',
    )
    assert.ok(!descendants(app()).some((node) => node.tagName === 'PROGRESS'))
    assert.ok(search)
  })

  it('reindexes and saves a draft node', async () => {
    click('btn', 'Rebuild index')
    await flush()
    await flush()
    assert.ok(calls.includes('POST /v1/graph/index'))
    assert.ok(calls.filter((call) => call === 'GET /v1/graph').length >= 2)

    const idInput = inputsOf('text')[0]
    idInput.dispatch('input', { target: { value: NODE.concept_id } })
    click('btn', 'Save node')
    await flush()
    await flush()
    assert.ok(calls.includes('PUT /v1/graph/node'))
    assert.ok(texts().some((text) => text.includes('sha256:def')))
  })

  it('surfaces a graph load failure and retries', async () => {
    overrides.set('GET /v1/graph', () => json(200, []))
    click('btn', 'Rebuild index')
    await flush()
    await flush()
    assert.ok(descendants(app()).some((node) => node._classes.has('notice')))

    findByText(app(), 'btn', 'Retry').click()
    await flush()
    assert.ok(texts().some((text) => text === 'Knowledge graph'))
  })

  it('reports a failed search with and without a message', async () => {
    const [search] = inputsOf('search')
    overrides.set('GET /v1/graph/search', () => noJson(502))
    click('btn', 'Refresh')
    await flush()
    assert.ok(texts().some((text) => text.includes('HTTP 502')))

    overrides.set('GET /v1/graph/search', () => {
      throw 'boom'
    })
    search.dispatch('keydown', { key: 'Enter' })
    await flush()
    assert.ok(descendants(app()).some((node) => node._classes.has('notice')))
  })

  it('clears the selection and the subgraph when those calls fail', async () => {
    findByText(app(), 'btn', 'Retry').click()
    await flush()
    const link = () =>
      descendants(app()).find(
        (node) => node._classes.has('link-btn') && node.textContent === NODE.concept_id,
      )
    link().click()
    await flush()

    overrides.set('GET /v1/graph/neighbors', () => noJson(503))
    click('btn', 'Neighbours')
    await flush()
    assert.ok(texts().some((text) => text.includes('HTTP 503')))

    overrides.set('GET /v1/graph/node', () => json(500, { error: 'node failed' }))
    link().click()
    await flush()
    assert.ok(texts().some((text) => text.includes('node failed')))
  })

  it('reports failed answerability, reindex and save calls', async () => {
    const [, question] = inputsOf('search')
    question.dispatch('input', { target: { value: 'gross' } })
    overrides.set('POST /v1/graph/answerability', () => json(500, { error: 'answer failed' }))
    click('btn', 'Check coverage')
    await flush()
    assert.ok(texts().some((text) => text.includes('answer failed')))

    const loads = calls.filter((call) => call === 'GET /v1/graph').length
    const posts = calls.filter((call) => call === 'POST /v1/graph/index').length
    overrides.set('POST /v1/graph/index', () => json(500, { error: 'reindex failed' }))
    click('btn', 'Rebuild index')
    await flush()
    await flush()
    // A failed reindex still reloads; the reload's success clears the notice, so
    // the observable effect is the extra read rather than the transient error.
    assert.equal(calls.filter((call) => call === 'POST /v1/graph/index').length, posts + 1)
    assert.ok(calls.filter((call) => call === 'GET /v1/graph').length > loads)

    const idInput = inputsOf('text')[0]
    idInput.dispatch('input', { target: { value: NODE.concept_id } })
    const saves = calls.filter((call) => call === 'PUT /v1/graph/node').length
    overrides.set('PUT /v1/graph/node', () => json(500, { error: 'save failed' }))
    click('btn', 'Save node')
    await flush()
    assert.equal(calls.filter((call) => call === 'PUT /v1/graph/node').length, saves + 1)
    assert.ok(texts().some((text) => text.includes('save failed')))
  })

  it('explains an authentication failure with steps, scope and a token field', async () => {
    overrides.set('GET /v1/graph', () => json(401, { error: 'authentication required' }))
    click('btn', 'Rebuild index')
    await flush()
    await flush()

    assert.ok(texts().some((text) => text === 'Access token required'))
    assert.ok(texts().some((text) => text === 'Steps'))
    assert.ok(texts().some((text) => text === 'No token is stored in this tab yet.'))
    assert.ok(texts().some((text) => text.includes('knowledge:read')))
    assert.ok(texts().some((text) => text.includes('authentication required')))
    assert.ok(descendants(app()).some((node) => node.tagName === 'INPUT' && node.type === 'password'))
    assert.ok(descendants(app()).some((node) => node._classes.has('failure')))

    findByText(app(), 'btn', 'Open API docs').click()
    assert.ok(descendants(app()).some((node) => node._classes.has('endpoint-row')))
  })
})
