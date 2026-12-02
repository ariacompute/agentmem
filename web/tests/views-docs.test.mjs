import assert from 'node:assert/strict'
import { after, before, describe, it } from 'node:test'
import { descendants, installDom } from './helpers/dom.mjs'

let dom
let setLang
let renderDocs
let cleanupDocs
let endpoints
let endpointGroups
let tryMeta
let sections

before(async () => {
  dom = installDom()
  ;({ setLang } = await import('../src/lib/i18n.js'))
  ;({ renderDocs, cleanupDocs } = await import('../src/views/docs.js'))
  ;({ endpoints, endpointGroups, tryMeta, docsSections: sections } = await import('../src/lib/api-content.js'))
  setLang('en')
})

after(() => {
  cleanupDocs()
  dom.restore()
})

function render(overrides = {}) {
  const host = dom.document.createElement('div')
  const state = { open: {}, drafts: {}, ...overrides }
  const calls = []
  const actions = {
    onToggle: (key) => calls.push(['toggle', key]),
    onDraft: (key, draft) => calls.push(['draft', key, draft]),
  }
  renderDocs(host, state, actions)
  return { host, calls, state }
}

function firstEndpoint() {
  const group = endpointGroups[0].id
  return endpoints.find((entry) => entry.group === group)
}

describe('API documentation view', () => {
  it('builds the index, the sections and the scroll spy', () => {
    const { host } = render()
    assert.ok(dom.document.getElementById('sec-overview'))
    assert.ok(dom.document.getElementById('sec-endpoints'))
    assert.ok(dom.document.getElementById('sec-errors'))
    assert.equal(descendants(host).filter((node) => node._classes.has('endpoint-row')).length, endpoints.length)

    for (const section of sections) {
      const node = dom.document.getElementById(`sec-${section.id}`)
      if (node) node._rect = { top: 500 }
    }
    const overview = dom.document.getElementById('sec-overview')
    const endpointsSection = dom.document.getElementById('sec-endpoints')
    endpointsSection._rect = { top: 100 }

    const items = descendants(host).filter((node) => node._classes.has('index-item'))
    assert.equal(items.length, sections.length)
    items[0].click()
    assert.deepEqual(overview.scrolledIntoView, { behavior: 'smooth', block: 'start' })

    dom.window.dispatchEvent('scroll')
    assert.equal(items[0]._classes.has('active'), false)
    assert.equal(items[1]._classes.has('active'), true, 'the scroll spy follows the section in view')
  })

  it('toggles a row from the row and from its button, and records the draft', () => {
    const first = firstEndpoint()
    const key = `${first.method} ${first.path}`
    const { host, calls } = render()
    const row = descendants(host).find((node) => node._classes.has('endpoint-row'))
    row.click()
    assert.deepEqual(calls, [['toggle', key]])

    const toggle = row.children.at(-1).children[0]
    toggle.click()
    assert.deepEqual(calls.at(-1), ['toggle', key])
    assert.equal(calls.length, 2)
  })

  it('renders the samples and the workbench for an open endpoint', () => {
    const [key] = Object.entries(tryMeta).find(
      ([, meta]) => meta && meta.query && Object.keys(meta.query).length > 0,
    )
    const { host, calls } = render({ open: { [key]: true } })
    const detail = descendants(host).find((node) => node._classes.has('endpoint-detail'))
    assert.ok(detail, 'the detail row is missing')
    assert.ok(descendants(detail).some((node) => node._classes.has('try')))
    assert.ok(descendants(detail).some((node) => node._classes.has('code')))

    const query = descendants(detail).find(
      (node) => node.tagName === 'INPUT' && node.dataset.name,
    )
    assert.ok(query, 'the query field is missing')
    query.value = '9'
    query.dispatch('input')
    const drafts = calls.filter(([name]) => name === 'draft')
    assert.ok(drafts.length >= 1)
    assert.equal(drafts.at(-1)[1], key)
    assert.equal(drafts.at(-1)[2].confirmed, false)
    dom.session.clear()
  })
})
