import assert from 'node:assert/strict'
import { after, before, describe, it } from 'node:test'
import { descendants, findByText, installDom } from './helpers/dom.mjs'

let dom
let setLang
let buildFailureNotice

before(async () => {
  dom = installDom()
  ;({ setLang } = await import('../src/lib/i18n.js'))
  ;({ buildFailureNotice } = await import('../src/views/failure-notice.js'))
  setLang('en')
})

after(() => {
  dom.restore()
})

function actions() {
  const calls = []
  return {
    calls,
    onRetry: () => calls.push('retry'),
    onOpenDocs: () => calls.push('docs'),
  }
}

function render(failure, page) {
  const acts = actions()
  const host = dom.document.createElement('div')
  host.appendChild(buildFailureNotice(failure, acts, page))
  return { host, acts }
}

function hasText(host, text) {
  return descendants(host).some((node) => node.textContent === text)
}

function steps(host) {
  return descendants(host).filter((node) => node.tagName === 'LI')
}

describe('failure notice', () => {
  it('walks an unauthenticated reader through the token and retries', () => {
    const { host, acts } = render(
      {
        code: 'auth',
        status: 401,
        detail: 'authentication required',
        scope: 'knowledge:read',
        hasToken: false,
      },
      'graph',
    )

    assert.ok(hasText(host, 'Access token required'))
    assert.ok(hasText(host, 'No token is stored in this tab yet.'))
    assert.equal(steps(host).length, 4)
    assert.ok(
      descendants(host).some(
        (node) => node._classes.has('failure-scope') && node.textContent.includes('knowledge:read'),
      ),
    )
    assert.ok(
      descendants(host).some(
        (node) => node._classes.has('failure-detail') && node.textContent.includes('authentication required'),
      ),
    )

    const input = descendants(host).find((node) => node.tagName === 'INPUT')
    assert.equal(input.type, 'password')
    assert.equal(input.attributes['aria-label'], 'Access token')

    input.value = '  tok-123  '
    findByText(host, 'btn', 'Save token and retry').click()
    assert.equal(dom.session.get('agentmem.token'), 'tok-123')
    assert.deepEqual(acts.calls, ['retry'])

    findByText(host, 'btn', 'Open API docs').click()
    findByText(host, 'btn', 'Retry').click()
    assert.deepEqual(acts.calls, ['retry', 'docs', 'retry'])
  })

  it('notes a stored token and hides the scope line when none was needed', () => {
    const { host } = render(
      { code: 'auth', status: 401, detail: 'authentication required', scope: '', hasToken: true },
      'backup',
    )

    assert.ok(hasText(host, 'A token is stored in this tab, but the server rejected it.'))
    assert.equal(steps(host).length, 4)
    assert.ok(!descendants(host).some((node) => node._classes.has('failure-scope')))
  })

  it('shows the scope for a valid token that lacks permission', () => {
    const { host } = render(
      {
        code: 'forbidden',
        status: 403,
        detail: 'permission denied',
        scope: 'audit:read',
        hasToken: true,
      },
      'backup',
    )

    assert.ok(hasText(host, 'Permission denied'))
    assert.equal(steps(host).length, 3)
    assert.ok(
      descendants(host).some(
        (node) => node._classes.has('failure-scope') && node.textContent.includes('audit:read'),
      ),
    )
  })

  it('explains a disabled graph without offering a token field', () => {
    const { host, acts } = render(
      { code: 'missing', status: 404, detail: 'not found', scope: 'knowledge:read', hasToken: false },
      'graph',
    )

    assert.ok(hasText(host, 'Graph is not available'))
    assert.equal(steps(host).length, 2)
    assert.ok(!descendants(host).some((node) => node.tagName === 'INPUT'))
    assert.ok(!findByText(host, 'btn', 'Open API docs'))
    findByText(host, 'btn', 'Retry').click()
    assert.deepEqual(acts.calls, ['retry'])
  })

  it('explains a vanished archive on the backup page', () => {
    const { host } = render(
      { code: 'missing', status: 404, detail: 'archive not found', scope: 'audit:read', hasToken: true },
      'backup',
    )

    assert.ok(hasText(host, 'Archive not found'))
    assert.equal(steps(host).length, 1)
  })

  it('explains a rejected backup request', () => {
    const { host } = render(
      {
        code: 'rejected',
        status: 400,
        detail: 'backup request rejected',
        scope: 'migrate:run',
        hasToken: true,
      },
      'backup',
    )

    assert.ok(hasText(host, 'Backup is not available'))
    assert.equal(steps(host).length, 2)
  })

  it('falls back to the server wording for a rejected graph write', () => {
    const { host } = render(
      {
        code: 'rejected',
        status: 422,
        detail: 'graph writes require the builtin backend',
        scope: 'graph:write',
        hasToken: true,
      },
      'graph',
    )

    assert.ok(hasText(host, 'The server could not answer'))
    assert.equal(steps(host).length, 1)
  })

  it('names the shared codes and drops an empty detail', () => {
    const titles = {
      rate: 'Too many requests',
      server: 'The server could not answer',
      network: 'Cannot reach the AgentMem API',
      unknown: 'Unexpected response',
    }
    for (const [code, title] of Object.entries(titles)) {
      const { host } = render({ code, status: null, detail: '', scope: '', hasToken: false })
      assert.ok(hasText(host, title), `${code} title`)
      assert.equal(steps(host).length, 1, `${code} step`)
      assert.ok(!descendants(host).some((node) => node._classes.has('failure-detail')), `${code} detail`)
    }
  })

  it('uses the unknown copy for a code it does not know', () => {
    const { host } = render({ code: 'bogus', status: null, detail: 'boom', scope: '', hasToken: false })
    assert.ok(hasText(host, 'Unexpected response'))
    assert.ok(
      descendants(host).some(
        (node) => node._classes.has('failure-detail') && node.textContent.includes('boom'),
      ),
    )
  })
})
