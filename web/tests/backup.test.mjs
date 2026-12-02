import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import {
  ARCHIVE_RE,
  CONFLICTS,
  MODES,
  archiveNameFromFile,
  bodyCount,
  createRequest,
  downloadRequest,
  formatBytes,
  formatInterval,
  formatStamp,
  isArchiveName,
  restoreRequest,
  saveBlob,
  statusRequest,
  uploadRequest,
} from '../src/lib/api-backup.js'

const NAME = 'agentmem-backup-20261202T101500123Z.tar.gz'

describe('backup request building', () => {
  it('builds the status and create calls with the token in the header only', () => {
    const status = statusRequest('secret-value')
    assert.equal(status.url, '/v1/backup')
    assert.equal(status.init.method, 'GET')
    assert.equal(status.init.headers.Authorization, 'Bearer secret-value')
    assert.equal(status.url.includes('secret-value'), false)

    const create = createRequest('secret-value')
    assert.equal(create.url, '/v1/backup')
    assert.equal(create.init.method, 'POST')
    assert.equal(create.init.headers['Content-Type'], 'application/json')
    assert.equal(create.init.body, '{}')
    assert.equal(create.url.includes('secret-value'), false)

    assert.equal(statusRequest('').init.headers.Authorization, undefined)
  })

  it('encodes the archive name in the download URL', () => {
    const request = downloadRequest(NAME, '')
    assert.equal(request.url, `/v1/backup/archive?name=${encodeURIComponent(NAME)}`)
    assert.equal(request.init.method, 'GET')
    assert.equal('body' in request.init, false)
  })

  it('sends an upload as raw gzip', () => {
    const file = { name: NAME, size: 10 }
    const request = uploadRequest(NAME, file, 'tok')
    assert.equal(request.url, `/v1/backup/archive?name=${encodeURIComponent(NAME)}`)
    assert.equal(request.init.method, 'PUT')
    assert.equal(request.init.headers['Content-Type'], 'application/gzip')
    assert.equal(request.init.body, file)
    assert.equal(request.url.includes('tok'), false)
  })

  it('refuses an upload without a canonical name or a file', () => {
    assert.throws(() => uploadRequest('not-a-backup.tar.gz', {}, ''), /invalid archive name/)
    assert.throws(() => uploadRequest(NAME, null, ''), /no file selected/)
  })

  it('keeps the restore body explicit', () => {
    const request = restoreRequest({ name: NAME, mode: 'merge', conflict: 'skip', dryRun: true }, '')
    assert.equal(request.url, '/v1/backup/restore')
    assert.equal(request.init.method, 'POST')
    assert.deepEqual(JSON.parse(request.init.body), {
      name: NAME,
      mode: 'merge',
      conflict: 'skip',
      dry_run: true,
      force: false,
    })
    const defaults = JSON.parse(restoreRequest({ name: NAME }).init.body)
    assert.equal(defaults.mode, 'auto')
    assert.equal(defaults.conflict, 'archive')
  })
})

describe('backup derived facts', () => {
  it('accepts only the canonical archive shape', () => {
    assert.equal(ARCHIVE_RE.test(NAME), true)
    assert.equal(isArchiveName(NAME), true)
    assert.equal(isArchiveName('agentmem-backup-20261202T10150012Z.tar.gz'), false)
    assert.equal(isArchiveName('../agentmem-backup-20261202T101500123Z.tar.gz'), false)
    assert.equal(isArchiveName(''), false)
  })

  it('derives the upload name from a canonical file only', () => {
    assert.equal(archiveNameFromFile(NAME), NAME)
    assert.equal(archiveNameFromFile(` ${NAME} `), NAME)
    assert.equal(archiveNameFromFile('backup.tar.gz'), '')
    assert.equal(archiveNameFromFile(null), '')
  })

  it('formats bytes with binary units', () => {
    assert.equal(formatBytes(0), '0 B')
    assert.equal(formatBytes(1023), '1023 B')
    assert.equal(formatBytes(1024), '1.0 KiB')
    assert.equal(formatBytes(10240), '10 KiB')
    assert.equal(formatBytes(1048576), '1.0 MiB')
    assert.equal(formatBytes(4 * 1024 ** 3), '4.0 GiB')
    assert.equal(formatBytes(-1), '-')
    assert.equal(formatBytes('nope'), '-')
  })

  it('formats the scheduler interval and timestamps', () => {
    assert.equal(formatInterval(21600000), '6h')
    assert.equal(formatInterval(300000), '5m')
    assert.equal(formatInterval(500), '1s')
    assert.equal(formatInterval(0), '-')
    assert.equal(formatStamp('2026-12-02T10:15:00.123Z'), '2026-12-02 10:15:00')
    assert.equal(formatStamp(''), '-')
    assert.equal(formatStamp('not a date'), 'not a date')
  })

  it('counts bodies without trusting a malformed record', () => {
    assert.equal(bodyCount({ counts: { bodies: 3 } }), 3)
    assert.equal(bodyCount({ counts: { bodies: 0 } }), 0)
    assert.equal(bodyCount({}), 0)
    assert.equal(bodyCount(null), 0)
  })

  it('exposes exactly the server modes and policies', () => {
    assert.deepEqual(MODES, ['auto', 'exact', 'merge'])
    assert.deepEqual(CONFLICTS, ['archive', 'skip', 'fail'])
  })
})

describe('backup download sink', () => {
  it('clicks an anchor and releases the object URL', () => {
    const calls = []
    const anchor = {
      click() {
        calls.push('click')
      },
    }
    const doc = {
      createElement(tag) {
        calls.push(tag)
        return anchor
      },
    }
    const urlApi = {
      createObjectURL(blob) {
        calls.push(blob)
        return 'blob:one'
      },
      revokeObjectURL(href) {
        calls.push(href)
      },
    }
    const blob = { size: 1 }
    assert.equal(saveBlob(blob, NAME, doc, urlApi), true)
    assert.equal(anchor.href, 'blob:one')
    assert.equal(anchor.download, NAME)
    assert.equal(anchor.rel, 'noopener')
    assert.deepEqual(calls, [blob, 'a', 'click', 'blob:one'])
  })

  it('reports a missing environment instead of throwing', () => {
    const doc = { createElement: () => ({}) }
    assert.equal(saveBlob({ size: 1 }, NAME, doc, {}), false)
    assert.equal(saveBlob(null, NAME, doc, { createObjectURL: () => 'x' }), false)
  })
})
