import assert from 'node:assert/strict'
import { after, before, describe, it } from 'node:test'
import { descendants, findByText, installDom } from './helpers/dom.mjs'

let dom
let setLang
let renderGraph
let initialGraphState

before(async () => {
  dom = installDom({ confirm: () => true })
  ;({ setLang } = await import('../src/lib/i18n.js'))
  ;({ renderGraph, initialGraphState } = await import('../src/views/graph.js'))
  setLang('en')
})

after(() => {
  dom.restore()
})

function render(overrides = {}) {
  const state = {
    ...initialGraphState(),
    stats: { nodes: 3, edges: 2, stale: 1 },
    types: ['metric', 'table'],
    edgeTypes: ['computed_from'],
    activeEdgeTypes: ['computed_from'],
    hits: [
      { concept_id: 'metrics/gross_margin', node_type: 'metric', trust: 'unverified' },
      { concept_id: 'tables/fact_sales', node_type: 'table' },
    ],
    query: 'gross',
    ...overrides,
  }
  const host = dom.document.createElement('div')
  const calls = []
  const isEvent = (value) =>
    value && typeof value === 'object' && 'type' in value && 'target' in value
  const actions = new Proxy(
    {},
    {
      get(_, name) {
        return (...args) => calls.push([name, ...args.filter((arg) => !isEvent(arg))])
      },
    },
  )
  renderGraph(host, state, actions)
  return { host, calls, state }
}

function selectedNode(extra = {}) {
  return {
    concept_id: 'metrics/gross_margin',
    node_type: 'metric',
    trust: 'unverified',
    visibility: 'private',
    content_hash: 'sha256:abc',
    commit_sha: '0abcdef',
    label: 'Gross Margin',
    description: 'Margin after discounts.',
    sources: [],
    out: [],
    in: [],
    warnings: [],
    ...extra,
  }
}

