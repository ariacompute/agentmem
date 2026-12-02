import assert from 'node:assert/strict'
import { after, afterEach, before, describe, it } from 'node:test'
import { descendants, findByText, installDom } from './helpers/dom.mjs'

let dom
let setLang
let buildTryIt
let cleanupTryIt

before(async () => {
  dom = installDom()
  ;({ setLang } = await import('../src/lib/i18n.js'))
  ;({ buildTryIt, cleanupTryIt } = await import('../src/views/try-it.js'))
  setLang('en')
})

afterEach(() => {
  cleanupTryIt()
  dom.window.confirm = () => true
})

after(() => {
  dom.restore()
})

function flush() {
  return new Promise((resolve) => setTimeout(resolve, 0))
}

function headers(entries) {
  const map = new Map(entries)
  map.forEach = function forEach(fn) {
    for (const [key, value] of this) fn(value, key)
  }
  return map
}

function response(status, body, entries = [['content-type', 'application/json']]) {
  return { status, headers: headers(entries), text: async () => body }
}

const GET_EP = { method: 'GET', path: '/v1/graph', request: '' }
const POST_EP = {
  method: 'POST',
  path: '/v1/graph/answerability',
  request: '{"question":"gross margin"}',
}

describe('try-it panel', () => {
  it('renders a simple GET, sends it and formats the response', async () => {
    const seen = []
    globalThis.fetch = async (url, init) => {
      seen.push([url, init])
      return response(200, '{"verdict":"partial"}', [
        ['content-type', 'application/json'],
        ['server', 'hidden'],
      ])
    }
    const section = buildTryIt(GET_EP, { write: false, query: {} })
    assert.ok(descendants(section).some((node) => node._classes.has('is-simple')))
    assert.ok(descendants(section).some((node) => node.textContent === 'Nothing sent yet. The response appears here.'))

    findByText(section, 'btn', 'Send request').click()
    await flush()

    assert.equal(seen.length, 1)
    assert.equal(seen[0][0], '/v1/graph')
    assert.equal(seen[0][1].method, 'GET')
    assert.equal(seen[0][1].body, undefined)
    assert.ok(descendants(section).some((node) => node.textContent.includes('"verdict": "partial"')))
    assert.ok(descendants(section).some((node) => node.textContent === '200'))
    assert.ok(descendants(section).some((node) => node.textContent === 'content-type'))
    assert.ok(!descendants(section).some((node) => node.textContent === 'server'), 'noise headers stay hidden')
  })

  it('keeps every token field in sync and persists the value in sessionStorage', () => {
    const first = buildTryIt(GET_EP, { query: {} })
    const second = buildTryIt(GET_EP, { query: {} })
    const inputOf = (panel) =>
      descendants(panel).find((node) => node.tagName === 'INPUT' && node.type === 'password')
    const badgeOf = (panel) => descendants(panel).find((node) => node._classes.has('try-badge'))

    const firstInput = inputOf(first)
    firstInput.value = '  secret-token  '
    firstInput.dispatch('input')
    assert.equal(dom.session.get('agentmem.token'), 'secret-token')
    assert.equal(inputOf(second).value, 'secret-token')
    assert.equal(badgeOf(first).textContent, 'set')
    assert.equal(badgeOf(second).textContent, 'set')

    const secondInput = inputOf(second)
    secondInput.value = ''
    secondInput.dispatch('input')
    assert.equal(dom.session.has('agentmem.token'), false)
    assert.equal(inputOf(first).value, '')
    assert.equal(badgeOf(first).textContent, 'not set')
  })

  it('gates a write on the confirmation box and returns the draft', async () => {
    const drafted = []
    const seen = []
    globalThis.fetch = async (url, init) => {
      seen.push([url, init])
      return response(204, '')
    }
    const section = buildTryIt(
      POST_EP,
      { write: true, query: { limit: 5 } },
      { query: { limit: '9' }, body: '{"question":"why"}', confirmed: false },
      (draft) => drafted.push(draft),
    )

    assert.ok(descendants(section).some((node) => node.textContent === 'WRITE'))
    const send = findByText(section, 'btn', 'Send request')
    assert.equal(send.disabled, true, 'an unconfirmed write must not send')
    assert.equal(send.attributes.title, 'I understand this request changes state')

    const queryInput = descendants(section).find(
      (node) => node.tagName === 'INPUT' && node.dataset.name === 'limit',
    )
    assert.equal(queryInput.value, '9')
    queryInput.value = '11'
    queryInput.dispatch('input')
    assert.deepEqual(drafted.at(-1).query, { limit: '11' })

    const area = descendants(section).find((node) => node.tagName === 'TEXTAREA')
    assert.equal(area.value, '{"question":"why"}')
    area.value = '{"question":"changed"}'
    area.dispatch('input')
    assert.equal(drafted.at(-1).body, '{"question":"changed"}')

    const confirm = descendants(section).find((node) => node.type === 'checkbox')
    confirm.checked = true
    confirm.dispatch('change')
    assert.equal(drafted.at(-1).confirmed, true)
    assert.equal(send.disabled, false)

    const run = area.dispatch('keydown', { key: 'Enter', metaKey: true })
    assert.equal(run.defaultPrevented, true)
    await flush()
    assert.equal(seen.length, 1)
    assert.equal(seen[0][0], '/v1/graph/answerability?limit=11')
    assert.equal(seen[0][1].body, '{"question":"changed"}')

    findByText(section, 'btn', 'Reset').click()
    assert.equal(descendants(section).find((node) => node.type === 'checkbox').checked, false)
    assert.equal(descendants(section).find((node) => node.tagName === 'TEXTAREA').value, POST_EP.request)
    assert.equal(drafted.at(-1).body, POST_EP.request)
    assert.equal(send.disabled, true, 'a reset clears the confirmation')
  })

  it('refuses a raw transport and says why', () => {
    const section = buildTryIt(
      { method: 'GET', path: '/v1/backup/archive', request: '' },
      { raw: true, query: {} },
    )
    const send = findByText(section, 'btn', 'Send request')
    assert.equal(send.disabled, true)
    assert.ok(send.attributes.title.includes('Binary transfer'))
    assert.ok(descendants(section).some((node) => node.textContent.includes('Binary transfer')))
  })

  it('shows a fixed network error and re-enables the button', async () => {
    globalThis.fetch = async () => {
      throw new Error('should not leak: https://user:pass@example.test')
    }
    const section = buildTryIt(GET_EP, { query: {} })
    findByText(section, 'btn', 'Send request').click()
    await flush()
    assert.ok(
      descendants(section).some(
        (node) => node.textContent === 'Network error: the request did not reach the API.',
      ),
    )
    assert.ok(!descendants(section).some((node) => node.textContent.includes('user:pass')))
    assert.equal(findByText(section, 'btn', 'Send request').disabled, false)
  })

  it('marks a truncated body and explains an auth failure', async () => {
    globalThis.fetch = async () => response(401, 'x'.repeat(64 * 1024 + 10), [
      ['content-type', 'text/plain'],
      ['www-authenticate', 'Bearer'],
    ])
    const section = buildTryIt(GET_EP, { query: {} })
    findByText(section, 'btn', 'Send request').click()
    await flush()
    assert.ok(descendants(section).some((node) => node.textContent === 'Response truncated for display.'))
    assert.ok(
      descendants(section).some(
        (node) => node.textContent === 'Authentication required: add a bearer token above.',
      ),
    )
  })

  it('falls back to Date.now when performance is unavailable', async () => {
    const saved = globalThis.performance
    delete globalThis.performance
    try {
      globalThis.fetch = async () => response(200, '{}')
      const section = buildTryIt(GET_EP, { query: {} })
      findByText(section, 'btn', 'Send request').click()
      await flush()
      assert.ok(descendants(section).some((node) => node.textContent.endsWith(' ms')))
    } finally {
      globalThis.performance = saved
    }
  })
})
