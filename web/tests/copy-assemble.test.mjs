import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { assembleCopy } from '../src/lib/copy/assemble.js'

describe('copy table assembler', () => {
  it('maps each row onto the key order', () => {
    const copy = assembleCopy(
      { en: ['a', 'b'], fr: ['A', 'B'] },
      ['first', 'second'],
      'demo-copy',
    )
    assert.deepEqual(copy, {
      en: { first: 'a', second: 'b' },
      fr: { first: 'A', second: 'B' },
    })
  })

  it('rejects a row whose length does not match the key list', () => {
    assert.throws(
      () => assembleCopy({ en: ['only-one'] }, ['first', 'second'], 'demo-copy'),
      /demo-copy\.en has 1 of 2 strings/,
    )
  })
})
