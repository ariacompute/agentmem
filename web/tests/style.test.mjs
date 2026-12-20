import assert from 'node:assert/strict'
import { readFileSync, readdirSync, statSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, it } from 'node:test'

const WEB = fileURLToPath(new URL('../', import.meta.url))
const SRC = join(WEB, 'src')
const ASSETS = join(WEB, 'assets')
const INDEX = join(WEB, 'index.html')

// Any hue word here would mean the monochrome design has started to drift.
const HUE_WORDS = [
  'blue',
  'purple',
  'violet',
  'cyan',
  'teal',
  'green',
  'yellow',
  'red',
  'orange',
  'pink',
  'magenta',
  'indigo',
  'lime',
  'amber',
  'turquoise',
  'navy',
  'maroon',
  'olive',
  'crimson',
  'salmon',
  'gold',
  'bronze',
]

function walk(dir) {
  const out = []
  for (const entry of readdirSync(dir)) {
    const path = join(dir, entry)
    if (statSync(path).isDirectory()) out.push(...walk(path))
    else if (/\.(js|css|svg)$/.test(entry)) out.push(path)
  }
  return out
}

const FILES = [...walk(SRC), ...walk(ASSETS), INDEX]

function hexSamples(source) {
  const samples = []
  const re = /#([0-9a-fA-F]{3,8})\b/g
  let match
  while ((match = re.exec(source))) samples.push(match[1])
  return samples
}

function channelsOf(hex) {
  if (hex.length === 3 || hex.length === 4) {
    return hex.slice(0, 3).split('').map((char) => parseInt(char + char, 16))
  }
  return [hex.slice(0, 2), hex.slice(2, 4), hex.slice(4, 6)].map((part) => parseInt(part, 16))
}

describe('monochrome guard', () => {
  it('scans the whole source tree and the document', () => {
    assert.ok(FILES.length > 8, `only ${FILES.length} files scanned`)
  })

  it('uses only grey hex colours (R === G === B)', () => {
    for (const file of FILES) {
      for (const hex of hexSamples(readFileSync(file, 'utf8'))) {
        const [r, g, b] = channelsOf(hex)
        assert.equal(r, g, `${file}: #${hex} is not grey`)
        assert.equal(g, b, `${file}: #${hex} is not grey`)
      }
    }
  })

  it('uses only neutral rgb()/rgba() channels', () => {
    const re = /(?:rgba?|hsla?)\(([^)]*)\)/g
    for (const file of FILES) {
      const source = readFileSync(file, 'utf8')
      let match
      while ((match = re.exec(source))) {
        const parts = match[1].split(',').map((part) => parseFloat(part))
        if (parts.length < 3 || parts.slice(0, 3).some(Number.isNaN)) continue
        const [a, b, c] = parts.slice(0, 3)
        const neutral = a === b && b === c
        const ends = (a === 0 || a === 255) && (b === 0 || b === 255) && (c === 0 || c === 255)
        assert.ok(neutral || ends, `${file}: ${match[0]} is not neutral`)
      }
    }
  })

  it('never mentions a hue word', () => {
    for (const file of FILES) {
      const source = readFileSync(file, 'utf8').toLowerCase()
      for (const word of HUE_WORDS) {
        assert.equal(new RegExp(`\\b${word}\\b`).test(source), false, `${file} mentions "${word}"`)
      }
    }
  })
})

describe('Aria Compute badge', () => {
  const light = readFileSync(join(ASSETS, 'favicon.svg'), 'utf8')
  const dark = readFileSync(join(ASSETS, 'favicon-dark.svg'), 'utf8')

  it('reuses the same mark in both browser chrome themes', () => {
    for (const [name, svg] of [['light', light], ['dark', dark]]) {
      assert.match(svg, /viewBox="1 1 62 62"/, `${name} favicon has the wrong viewBox`)
      for (const stroke of ['M12 53 23 11', 'cx="41" cy="37" r="11"', 'M51 54V27']) {
        assert.ok(svg.includes(stroke), `${name} favicon is missing ${stroke}`)
      }
    }
    assert.match(light, /fill="#0d0d0d"/)
    assert.match(light, /stroke="#f5f5f5"/)
    assert.match(dark, /fill="#f5f5f5"/)
    assert.match(dark, /stroke="#0d0d0d"/)
  })
})

