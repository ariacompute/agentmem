import assert from 'node:assert/strict'
import { after, before, describe, it } from 'node:test'

class Node {
  constructor(tag) {
    this.tagName = String(tag).toUpperCase()
    this.children = []
    this.className = ''
    this._text = ''
  }

  get textContent() {
    return this._text + this.children.map((child) => child.textContent).join('')
  }

  set textContent(value) {
    this._text = String(value ?? '')
    this.children = []
  }

  appendChild(node) {
    this.children.push(node)
    return node
  }
}

const previousDocument = globalThis.document

before(() => {
  globalThis.document = {
    documentElement: new Node('html'),
    createElement: (tag) => new Node(tag),
    createTextNode: (text) => {
      const node = new Node('#text')
      node._text = String(text)
      return node
    },
  }
})

after(() => {
  globalThis.document = previousDocument
})

const payload = (body) => ({ ok: true, status: 200, json: async () => body })
const refusal = (status) => ({ ok: false, status, json: async () => ({}) })

describe('status snapshot', () => {
  it('keeps health visible when only the private decisions probe needs a token', async () => {
    const { loadStatusSnapshot } = await import('../src/views/status-loader.js')
    const { t } = await import('../src/lib/i18n.js')
    const seen = []
    const fakeFetch = async (url, init) => {
      seen.push([url, init])
      if (url === '/healthz') {
        return payload({ status: 'ok', postgres: 'configured', version: 'v1.0.0', commit: '1a2b3c4ffff' })
      }
      return refusal(401)
    }

    const snapshot = await loadStatusSnapshot(fakeFetch, '')
    assert.equal(snapshot.health.status, 'ok')
    assert.equal(snapshot.build, 'v1.0.0@1a2b3c4')
    assert.equal(snapshot.healthError, null)
    assert.deepEqual(snapshot.decisions, [])
    assert.deepEqual(snapshot.decisionsError, { code: 'auth' })
    assert.equal(seen[0][1], undefined, 'an empty token must not be sent to health')
    assert.equal(seen[1][1], undefined, 'an empty token must not be sent')
  })

  it('keeps decisions when health fails and sends a present token to both probes', async () => {
    const { loadStatusSnapshot } = await import('../src/views/status-loader.js')
    const { t } = await import('../src/lib/i18n.js')
    const seen = []
    const fakeFetch = async (url, init) => {
      seen.push([url, init])
      if (url === '/healthz') return refusal(500)
      return payload([{ concept_id: 'concepts/example' }])
    }

    const snapshot = await loadStatusSnapshot(fakeFetch, 'probe-token')
    assert.deepEqual(snapshot.health, {})
    assert.equal(snapshot.build, '')
    assert.deepEqual(snapshot.healthError, { code: 'badStatus' })
    assert.equal(snapshot.decisions[0].concept_id, 'concepts/example')
    assert.equal(snapshot.decisionsError, null)
    assert.equal(seen[0][1].headers.Authorization, 'Bearer probe-token')
    assert.equal(seen[1][1].headers.Authorization, 'Bearer probe-token')
  })

  it('reports a non-auth decisions failure with the generic API error', async () => {
    const { loadStatusSnapshot } = await import('../src/views/status-loader.js')
    const { t } = await import('../src/lib/i18n.js')
    const fakeFetch = async (url) => (
      url === '/healthz' ? payload({ status: 'ok', version: 'v2.0.0' }) : refusal(500)
    )

    const snapshot = await loadStatusSnapshot(fakeFetch, '')
    assert.equal(snapshot.health.status, 'ok')
    assert.equal(snapshot.build, 'v2.0.0')
    assert.deepEqual(snapshot.decisionsError, { code: 'badStatus' })
    assert.notDeepEqual(snapshot.decisionsError, { code: 'auth' })
  })

  it('keeps the raw detail of a transport failure without freezing the copy', async () => {
    const { loadStatusSnapshot } = await import('../src/views/status-loader.js')
    const fakeFetch = async (url) => {
      if (url === '/healthz') return payload({ status: 'ok', version: 'v2.0.0' })
      throw new Error('socket closed')
    }

    const snapshot = await loadStatusSnapshot(fakeFetch, '')
    assert.deepEqual(snapshot.decisionsError, { code: 'api', detail: 'socket closed' })
    assert.equal(snapshot.healthError, null)
  })

  it('hides the footer label for an unstamped build', async () => {
    const { loadStatusSnapshot } = await import('../src/views/status-loader.js')
    const fakeFetch = async (url) => (
      url === '/healthz' ? payload({ status: 'ok', version: 'dev', commit: 'unknown' }) : payload([])
    )

    const snapshot = await loadStatusSnapshot(fakeFetch, '')
    assert.equal(snapshot.build, '')
  })

  it('falls back to the bare tag when the commit is a sentinel', async () => {
    const { loadStatusSnapshot } = await import('../src/views/status-loader.js')
    const fakeFetch = async (url) => (
      url === '/healthz' ? payload({ status: 'ok', version: 'v1.5.1', commit: 'unknown' }) : payload([])
    )

    assert.equal((await loadStatusSnapshot(fakeFetch, '')).build, 'v1.5.1')
  })

  it('never renders a sentinel version, even with a real commit', async () => {
    const { loadStatusSnapshot } = await import('../src/views/status-loader.js')
    const fakeFetch = async (url) => (
      url === '/healthz' ? payload({ status: 'ok', version: 'dev', commit: '1a2b3c4' }) : payload([])
    )

    assert.equal((await loadStatusSnapshot(fakeFetch, '')).build, '')
  })

  it('renders the token hint beside the decisions, never across the health card', async () => {
    const { renderStatus } = await import('../src/views/status.js')
    const { t } = await import('../src/lib/i18n.js')
    const host = new Node('div')

    renderStatus(host, {
      health: { status: 'ok' },
      decisions: [],
      healthError: null,
      decisionsError: { code: 'auth' },
      loaded: true,
    })

    assert.equal(host.children.length, 2)
    assert.ok(host.children[0].textContent.includes('status'))
    assert.ok(host.children[0].textContent.includes('ok'))
    assert.ok(!host.children[0].textContent.includes(t('shell', 'apiError')))
    assert.ok(host.children[1].textContent.includes(t('shell', 'decisionsAuth')))
    assert.ok(!host.children[1].textContent.includes(t('shell', 'noDecisions')))
  })
})
