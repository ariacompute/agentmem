import assert from 'node:assert/strict'
import { afterEach, describe, it } from 'node:test'

const saved = {
  document: globalThis.document,
  window: globalThis.window,
  navigator: globalThis.navigator,
}

afterEach(() => {
  globalThis.document = saved.document
  globalThis.window = saved.window
  globalThis.navigator = saved.navigator
})

describe('locale resolution without a browser environment', () => {
  it('falls back to the navigator language and mirrors nothing without a document', async () => {
    delete globalThis.document
    delete globalThis.window
    globalThis.navigator = { language: 'de-DE' }

    const i18n = await import(`../src/lib/i18n.js?no-window=${Date.now()}`)
    assert.equal(i18n.getLang(), 'de')
    assert.equal(i18n.initLang(), 'de')

    const seen = []
    const off = i18n.onLangChange((lang) => seen.push(lang))
    assert.equal(i18n.setLang('fr'), 'fr')
    assert.equal(i18n.setLang('klingon'), 'en')
    off()
    i18n.setLang('ja')
    assert.deepEqual(seen, ['fr', 'en'], 'unsubscribed listeners must not fire')
    assert.equal(typeof i18n.t('shell', 'navStatus'), 'string')
    assert.equal(i18n.t('missing', 'key'), undefined)
  })

  it('returns English when neither navigator nor storage knows a language', async () => {
    delete globalThis.document
    delete globalThis.window
    globalThis.navigator = {}

    const i18n = await import(`../src/lib/i18n.js?bare=${Date.now()}`)
    assert.equal(i18n.getLang(), 'en')
    assert.equal(i18n.detectLang('?lang=klingon', null), 'en')
  })
})
