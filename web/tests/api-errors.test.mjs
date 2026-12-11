import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import {
  FAILURE_CODES,
  classifyStatus,
  describeFailure,
  networkFailure,
} from '../src/lib/api-errors.js'

describe('failure classification', () => {
  it('keeps the code list stable', () => {
    assert.deepEqual(FAILURE_CODES, [
      'network',
      'auth',
      'forbidden',
      'missing',
      'rejected',
      'rate',
      'server',
      'unknown',
    ])
  })

  it('maps transport and auth statuses onto their codes', () => {
    assert.equal(classifyStatus(0), 'network')
    assert.equal(classifyStatus(401), 'auth')
    assert.equal(classifyStatus(403), 'forbidden')
    assert.equal(classifyStatus(404), 'missing')
    assert.equal(classifyStatus(429), 'rate')
  })

  it('treats every refused-but-understood status as rejected', () => {
    for (const status of [400, 409, 413, 415, 422]) {
      assert.equal(classifyStatus(status), 'rejected', `status ${status}`)
    }
  })

  it('maps a server fault and an unusable 2xx response to server', () => {
    assert.equal(classifyStatus(500), 'server')
    assert.equal(classifyStatus(503), 'server')
    assert.equal(classifyStatus(200), 'server')
    assert.equal(classifyStatus(204), 'server')
  })

  it('falls back to unknown for anything else', () => {
    assert.equal(classifyStatus(418), 'unknown')
    assert.equal(classifyStatus(undefined), 'unknown')
  })
})

describe('network failure wrapper', () => {
  it('carries the cause message and the zero sentinel', () => {
    const error = networkFailure(new TypeError('Failed to fetch'))
    assert.equal(error.message, 'Failed to fetch')
    assert.equal(error.status, 0)
  })

  it('still produces a classifiable error without a cause message', () => {
    const error = networkFailure('boom')
    assert.equal(error.message, 'network error')
    assert.equal(error.status, 0)
  })
})

describe('describeFailure', () => {
  it('keeps the status, the verbatim detail and the requested scope', () => {
    const error = new Error('authentication required')
    error.status = 401
    assert.deepEqual(describeFailure(error, { scope: 'knowledge:read', token: 'abc' }), {
      code: 'auth',
      status: 401,
      detail: 'authentication required',
      scope: 'knowledge:read',
      hasToken: true,
    })
  })

  it('defaults a missing status to null and empty options to blanks', () => {
    assert.deepEqual(describeFailure(new Error('bad payload')), {
      code: 'unknown',
      status: null,
      detail: 'bad payload',
      scope: '',
      hasToken: false,
    })
  })

  it('tolerates a thrown non-error', () => {
    assert.deepEqual(describeFailure(undefined), {
      code: 'unknown',
      status: null,
      detail: '',
      scope: '',
      hasToken: false,
    })
  })
})
