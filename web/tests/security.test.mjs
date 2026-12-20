import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, it } from 'node:test'

const WEB = fileURLToPath(new URL('../', import.meta.url))
const INDEX = join(WEB, 'index.html')
const html = readFileSync(INDEX, 'utf8')

/** Every console source file, recursively. */
function sourceFiles(dir) {
  const out = []
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const path = join(dir, entry.name)
    if (entry.isDirectory()) out.push(...sourceFiles(path))
    else if (/\.(m?js|css|html)$/.test(entry.name)) out.push(path)
  }
  return out
}

/**
 * The page travels inside the document as a meta element, which is what a
 * plain static file server honours. The binary serves it with a matching
 * `Content-Security-Policy` header whose digest is computed from this same
 * inline script (internal/webui), so the two can never disagree.
 *
 * Only the parser-blocking theme resolver is inline; everything else,
 * including the module bundle and the stylesheet, must stay same-origin and
 * dependency free.
 */
function csp() {
  const meta = html.match(
    /<meta\s+http-equiv="Content-Security-Policy"\s+content="([^"]*)"/,
  )
  assert.ok(meta, 'index.html has no Content-Security-Policy meta element')
  const directives = {}
  for (const part of meta[1].split(';')) {
    const tokens = part.trim().split(/\s+/).filter(Boolean)
    if (tokens.length > 0) directives[tokens[0]] = tokens.slice(1)
  }
  return { raw: meta[1], directives }
}

function inlineScripts() {
  const out = []
  for (const match of html.matchAll(/<script(\s[^>]*)?>([\s\S]*?)<\/script>/g)) {
    const attributes = match[1] || ''
    if (!/\bsrc\s*=/.test(attributes)) out.push(match[2])
  }
  return out
}

function sha256Token(source) {
  return `'sha256-${createHash('sha256').update(source, 'utf8').digest('base64')}'`
}

