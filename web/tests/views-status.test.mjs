import assert from 'node:assert/strict'
import { after, before, describe, it } from 'node:test'
import { descendants, installDom } from './helpers/dom.mjs'

let dom
let setLang
let renderStatus

before(async () => {
  dom = installDom()
  ;({ setLang } = await import('../src/lib/i18n.js'))
  ;({ renderStatus } = await import('../src/views/status.js'))
  setLang('en')
})

after(() => {
  dom.restore()
})

function render(state) {
  const host = dom.document.createElement('div')
  renderStatus(host, state)
  return host
}

describe('status view', () => {
  it('renders health fields and every decision field, with placeholders for gaps', () => {
    const host = render({
      health: { status: 'ok', postgres: 'configured' },
      decisions: [
        {
          concept_id: 'metrics/gross_margin',
          rule_id: 'graph.query',
          source: 'rule',
          targets: ['tables/fact_sales'],
          confidence: 0.91,
        },
        {},
      ],
      healthError: '',
      decisionsError: '',
      loaded: true,
    })

    const rows = descendants(host).filter((node) => node._classes.has('kv'))
    assert.deepEqual(
      rows.slice(0, 2).map((row) => row.textContent),
      ['statusok', 'postgresconfigured'],
    )
    const decisions = descendants(host).filter((node) => node._classes.has('kv'))
    assert.equal(decisions.length, 4)
    assert.ok(
      decisions.some((row) => row.textContent.includes('metrics/gross_margin')),
      'a decision id is missing',
    )
    const placeholder = decisions.at(-1)
    assert.ok(placeholder.textContent.includes('(query)'), 'empty ids need the query placeholder')
    assert.ok(placeholder.textContent.includes('- · - · '), 'empty rule/source need dashes')
    assert.ok(placeholder.textContent.includes('confidence=-'), 'a missing confidence needs a dash')
    assert.equal(descendants(host).find((node) => node._classes.has('count')).textContent, '2')
  })

  it('shows both probe errors next to their own card', () => {
    const host = render({
      health: {},
      decisions: [],
      healthError: 'health failed',
      decisionsError: 'token required',
      loaded: true,
    })
    const notices = descendants(host).filter((node) => node._classes.has('notice'))
    assert.deepEqual(
      notices.map((node) => node.textContent),
      ['health failed', 'token required'],
    )
  })

  it('distinguishes loading from a loaded but empty snapshot', () => {
    const loading = render({ health: {}, decisions: [], healthError: '', decisionsError: '', loaded: false })
    assert.ok(
      descendants(loading).some((node) => node._classes.has('empty') && node.textContent === 'Loading…'),
      'the loading placeholder is missing',
    )

    const empty = render({ health: {}, decisions: [], healthError: '', decisionsError: '', loaded: true })
    const empties = descendants(empty)
      .filter((node) => node._classes.has('empty'))
      .map((node) => node.textContent)
    assert.deepEqual(empties, ['Not loaded yet', 'No decisions recorded'])
  })
})
