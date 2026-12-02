// Shared builder for the per-language copy tables.
//
// Each `*-copy.js` module keeps one row per language, in key order. This helper
// turns those rows into the dictionaries the shell consumes, and refuses a row
// of the wrong length so a missing translation fails at import time instead of
// rendering a blank label.
export function assembleCopy(table, keys, label) {
  const out = {}
  for (const [code, values] of Object.entries(table)) {
    if (values.length !== keys.length) {
      throw new Error(`${label}.${code} has ${values.length} of ${keys.length} strings`)
    }
    out[code] = Object.fromEntries(keys.map((key, i) => [key, values[i]]))
  }
  return out
}