describe('content security policy', () => {
  const { directives } = csp()

  it('falls back to deny-all for anything not named', () => {
    assert.deepEqual(directives['default-src'], ["'none'"])
    assert.deepEqual(directives['object-src'], ["'none'"])
    assert.deepEqual(directives['base-uri'], ["'none'"])
    assert.deepEqual(directives['form-action'], ["'none'"])
  })

  it('loads scripts, styles and API calls from the same origin only', () => {
    assert.equal(directives['script-src'][0], "'self'")
    assert.deepEqual(directives['style-src'], ["'self'"])
    assert.deepEqual(directives['img-src'], ["'self'"])
    // The Vite dev proxy keeps /healthz and /v1 on the page origin, so the
    // console never needs a cross-origin connect-src entry.
    assert.deepEqual(directives['connect-src'], ["'self'"])
  })

  it('admits the inline theme bootstrap by its exact digest', () => {
    const scripts = inlineScripts()
    assert.equal(scripts.length, 1, 'more than one inline script needs a review')
    const token = sha256Token(scripts[0])
    assert.ok(
      directives['script-src'].includes(token),
      `CSP must allow ${token} for the inline theme script`,
    )
    assert.equal(directives['script-src'].includes("'unsafe-inline'"), false)
    assert.equal(directives['script-src'].includes("'unsafe-eval'"), false)
    assert.equal(directives['style-src'].includes("'unsafe-inline'"), false)
  })

  it('declares no external asset and no inline event handler', () => {
    assert.equal(/(src|href)="(https?:)?\/\//i.test(html), false, 'external asset in index.html')
    assert.equal(/\son[a-z]+\s*=\s*["']/i.test(html), false, 'inline event handler in index.html')
    assert.equal(html.includes('<style'), false, 'styles belong in style.css')
  })

  it('ships the Aria Compute badge for both browser chrome themes', () => {
    assert.match(
      html,
      /<link rel="icon" href="\.\/assets\/favicon\.svg" type="image\/svg\+xml" media="\(prefers-color-scheme: light\)" \/>/,
    )
    assert.match(
      html,
      /<link rel="icon" href="\.\/assets\/favicon-dark\.svg" type="image\/svg\+xml" media="\(prefers-color-scheme: dark\)" \/>/,
    )
  })

  it('names the console AgentMem in the document title and description', () => {
    assert.match(html, /<title>AgentMem<\/title>/)
    assert.match(html, /content="AgentMem status console and HTTP API documentation\."/)
  })
})

// `requirements.md` §8 states the invariant; this scan is what makes it
// machine-checked instead of a comment that can rot. The guard looks for actual
// *uses* of the markup-parsing sinks, not for the words anywhere in a file: a
// comment explaining "never use innerHTML" or a string naming the sink must not
// trip it. Comments and string/template text are blanked (newlines kept), and
// template `${…}` expressions stay live code because a real sink call can live
// there. Every finding carries its line number so the fix lands in one edit.
const SINK_PROPERTY_NAMES = new Set([
  'innerHTML',
  'outerHTML',
  'insertAdjacentHTML',
  'write',
  'writeln',
])

function maskNonCode(source) {
  const out = Array.from(source)
  const blank = (i) => {
    if (out[i] !== '\n' && out[i] !== '\r') out[i] = ' '
  }
  const stack = [{ mode: 'code' }]
  const REGEX_PREFIX = new Set([
    '', '(', '[', '{', ',', '=', ':', ';', '!', '&', '|', '?',
    '+', '-', '*', '%', '^', '~', '<', '>', '/',
  ])
  const REGEX_KEYWORDS = new Set([
    'return', 'typeof', 'instanceof', 'in', 'of', 'new', 'delete',
    'void', 'throw', 'case', 'do', 'else', 'yield', 'await',
  ])
  let prev = ''
  let word = ''
  let bracketAfterExpression = false
  let i = 0
  const resetWord = (p) => {
    word = ''
    prev = p
  }
  while (i < source.length) {
    const top = stack[stack.length - 1]
    const c = source[i]
    const d = source[i + 1]
    if (top.mode === 'line-comment') {
      if (c === '\n') stack.pop()
      else blank(i)
      i += 1
      continue
    }
    if (top.mode === 'block-comment') {
      if (c === '*' && d === '/') {
        blank(i)
        blank(i + 1)
        i += 2
        stack.pop()
      } else {
        blank(i)
        i += 1
      }
      continue
    }
    if (top.mode === 'string') {
      if (c === '\\') {
        blank(i)
        i += 1
        if (i < source.length) {
          blank(i)
          i += 1
        }
        continue
      }
      if (c === top.quote) {
        blank(i)
        i += 1
        stack.pop()
        resetWord(')')
        continue
      }
      blank(i)
      i += 1
      continue
    }
    if (top.mode === 'template') {
      if (c === '\\') {
        blank(i)
        i += 1
        if (i < source.length) {
          blank(i)
          i += 1
        }
        continue
      }
      if (c === '`') {
        blank(i)
        i += 1
        stack.pop()
        resetWord(')')
        continue
      }
      if (c === '$' && d === '{') {
        blank(i)
        blank(i + 1)
        i += 2
        stack.push({ mode: 'code', inTemplate: true, depth: 0 })
        resetWord('{')
        continue
      }
      blank(i)
      i += 1
      continue
    }
    // A regex literal can contain quotes and slashes; blank it so they never
    // start a phantom string or comment. Character classes keep `/` literal.
    if (top.mode === 'regex') {
      if (c === '\\') {
        blank(i)
        i += 1
        if (i < source.length) {
          blank(i)
          i += 1
        }
        continue
      }
      if (c === '\n' || c === '\r') {
        stack.pop()
        continue
      }
      if (c === '[') {
        top.inClass = true
        blank(i)
        i += 1
        continue
      }
      if (c === ']') {
        top.inClass = false
        blank(i)
        i += 1
        continue
      }
      if (c === '/' && !top.inClass) {
        blank(i)
        i += 1
        while (i < source.length && /[a-z]/i.test(source[i])) i += 1
        stack.pop()
        resetWord(')')
        continue
      }
      blank(i)
      i += 1
      continue
    }
    // code mode
    if (c === '/' && d === '/') {
      blank(i)
      blank(i + 1)
      i += 2
      stack.push({ mode: 'line-comment' })
      continue
    }
    if (c === '/' && d === '*') {
      blank(i)
      blank(i + 1)
      i += 2
      stack.push({ mode: 'block-comment' })
      continue
    }
    if (c === '/' && (REGEX_PREFIX.has(prev) || REGEX_KEYWORDS.has(word))) {
      blank(i)
      i += 1
      stack.push({ mode: 'regex', inClass: false })
      resetWord('')
      continue
    }
    if (c === "'" || c === '"') {
      // A computed member key like node['innerHTML'] is real code, not a
      // string mention: keep that exact property string so the sink pattern
      // can see it, but only when the bracket follows an expression (an array
      // literal such as ['innerHTML'] is still just a string mention).
      const literal = source.slice(i).match(/^(['"])([\w-]+)\1(\s*\])/)
      if (
        prev === '[' &&
        bracketAfterExpression &&
        literal &&
        SINK_PROPERTY_NAMES.has(literal[2])
      ) {
        i += literal[0].length - literal[3].length
        resetWord(')')
        continue
      }
      blank(i)
      i += 1
      stack.push({ mode: 'string', quote: c })
      resetWord('')
      continue
    }
    if (c === '`') {
      // Same computed-key exception as the quoted branch above: node[`innerHTML`]
      // is real code, while a plain template literal is still just text (v15 N2).
      const literal = source.slice(i).match(/^`([\w-]+)`(\s*\])/)
      if (
        prev === '[' &&
        bracketAfterExpression &&
        literal &&
        SINK_PROPERTY_NAMES.has(literal[1])
      ) {
        i += literal[0].length - literal[2].length
        resetWord(')')
        continue
      }
      blank(i)
      i += 1
      stack.push({ mode: 'template' })
      resetWord('')
      continue
    }
    if (top.inTemplate && c === '{') {
      top.depth += 1
      resetWord(c)
      i += 1
      continue
    }
    if (top.inTemplate && c === '}') {
      blank(i)
      i += 1
      if (top.depth === 0) {
        stack.pop()
        resetWord(')')
      } else {
        top.depth -= 1
        resetWord(c)
      }
      continue
    }
    if (/\s/.test(c)) {
      i += 1
      continue
    }
    if (/[A-Za-z0-9_$]/.test(c)) {
      word += c
      prev = c
    } else {
      if (c === '[') bracketAfterExpression = /[\w$)\]'"`]/.test(prev)
      resetWord(c)
    }
    i += 1
  }
  return out.join('')
}

const SINK_USE =
  /\.\s*(?:innerHTML|outerHTML)\b|(?<=[\w$)\]'"`])\s*\[\s*['"`](?:innerHTML|outerHTML)['"`]\s*\]|\bdocument\s*\.\s*write(?:ln)?\s*\(|\bdocument\s*\[\s*['"`](?:write|writeln)['"`]\s*\]\s*\(|\binsertAdjacentHTML\s*\(|(?<=[\w$)\]'"`])\s*\[\s*['"`]insertAdjacentHTML['"`]\s*\]\s*\(/g

/** Every markup-parsing sink *use* in executable code, with a 1-based line. */
function domSinkUses(source) {
  const code = maskNonCode(source)
  const found = []
  for (const match of code.matchAll(SINK_USE)) {
    found.push({
      line: code.slice(0, match.index).split('\n').length,
      text: match[0].replace(/\s+/g, ' ').trim(),
    })
  }
  return found
}

describe('DOM sink scanner', () => {
  it('does not report a sink merely mentioned in a line or block comment', () => {
    const src = [
      '// never assign innerHTML or call document.write here',
      '/* legacy code used outerHTML and insertAdjacentHTML */',
      'export const x = 1',
    ].join('\n')
    assert.deepEqual(domSinkUses(src), [])
  })

  it('does not report a sink named inside strings or template text', () => {
    const src = [
      "const a = 'innerHTML'",
      'const b = "node.outerHTML = value"',
      'const c = `document.write is banned`',
      'const d = `plain ${safe} text`',
      'const e = `innerHTML`',
    ].join('\n')
    assert.deepEqual(domSinkUses(src), [])
  })

  it('reports real uses with the true line number, including inside ${…}', () => {
    const src = [
      'const ok = 1',
      'node.innerHTML = "<b>x</b>"',
      'const msg = `value is ${other.outerHTML}`',
      'document.write("x")',
    ].join('\n')
    assert.deepEqual(domSinkUses(src), [
      { line: 2, text: '.innerHTML' },
      { line: 3, text: '.outerHTML' },
      { line: 4, text: 'document.write(' },
    ])
  })

  it('reports writeln, computed keys, regex-looking quotes and bare calls', () => {
    const src = [
      'document.writeln("x")',
      "node['innerHTML'] = v",
      'node["outerHTML"] = v',
      "document['write']('x')",
      "el['insertAdjacentHTML']('beforeend', v)",
      'node[`innerHTML`] = v',
      'document[`write`](`x`)',
      'el[`insertAdjacentHTML`](`beforeend`, v)',
      'insertAdjacentHTML("beforeend", v)',
      "const re = /['\"]/; node.innerHTML = v",
      'const re2 = /[/]/g; document.write("x")',
    ].join('\n')
    assert.deepEqual(
      domSinkUses(src).map((use) => [use.line, use.text]),
      [
        [1, 'document.writeln('],
        [2, "['innerHTML']"],
        [3, '["outerHTML"]'],
        [4, "document['write']("],
        [5, "['insertAdjacentHTML']("],
        [6, '[`innerHTML`]'],
        [7, 'document[`write`]('],
        [8, '[`insertAdjacentHTML`]('],
        [9, 'insertAdjacentHTML('],
        [10, '.innerHTML'],
        [11, 'document.write('],
      ],
    )
  })

  it('does not report computed names that are only array literals or strings', () => {
    const src = [
      "const key = 'innerHTML'",
      "const keys = ['innerHTML', \"outerHTML\"]",
      "const label = \"node['innerHTML'] = v\"",
      "const obj = { ['outerHTML']: 1 }",
      'const ticks = [`innerHTML`, `outerHTML`]',
      'export default keys',
    ].join('\n')
    assert.deepEqual(domSinkUses(src), [])
  })

  it('does not report a bare word that is not a property or call', () => {
    assert.deepEqual(domSinkUses('const innerHTML = 1\nconst label = "outerHTML"'), [])
  })
})

describe('console rendering', () => {
  it('builds every node through the DOM and never parses markup', () => {
    const files = sourceFiles(join(WEB, 'src'))
    assert.ok(files.length > 10, `expected console sources, found ${files.length}`)
    const offenders = []
    for (const path of files) {
      for (const use of domSinkUses(readFileSync(path, 'utf8'))) {
        offenders.push(`${path.slice(WEB.length)}:${use.line} ${use.text}`)
      }
    }
    assert.deepEqual(offenders, [], 'web/src must render with textContent and DOM nodes only')
  })
})