describe('graph view', () => {
  it('shows a retry notice and marks the running action disabled', () => {
    const { host, calls } = render({
      busy: 'search',
      failure: { code: 'network', status: 0, detail: 'boom', scope: '', hasToken: false },
    })
    const notice = descendants(host).find((node) => node._classes.has('notice'))
    assert.ok(notice, 'the error notice is missing')
    assert.ok(notice.textContent.includes('boom'))
    const retry = findByText(host, 'btn', 'Retry')
    assert.ok(retry, 'the retry button is missing')
    retry.click()
    assert.deepEqual(calls, [['onRetry']])
  })

  it('highlights the first query match in a result label', () => {
    const { host } = render()
    const mark = descendants(host).find((node) => node.tagName === 'MARK')
    assert.ok(mark, 'the query match was not marked')
    assert.equal(mark.textContent, 'gross')
    assert.ok(
      descendants(host).some((node) => node.textContent === 'tables/fact_sales'),
      'a non-matching result is missing',
    )
  })

  it('moves between row links with the arrow keys and wraps around', () => {
    const { host } = render({
      selected: selectedNode({
        out: [{ to_id: 'tables/fact_sales', edge_type: 'computed_from', origin: 'declared' }],
        in: [{ from_id: 'metrics/revenue', edge_type: 'derived_from', origin: 'declared' }],
      }),
    })
    const links = descendants(host).filter((node) => node._classes.has('link-btn'))
    assert.equal(links.length, 4, 'two results plus two edges')
    const [first, second, third] = links
    const event = first.dispatch('keydown', { key: 'ArrowDown' })
    assert.equal(event.defaultPrevented, true)
    assert.equal(second.focused, true)
    second.dispatch('keydown', { key: 'ArrowDown' })
    assert.equal(first.focused, true, 'ArrowDown wraps inside the result table')
    first.dispatch('keydown', { key: 'ArrowUp' })
    assert.equal(second.focused, true, 'ArrowUp wraps backwards')
    first.dispatch('keydown', { key: 'Tab' })
    assert.equal(second.focused, true, 'other keys must not move focus')
    assert.ok(third)
  })

  it('walks the neighbourhood, filters edges and asks for an answer', () => {
    const { host, calls } = render({
      selected: selectedNode({
        out: [{ to_id: 'tables/fact_sales', edge_type: 'computed_from', origin: 'declared' }],
        in: [{ from_id: 'metrics/revenue', edge_type: 'derived_from', origin: 'declared' }],
      }),
      subgraph: {
        truncated: true,
        depths: { 'metrics/gross_margin': 1, 'tables/fact_sales': 2 },
        nodes: [
          { concept_id: 'metrics/gross_margin', node_type: 'metric' },
          { concept_id: 'tables/fact_sales', node_type: 'table' },
        ],
      },
      busy: 'neighbors',
      question: 'gross margin',
      coverage: {
        coverage: 0.42,
        verdict: 'insufficient',
        minimum: 0.6,
        matched: [{ term: 'gross', concept_id: 'metrics/gross_margin', score: 0.5 }],
        gaps: [{ kind: 'missing_term', term: 'margin' }],
      },
    })

    assert.ok(descendants(host).some((node) => node.textContent === 'Truncated at the node budget.'))
    const selects = descendants(host).filter((node) => node.tagName === 'SELECT')
    selects[0].value = 'table'
    selects[0].dispatch('change')
    assert.deepEqual(calls.at(-1), ['onType', 'table'])
    const depth = selects[1]
    depth.value = '3'
    depth.dispatch('change')
    assert.deepEqual(calls.at(-1), ['onDepth', 3])

    const group = descendants(host).find((node) => node.attributes['aria-label'] === 'direction')
    group.children[0].click()
    group.children[1].click()
    assert.deepEqual(calls.slice(-2), [['onDirection', 'out'], ['onDirection', 'in']])

    const chipOf = () =>
      descendants(host).find(
        (node) => node._classes.has('chip') && node.textContent === 'computed_from',
      )
    chipOf().click()
    assert.deepEqual(calls.at(-1), ['onEdgeType', 'computed_from'])

    const links = descendants(host).filter((node) => node._classes.has('link-btn'))
    // Results (2), out edge, in edge, then the two neighbourhood rows.
    links[2].click()
    links[3].click()
    links[4].click()
    assert.deepEqual(calls.slice(-3), [
      ['onSelect', 'tables/fact_sales'],
      ['onSelect', 'metrics/revenue'],
      ['onSelect', 'metrics/gross_margin'],
    ])

    const expand = findByText(host, 'btn', 'Neighbours')
    assert.equal(expand.disabled, true)
    const check = findByText(host, 'btn', 'Check coverage')
    assert.equal(check.disabled, false)
    check.click()
    assert.deepEqual(calls.at(-1), ['onAnswer'])

    const progress = descendants(host).find((node) => node.tagName === 'PROGRESS')
    assert.equal(progress.value, '42')
    assert.ok(descendants(host).some((node) => node.textContent === '42%'))
    assert.ok(descendants(host).some((node) => node.textContent === 'No gap detected.'))
  })

  it('renders every optional part of a selected node and its edges', () => {
    const { host, calls } = render({
      selected: selectedNode({
        status: 'active',
        stale: true,
        sources: [{ id: 'src-1', resource: 'file:///one' }, { title: 'Two', resource: 'file:///two' }, { resource: 'file:///three' }],
        properties: { unit: '%' },
        computation: { runtime: 'bigquery', computation: 'select 1' },
        out: [{ from_id: 'metrics/gross_margin', to_id: 'tables/fact_sales', edge_type: 'computed_from', origin: 'declared' }],
        in: [{ from_id: 'metrics/revenue', to_id: 'metrics/gross_margin', edge_type: 'derived_from', origin: 'declared' }],
        warnings: ['dangling edge'],
      }),
      busy: 'save',
      draft: { id: 'metrics/new', node_type: 'metric', label: 'New' },
      saved: { concept_id: 'metrics/new', content_hash: 'sha256:def' },
    })

    assert.ok(descendants(host).some((node) => node.textContent === 'Margin after discounts.'))
    assert.ok(descendants(host).some((node) => node.textContent === 'src-1'))
    assert.ok(descendants(host).some((node) => node.textContent === 'Two'))
    assert.ok(descendants(host).some((node) => node.textContent === 'source'))
    assert.ok(descendants(host).some((node) => node.textContent === 'select 1'))
    assert.ok(descendants(host).some((node) => node.textContent === 'tables/fact_sales'))
    assert.ok(descendants(host).some((node) => node.textContent === 'metrics/revenue'))
    assert.ok(descendants(host).some((node) => node.textContent === 'dangling edge'))
    assert.ok(descendants(host).some((node) => node.textContent.includes('sha256:def')))

    const save = findByText(host, 'btn', 'Save node')
    assert.equal(save.disabled, true, 'a save in flight disables the button')
  })

  it('confirms a reindex and a node write before calling the action', () => {
    let confirmed = false
    dom.window.confirm = () => confirmed
    const { host, calls } = render({ draft: { id: '', node_type: '', label: '' } })

    const reindex = findByText(host, 'btn', 'Rebuild index')
    reindex.click()
    assert.deepEqual(calls, [], 'a declined confirm must not reindex')

    confirmed = true
    reindex.click()
    assert.deepEqual(calls, [['onReindex']])

    const writeInput = descendants(host)
      .filter((node) => node.tagName === 'INPUT' && node.type === 'text')
      .at(-1)
    writeInput.dispatch('input', { target: { value: 'metrics/new' } })
    assert.deepEqual(calls.at(-1), ['onDraft', 'label', 'metrics/new'])

    const save = findByText(host, 'btn', 'Save node')
    assert.equal(save.disabled, true, 'an empty id keeps save disabled')
  })

  it('keeps the draft id guard and fires the search on Enter', () => {
    const { host, calls } = render()
    const search = descendants(host).find(
      (node) => node.tagName === 'INPUT' && node.type === 'search',
    )
    search.dispatch('input', { target: { value: 'revenue' } })
    search.dispatch('keydown', { key: 'Enter' })
    search.dispatch('keydown', { key: 'Escape' })
    assert.deepEqual(calls, [['onQuery', 'revenue'], ['onSearch']])

    const question = descendants(host).filter(
      (node) => node.tagName === 'INPUT' && node.type === 'search',
    )[1]
    question.dispatch('input', { target: { value: 'revenue?' } })
    question.dispatch('keydown', { key: 'Enter' })
    assert.deepEqual(calls.slice(-2), [['onQuestion', 'revenue?'], ['onAnswer']])

    const typeSelect = descendants(host).filter((node) => node.tagName === 'SELECT')[0]
    typeSelect.value = 'table'
    typeSelect.dispatch('change')
    assert.deepEqual(calls.at(-1), ['onType', 'table'])
  })
})
