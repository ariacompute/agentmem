import assert from 'node:assert/strict'
import { afterEach, describe, it } from 'node:test'

const saved = {
  document: globalThis.document,
  window: globalThis.window,
}

afterEach(() => {
  globalThis.document = saved.document
  globalThis.window = saved.window
})

describe('theme boot under a hostile environment', () => {
  it('boots without a document or storage at all', async () => {
    delete globalThis.document
    delete globalThis.window

    const theme = await import(`../src/lib/theme.js?bare=${Date.now()}`)
    assert.equal(theme.initTheme(), 'dark')
    assert.equal(theme.setTheme('light'), 'light')
    assert.equal(theme.setTheme('solar'), 'dark')
  })

  it('treats throwing storage and media queries as "no preference"', async () => {
    globalThis.document = { documentElement: { dataset: {} } }
    globalThis.window = {
      localStorage: {
        getItem() {
          throw new Error('blocked')
        },
        setItem() {
          throw new Error('quota')
        },
      },
      matchMedia() {
        throw new Error('unsupported')
      },
    }

    const theme = await import(`../src/lib/theme.js?throwing=${Date.now()}`)
    assert.equal(theme.initTheme(), 'dark')
    assert.equal(theme.setTheme('light'), 'light', 'a failed write still applies this session')
  })

  it('follows the OS at runtime until the operator stores a choice', async () => {
    let osLight = true
    let onChange = null
    const store = new Map()
    globalThis.document = { documentElement: { dataset: {} } }
    globalThis.window = {
      localStorage: {
        getItem: (key) => store.get(key) ?? null,
        setItem: (key, value) => store.set(key, value),
      },
      matchMedia: () => ({
        get matches() {
          return osLight
        },
        addEventListener(type, fn) {
          if (type === 'change') onChange = fn
        },
      }),
    }

    const theme = await import(`../src/lib/theme.js?media=${Date.now()}`)
    assert.equal(theme.initTheme(), 'light')
    assert.ok(onChange, 'the OS listener was not registered')

    osLight = false
    onChange()
    assert.equal(theme.getTheme(), 'dark')

    theme.setTheme('light')
    osLight = false
    onChange()
    assert.equal(theme.getTheme(), 'light', 'a stored choice outranks the OS')
  })
})
