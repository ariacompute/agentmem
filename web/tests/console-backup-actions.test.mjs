import assert from 'node:assert/strict'
import { after, before, describe, it } from 'node:test'
import { descendants, findByAttr, findByText, installDom } from './helpers/dom.mjs'

const ARCHIVE = 'agentmem-backup-20261202T101500123Z.tar.gz'

const json = (status, body) => ({ ok: status >= 200 && status < 300, status, json: async () => body })
const noJson = (status) => ({
  ok: false,
  status,
  json: async () => {
    throw new Error('no body')
  },
})
const blob = (status) => ({ ok: true, status, blob: async () => ({ size: 3 }) })

const SNAPSHOT = {
  status: { scheduled: true, interval_ms: 3600000, keep: 3, running: false },
  archives: [
    { name: ARCHIVE, created_at: '2026-12-02T10:15:00Z', size_bytes: 10, counts: { bodies: 1 } },
  ],
}

const REPORT = { mode: 'merge', dry_run: false, applied: 1, skipped: 0, actions: [] }

let dom
let calls
let overrides
let savedUrl

function flush() {
  return new Promise((resolve) => setTimeout(resolve, 0))
}

function base(url, init) {
  const method = (init && init.method) || 'GET'
  const path = String(url).split('?')[0]
  if (path === '/v1/backup' && method === 'GET') return json(200, SNAPSHOT)
  if (path === '/v1/backup' && method === 'POST') return json(202, { ok: true })
  if (path === '/v1/backup/archive' && method === 'PUT') return json(201, { ok: true })
  if (path === '/v1/backup/archive' && method === 'GET') return blob(200)
  if (path === '/v1/backup/restore') return json(200, REPORT)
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

const app = () => dom.app
const texts = () => descendants(app()).map((node) => node.textContent)

function click(className, text) {
  const node = findByText(app(), className, text)
  assert.ok(node, `missing ${className} "${text}"`)
  node.click()
  return node
}

function blobUrlApi() {
  globalThis.URL = { createObjectURL: () => 'blob:fake', revokeObjectURL() {} }
}

before(async () => {
  dom = installDom({ search: '?lang=en&view=backup', confirm: () => true })
  calls = []
  overrides = new Map()
  savedUrl = globalThis.URL
  globalThis.fetch = fetchStub
})

after(() => {
  globalThis.URL = savedUrl
  dom.restore()
})

describe('console backup actions', () => {
  it('boots straight into the backup view', async () => {
    await import('../src/main.js?console=backup')
    await flush()
    assert.ok(texts().some((text) => text === 'Backup status'))
    assert.ok(texts().some((text) => text === ARCHIVE))
    assert.equal(calls.filter((call) => call === 'GET /v1/backup').length, 1)
  })

  it('runs a manual backup and reloads the archive list', async () => {
    click('btn', 'Create backup now')
    await flush()
    assert.ok(calls.includes('POST /v1/backup'))
    assert.ok(calls.filter((call) => call === 'GET /v1/backup').length >= 2)
  })

  it('ignores an upload click before a file is picked, then streams the file', async () => {
    const before = calls.filter((call) => call === 'PUT /v1/backup/archive').length
    click('btn', 'Upload')
    await flush()
    assert.equal(calls.filter((call) => call === 'PUT /v1/backup/archive').length, before)

    const fileInput = descendants(app()).find((node) => node.tagName === 'INPUT' && node.type === 'file')
    const file = { name: ARCHIVE }
    fileInput.files = [file]
    fileInput.dispatch('change')
    const nameInput = descendants(app()).find(
      (node) => node.tagName === 'INPUT' && node.type === 'text',
    )
    assert.equal(nameInput.value, ARCHIVE)

    nameInput.value = ARCHIVE
    nameInput.dispatch('input')
    click('btn', 'Upload')
    await flush()
    assert.ok(calls.includes('PUT /v1/backup/archive'))
  })

  it('downloads a successful archive through a temporary object URL', async () => {
    blobUrlApi()
    click('btn', 'Download')
    await flush()
    assert.ok(calls.includes('GET /v1/backup/archive'))
    assert.ok(!descendants(app()).some((node) => node._classes.has('notice')))
  })

  it('reports a download refusal with the server detail or the status code', async () => {
    overrides.set('GET /v1/backup/archive', () => json(500, { error: 'download failed' }))
    click('btn', 'Download')
    await flush()
    assert.ok(texts().some((text) => text.includes('download failed')))

    overrides.set('GET /v1/backup/archive', () => noJson(502))
    click('btn', 'Download')
    await flush()
    assert.ok(texts().some((text) => text.includes('HTTP 502')))
  })

  it('reports when the environment cannot save a downloaded blob', async () => {
    globalThis.URL = { createObjectURL: undefined }
    click('btn', 'Download')
    await flush()
    assert.ok(texts().some((text) => text.includes('API returned a non-2xx status')))
    blobUrlApi()
  })

  it('applies a restore and renders the report', async () => {
    const selects = descendants(app()).filter((node) => node.tagName === 'SELECT')
    selects[0].value = ARCHIVE
    selects[0].dispatch('change')
    selects[1].value = 'merge'
    selects[1].dispatch('change')
    selects[2].value = 'skip'
    selects[2].dispatch('change')

    click('btn', 'Restore archive')
    await flush()
    assert.ok(calls.includes('POST /v1/backup/restore'))
    assert.ok(texts().some((text) => text === 'apply'))
    assert.ok(texts().some((text) => text === 'merge'))
  })

  it('keeps a restore failure visible', async () => {
    overrides.set('POST /v1/backup/restore', () => json(500, { error: 'restore failed' }))
    click('btn', 'Restore archive')
    await flush()
    assert.ok(texts().some((text) => text.includes('restore failed')))
  })

  it('reloads after a failed manual backup instead of keeping a stale notice', async () => {
    const loads = calls.filter((call) => call === 'GET /v1/backup').length
    overrides.set('POST /v1/backup', () => json(500, { error: 'create failed' }))
    click('btn', 'Create backup now')
    await flush()
    assert.ok(calls.includes('POST /v1/backup'))
    assert.ok(calls.filter((call) => call === 'GET /v1/backup').length > loads)
  })

  it('keeps a failed upload call and then reloads', async () => {
    const loads = calls.filter((call) => call === 'GET /v1/backup').length
    const fileInput = descendants(app()).find((node) => node.tagName === 'INPUT' && node.type === 'file')
    fileInput.files = [{ name: ARCHIVE }]
    fileInput.dispatch('change')
    overrides.set('PUT /v1/backup/archive', () => json(500, { error: 'upload failed' }))
    click('btn', 'Upload')
    await flush()
    assert.ok(calls.filter((call) => call === 'PUT /v1/backup/archive').length >= 2)
    assert.ok(calls.filter((call) => call === 'GET /v1/backup').length > loads)
  })

  it('shows load failures from the refresh control', async () => {
    overrides.set('GET /v1/backup', () => json(500, { error: 'load failed' }))
    findByAttr(app(), 'aria-label', 'Refresh').click()
    await flush()
    assert.ok(texts().some((text) => text.includes('load failed')))

    overrides.set('GET /v1/backup', () => json(200, []))
    findByAttr(app(), 'aria-label', 'Refresh').click()
    await flush()
    assert.ok(texts().some((text) => text.includes('API returned a non-2xx status')))

    overrides.set('GET /v1/backup', () => noJson(503))
    findByAttr(app(), 'aria-label', 'Refresh').click()
    await flush()
    assert.ok(texts().some((text) => text.includes('HTTP 503')))
  })

  it('explains an authentication failure with the audit scope and a token field', async () => {
    overrides.set('GET /v1/backup', () => json(401, { error: 'authentication required' }))
    findByAttr(app(), 'aria-label', 'Refresh').click()
    await flush()

    assert.ok(texts().some((text) => text === 'Access token required'))
    assert.ok(texts().some((text) => text.includes('audit:read')))
    assert.ok(texts().some((text) => text.includes('authentication required')))
    assert.ok(descendants(app()).some((node) => node.tagName === 'INPUT' && node.type === 'password'))
  })

  it('explains a vanished archive on a 404', async () => {
    overrides.set('GET /v1/backup', () => json(404, { error: 'archive not found' }))
    findByAttr(app(), 'aria-label', 'Refresh').click()
    await flush()
    assert.ok(texts().some((text) => text === 'Archive not found'))
  })

  it('reports a network failure for a load and for a download', async () => {
    overrides.set('GET /v1/backup', () => {
      throw new Error('offline')
    })
    findByAttr(app(), 'aria-label', 'Refresh').click()
    await flush()
    assert.ok(texts().some((text) => text === 'Cannot reach the AgentMem API'))

    overrides.set('GET /v1/backup/archive', () => {
      throw new Error('offline')
    })
    click('btn', 'Download')
    await flush()
    assert.ok(texts().some((text) => text === 'Cannot reach the AgentMem API'))
  })

  it('returns early when a download has no name', async () => {
    const callsBefore = calls.filter((call) => call === 'GET /v1/backup/archive').length
    overrides.set('GET /v1/backup', () => json(200, { ...SNAPSHOT, archives: [{ name: '' }] }))
    findByAttr(app(), 'aria-label', 'Refresh').click()
    await flush()
    click('btn', 'Download')
    await flush()
    assert.equal(calls.filter((call) => call === 'GET /v1/backup/archive').length, callsBefore)
  })

  it('opens the API docs from the failure notice', async () => {
    overrides.set('GET /v1/backup', () => json(401, { error: 'authentication required' }))
    findByAttr(app(), 'aria-label', 'Refresh').click()
    await flush()
    findByText(app(), 'btn', 'Open API docs').click()
    assert.ok(descendants(app()).some((node) => node._classes.has('endpoint-row')))
  })
})