describe('light and dark themes', () => {
  const css = readFileSync(join(SRC, 'style.css'), 'utf8')

  it('defines both themes on the same grey token set', () => {
    assert.match(css, /\[data-theme='light'\]/)
    assert.match(css, /color-scheme:\s*dark/)
    assert.match(css, /color-scheme:\s*light/)
    for (const token of ['--bg-base', '--bg-surface', '--text-1', '--accent', '--code-bg']) {
      assert.ok(css.includes(token), `${token} is missing`)
    }
  })

  it('resolves the theme before the first paint', () => {
    const html = readFileSync(INDEX, 'utf8')
    assert.match(html, /dataset\.theme/)
    assert.match(html, /prefers-color-scheme/)
    assert.match(html, /agentmem\.theme/)
    assert.match(html, /rel="stylesheet" href="\.\/src\/style\.css"/)
    assert.equal(html.includes('<style'), false, 'styles must live in style.css, not inline')
  })
})

// The v13 element-level pass drove impeccable's primary findings to zero by
// fixing four classes of problem: tiny functional text, unbounded docs line
// length, a bordered scroll container nested inside a card, and a broken
// heading outline. The source audit (`bun run audit`) cannot see any of these;
// these assertions make the cleaned-up result a CI gate instead of a one-off
// manual check. They run with the normal `bun test` suite in CI (ci.yml).
//
// The checks resolve the cascade instead of reading the first matching rule:
// every selector that can target the element is collected (including rules
// nested in @media / @container), ordered by !important, specificity and
// source order, and the final winning value is asserted. Appending an
// overriding rule at the end of the stylesheet therefore breaks the gate just
// like editing the original rule does.
//
// Assertions about rendered values must go through this resolver. Matching a
// declaration with a text regex only proves the string exists in a media
// block; a later same-specificity rule can still override it (v16 N1). Regexes
// here are reserved for structural facts, e.g. "the media block is present".
describe('element-level rendering invariants', () => {
  const css = readFileSync(join(SRC, 'style.css'), 'utf8')
  const docs = readFileSync(join(SRC, 'views/docs.js'), 'utf8')
  const main = readFileSync(join(SRC, 'main.js'), 'utf8')

  function parseDeclarations(block) {
    const out = []
    for (const raw of block.split(';')) {
      const colon = raw.indexOf(':')
      if (colon < 0) continue
      const prop = raw.slice(0, colon).trim().toLowerCase()
      if (!prop) continue
      let value = raw.slice(colon + 1).trim()
      let important = false
      if (/!important\s*$/i.test(value)) {
        important = true
        value = value.replace(/!important\s*$/i, '').trim()
      }
      if (!value) continue
      out.push({ prop, value, important })
      // A `font` shorthand resets font-size, so a later `font: 9px/sans-serif`
      // overrides an earlier `font-size: 11px` in a real browser. Expand the
      // size token into a longhand declaration at this exact position so the
      // cascade resolver sees the override too (v15 N1). Keywords such as
      // `inherit` carry no numeric size and are left alone.
      if (prop === 'font') {
        const size = value
          .split(/[\s/]+/)
          .find((token) => /^\d+(?:\.\d+)?(?:px|rem|em|pt|pc|in|cm|mm|q|ex|ch|vw|vh|vmin|vmax)$/i.test(token))
        if (size) out.push({ prop: 'font-size', value: size, important })
      }
    }
    return out
  }

  // Parse nested at-rules (@media, @container) into their inner style rules;
  // @keyframes blocks hold percentage selectors, not element rules.
  function parseRules(source) {
    const clean = source.replace(/\/\*[\s\S]*?\*\//g, (comment) =>
      comment.replace(/[^\n]/g, ' '),
    )
    const rules = []
    let i = 0
    const parseBlock = () => {
      while (i < clean.length) {
        while (i < clean.length && /\s/.test(clean[i])) i += 1
        if (i >= clean.length) return
        if (clean[i] === '}') {
          i += 1
          return
        }
        if (clean[i] === '@') {
          let j = i
          while (j < clean.length && clean[j] !== '{' && clean[j] !== ';') j += 1
          if (j >= clean.length) {
            i = j
            return
          }
          const prelude = clean.slice(i, j)
          if (clean[j] === ';') {
            i = j + 1
            continue
          }
          i = j + 1
          if (/^@keyframes\b/i.test(prelude)) {
            let depth = 1
            while (i < clean.length && depth > 0) {
              if (clean[i] === '{') depth += 1
              else if (clean[i] === '}') depth -= 1
              i += 1
            }
            continue
          }
          parseBlock()
          continue
        }
        let j = i
        while (j < clean.length && clean[j] !== '{' && clean[j] !== '}') j += 1
        if (j >= clean.length) {
          i = j
          return
        }
        if (clean[j] === '}') {
          i = j + 1
          continue
        }
        const selectorText = clean.slice(i, j).trim()
        i = j + 1
        let k = i
        while (k < clean.length && clean[k] !== '}') k += 1
        const block = clean.slice(i, k)
        i = k + 1
        rules.push({
          selectors: selectorText
            .split(',')
            .map((part) => part.trim())
            .filter(Boolean),
          declarations: parseDeclarations(block),
        })
      }
    }
    parseBlock()
    return rules
  }

  function lastCompound(selector) {
    let depth = 0
    let start = 0
    for (let i = 0; i < selector.length; i += 1) {
      const ch = selector[i]
      if (ch === '[' || ch === '(') depth += 1
      else if (ch === ']' || ch === ')') depth -= 1
      else if (depth === 0 && /[\s>+~]/.test(ch)) start = i + 1
    }
    return selector.slice(start).trim()
  }

  function descriptor(selector) {
    const compound = lastCompound(selector)
    const tagMatch = compound.match(/^([a-zA-Z][\w-]*|\*)/)
    const tag =
      tagMatch && tagMatch[1] !== '*' ? tagMatch[1].toLowerCase() : null
    const classes = [...compound.matchAll(/\.([\w-]+)/g)].map((m) => m[1])
    return { tag, classes }
  }

  // The tags and extra classes each invariant target is rendered with in
  // web/src; generic tag rules or combined-class rules only apply when they
  // can match the real element.
  const TARGET_TAGS = {
    '.index-title': ['div'],
    '.try-title': ['span'],
    '.try-badge': ['span'],
    '.detail-label': ['div', 'label'],
    '.failure-detail': ['p'],
    '.docs-content p': ['p'],
    '.table-scroll': ['div'],
  }
  const TARGET_EXTRA_CLASSES = {
    '.try-badge': ['chip'],
    '.detail-label': ['mono'],
    '.failure-detail': ['mono'],
    '.docs-content p': ['lede', 'note'],
  }

  function targetDescriptor(selector) {
    const desc = descriptor(selector)
    const tags = TARGET_TAGS[selector] || (desc.tag ? [desc.tag] : [])
    const extra = TARGET_EXTRA_CLASSES[selector] || []
    return { tags, classes: [...desc.classes, ...extra] }
  }

  function targets(selector, target) {
    const compound = lastCompound(selector)
    if (/::|:(?:before|after|first-line|first-letter)\b/i.test(compound)) return false
    const desc = descriptor(compound)
    if (desc.tag && !target.tags.includes(desc.tag)) return false
    for (const cls of desc.classes) {
      if (!target.classes.includes(cls)) return false
    }
    return true
  }

  function specificity(selector) {
    const ids = (selector.match(/#[\w-]+/g) || []).length
    const attrs = (selector.match(/\[[^\]]+\]/g) || []).length
    const classes = (selector.match(/\.[\w-]+/g) || []).length
    const pseudos = (selector.match(/:(?!:)[\w-]+/g) || []).length
    const stripped = selector
      .replace(/\[[^\]]*\]/g, ' ')
      .replace(/#[\w-]+/g, ' ')
      .replace(/\.[\w-]+/g, ' ')
      .replace(/(?<!:):[\w-]+(?:\([^)]*\))?/g, ' ')
      .replace(/::[\w-]+/g, ' ')
    const types = (stripped.match(/\b[a-zA-Z][\w-]*\b/g) || []).length +
      (stripped.match(/\*/g) || []).length
    return [ids, attrs + classes + pseudos, types]
  }

  function compareSpecificity(a, b) {
    for (let i = 0; i < 3; i += 1) {
      if (a[i] !== b[i]) return a[i] - b[i]
    }
    return 0
  }

  function entriesFor(selector, source = css) {
    const target = targetDescriptor(selector)
    const entries = []
    let order = 0
    for (const rule of parseRules(source)) {
      let best = null
      for (const candidate of rule.selectors) {
        if (!targets(candidate, target)) continue
        const spec = specificity(candidate)
        if (!best || compareSpecificity(spec, best) > 0) best = spec
      }
      if (!best) continue
      for (const declaration of rule.declarations) {
        entries.push({ ...declaration, specificity: best, order: order++ })
      }
    }
    return entries
  }

  function compareDeclarations(a, b) {
    if (a.important !== b.important) return a.important ? 1 : -1
    const spec = compareSpecificity(a.specificity, b.specificity)
    if (spec !== 0) return spec
    return a.order - b.order
  }

  function winning(entries, props) {
    let best = null
    for (const entry of entries) {
      if (!props.includes(entry.prop)) continue
      if (!best || compareDeclarations(entry, best) > 0) best = entry
    }
    return best
  }

  function finalStyles(selector, source = css) {
    const entries = entriesFor(selector, source)
    const winners = new Map()
    for (const entry of entries) {
      const current = winners.get(entry.prop)
      if (!current || compareDeclarations(entry, current) > 0) {
        winners.set(entry.prop, entry)
      }
    }
    return { entries, winners }
  }

  function fontSize(selector) {
    const value = finalStyles(selector).winners.get('font-size')?.value
    assert.ok(value, `${selector} has no explicit font-size`)
    const match = /^(\d+(?:\.\d+)?)px$/.exec(value.trim())
    assert.ok(match, `${selector} font-size must be an explicit px value, got "${value}"`)
    return Number(match[1])
  }

  function drawsBorder(prop, value) {
    const normalized = value.trim().toLowerCase()
    if (!normalized) return false
    if (/radius/.test(prop)) {
      return !/^(?:0+(?:\.0+)?(?:px|rem|em|%|ch)?|none)(?:\s|$)/.test(normalized)
    }
    if (prop.endsWith('-color')) return normalized !== 'transparent'
    if (prop.endsWith('-style')) return !/^(?:none|hidden)(?:\s|$)/.test(normalized)
    const tokens = normalized.split(/\s+/)
    if (tokens.some((token) => /^(?:none|hidden)$/.test(token))) return false
    return !tokens.some((token) =>
      /^0+(?:\.0+)?(?:px|rem|em|pt|%|ch|vw|vh)?$/.test(token),
    )
  }

  it('keeps functional text at 11px or larger', () => {
    for (const selector of ['.index-title', '.try-title', '.try-badge', '.detail-label']) {
      assert.ok(fontSize(selector) >= 11, `${selector} fell below the 11px floor`)
    }
  })

  it('keeps failure detail at 12px or larger', () => {
    assert.ok(fontSize('.failure-detail') >= 12, 'failure details fell below 12px')
  })

  it('resolves the font shorthand so it cannot bypass the size floor', () => {
    const synthetic = '.x { font-size: 11px; }\n.x { font: 9px/1.4 sans-serif; }'
    const winner = finalStyles('.x', synthetic).winners.get('font-size')
    assert.ok(winner, 'the font shorthand did not resolve to a font-size longhand')
    assert.equal(winner.value, '9px', 'a later font shorthand must override the earlier font-size')
  })

  it('bounds docs prose width so lines stay readable', () => {
    const { entries } = finalStyles('.docs-content p')
    const bound = winning(entries, ['max-width', 'max-inline-size'])
    assert.ok(bound, '.docs-content p has no max-width rule')
    assert.equal(
      bound.value.replace(/\s+/g, ''),
      '66ch',
      `.docs-content p line width bound became ${bound.value}`,
    )
  })

  it('keeps the scroll container borderless so it does not nest cards', () => {
    const { winners } = finalStyles('.table-scroll')
    const border = [...winners.entries()].filter(
      ([prop]) =>
        /^border/.test(prop) &&
        !/^border-(?:collapse|spacing)$/.test(prop) &&
        drawsBorder(prop, winners.get(prop).value),
    )
    assert.deepEqual(
      border.map(([prop, entry]) => `${prop}: ${entry.value}`),
      [],
      '.table-scroll reintroduced a border',
    )
  })

  it('keeps a continuous h1 → h2 → h3 heading outline in the docs view', () => {
    assert.equal((main.match(/el\('h1'/g) || []).length, 1, 'the page head must render one h1')
    assert.match(docs, /el\('h2'/, 'docs sections must be h2 under the page h1')
    assert.match(docs, /el\('h3'/, 'docs subsections must be h3')
    assert.equal(/el\('h[4-6]'/.test(docs), false, 'docs must not skip back to a deeper heading')
  })

  it('gives phone tabs and icon buttons a 44px touch target', () => {
    for (const selector of ['.tab', '.icon-btn']) {
      const minHeight = finalStyles(selector).winners.get('min-height')
      assert.ok(minHeight, `${selector} has no min-height`)
      assert.equal(minHeight.value.replace(/\s+/g, ''), 'var(--touch-min)')
    }
  })

  it('reflows the phone top bar into two rows without a nested table scroll', () => {
    const start = css.indexOf('@media (max-width: 650px)')
    const end = css.indexOf('@media (pointer: coarse)')
    assert.ok(start >= 0 && end > start, 'phone breakpoint block is missing')
    const phone = css.slice(start, end)
    assert.match(phone, /:root\s*\{[^}]*--topbar-h:\s*104px/, 'phone bar height is not raised')
    assert.match(phone, /\.tabs\s*\{[^}]*grid-template-columns:\s*repeat\(4, minmax\(0, 1fr\)\)/, 'tabs are not a four-column grid')

    // Values, not just declarations: a later same-specificity rule overrides
    // an earlier one, so resolve the cascade instead of grepping the block.
    assert.equal(finalStyles(':root').winners.get('--topbar-h')?.value, '104px', 'phone bar height did not win the cascade')
    assert.equal(
      finalStyles('.tabs').winners.get('grid-template-columns')?.value.replace(/\s+/g, ''),
      'repeat(4,minmax(0,1fr))',
      'four-column tabs did not win the cascade',
    )
    assert.equal(finalStyles('.table-wrap').winners.get('max-block-size')?.value, 'none', 'card tables still clamp their height')
    assert.equal(finalStyles('.table-wrap').winners.get('overflow')?.value, 'visible', 'card tables still scroll internally')

    // The two-row layout must cover the 621–650px gap that used to overflow.
    const heightAt = css.indexOf('--topbar-h: 104px')
    const markers = [...css.slice(0, heightAt).matchAll(/@media \(max-width: (\d+)px\)/g)]
    const breakpoint = Number(markers[markers.length - 1]?.[1])
    assert.ok(breakpoint >= 650, `phone breakpoint regressed to ${breakpoint}px; 621–640px would overflow again`)
  })

  it('lets the viewport reach the notch safe area', () => {
    const html = readFileSync(INDEX, 'utf8')
    assert.match(html, /viewport-fit=cover/)
  })
})
