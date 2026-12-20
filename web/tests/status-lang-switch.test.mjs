import assert from 'node:assert/strict'
import { after, before, describe, it } from 'node:test'
import { descendants, installDom } from './helpers/dom.mjs'

let dom
let fetches

before(async () => {
  fetches = []
  dom = installDom({
    search: '?lang=en',
    fetch: async (url) => {
      fetches.push(String(url))
      if (String(url).startsWith('/healthz')) {
        return { ok: true, status: 200, json: async () => ({ status: 'ok', version: 'v1.0.0' }) }
      }
      // The private decisions probe needs a token; the workbench has none in
      // this scenario, so the auth notice is the one under test.
      return { ok: false, status: 401, json: async () => ({}) }
    },
  })
  await import('../src/main.js?status-lang-switch')
  await new Promise((resolve) => setTimeout(resolve, 0))
})

after(() => {
  dom.restore()
})

function notices() {
  return descendants(dom.app)
    .filter((node) => node._classes.has('notice'))
    .map((node) => node.textContent)
}

describe('status auth notice follows the language switch', () => {
  it('re-renders the token notice in the new language without another fetch', async () => {
    const { setLang, t } = await import('../src/lib/i18n.js')
    setLang('en')
    const en = t('shell', 'decisionsAuth')
    assert.deepEqual(notices(), [en], 'the initial snapshot must show the auth notice')

    const before = fetches.length
    setLang('de')
    const de = t('shell', 'decisionsAuth')
    assert.notEqual(de, en, 'the German copy must differ from the English one')
    assert.deepEqual(notices(), [de], 'the same stored snapshot must render in the new language')
    assert.equal(fetches.length, before, 'a language switch must not re-fetch the snapshot')

    setLang('en')
  })
})
