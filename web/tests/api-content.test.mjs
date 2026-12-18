import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { describe, it } from 'node:test'
import { LANG_CODES } from '../src/lib/languages.js'
import { resolve } from '../src/lib/i18n.js'
import { apiCopy } from '../src/lib/copy/api-copy.js'
import {
  ROUTE_KEYS,
  backupLines,
  conventionBlocks,
  docsSections,
  endpointGroups,
  endpoints,
  errorLines,
  graphLines,
  headerLines,
  serverBase,
  statusGroups,
  tryMeta,
} from '../src/lib/api-content.js'

/** Mirrors internal/handlers/http.go NewHandler and routePermissions. */
const EXPECTED_ROUTES = [
  'GET /healthz',
  'POST /v1/knowledge',
  'GET /v1/knowledge',
  'POST /v1/query',
  'POST /v1/migrate',
  'GET /v1/decisions',
  'GET /v1/concepts',
  'POST /v1/computations',
  'GET /v1/computations',
  'GET /v1/graph',
  'GET /v1/graph/node',
  'PUT /v1/graph/node',
  'GET /v1/graph/neighbors',
  'GET /v1/graph/path',
  'GET /v1/graph/search',
  'GET /v1/graph/schema',
  'POST /v1/graph/answerability',
  'POST /v1/graph/retrieve',
  'POST /v1/graph/index',
  'POST /v1/graph/edges',
  'POST /mcp',
  'GET /mcp',
  'DELETE /mcp',
  'GET /v1/backup',
  'POST /v1/backup',
  'GET /v1/backup/archive',
  'PUT /v1/backup/archive',
  'POST /v1/backup/restore',
]

describe('api-content endpoints', () => {
  it('lists exactly the 28 method+path combinations of the server', () => {
    assert.deepEqual(ROUTE_KEYS, EXPECTED_ROUTES)
    assert.equal(endpoints.length, 28)
    assert.equal(new Set(ROUTE_KEYS).size, 28)
  })

  it('never documents the outbound sidecar wire protocol', () => {
    for (const path of endpoints.map((entry) => entry.path)) {
      assert.equal(path === '/put' || path === '/query' || path === '/delete', false)
      assert.ok(path === '/healthz' || path === '/mcp' || path.startsWith('/v1/'))
    }
  })

  it('keeps every pointer resolvable in all 13 languages', () => {
    const pointers = [
      ...docsSections.map((section) => section.titleKey),
      ...endpointGroups.map((group) => group.groupKey),
      ...conventionBlocks.flatMap((block) => [block.titleKey, block.bodyKey]),
      ...endpoints.map((entry) => entry.descKey),
      ...statusGroups.map((group) => group.descKey),
      'overviewBody',
      'endpointsBody',
      'endpointsNote',
      'errorsBody',
      'errorBodyNote',
      'computeNote',
      'limitNote',
      'showExample',
      'hideExample',
      'colMethod',
      'colPath',
      'colStatus',
      'colDescription',
      'colRequest',
      'colResponse',
      'colMeaning',
      'colCode',
      'pageTitle',
      'pageSub',
      'indexTitle',
    ]
    for (const code of LANG_CODES) {
      const table = resolve(apiCopy, code)
      for (const key of pointers) {
        assert.ok(typeof table[key] === 'string' && table[key].length > 0, `${code}.${key}`)
      }
    }
  })

  it('documents the graph gates as machine data, not prose', () => {
    const block = conventionBlocks.find((entry) => entry.bodyKey === 'graphBody')
    assert.ok(block, 'graph convention block')
    assert.equal(block.titleKey, 'graphTitle')
    assert.ok(graphLines.length >= 4)
    assert.equal(block.lines, graphLines)
    assert.ok(graphLines.some((line) => line.includes('AGENTMEM_GRAPH_ENABLED=false')))
    assert.ok(graphLines.some((line) => line.includes('graph:write')))
    assert.ok(graphLines.some((line) => line.includes('AGENTMEM_MCP_WRITE=false')))
    assert.ok(graphLines.some((line) => line.includes('read_knowledge')))
  })

  it('describes every graph route on its own', () => {
    const graph = endpoints.filter((entry) => entry.group === 'graph')
    assert.equal(graph.length, 14)
    const keys = graph.map((entry) => entry.descKey)
    assert.equal(new Set(keys).size, keys.length, 'graph routes share a description')
    for (const key of keys) {
      assert.notEqual(key, 'epGraphRead')
    }
  })

  it('keeps the schema sample in the same snake_case shape the server emits', () => {
    const schema = endpoints.find((entry) => entry.path === '/v1/graph/schema')
    const body = JSON.parse(schema.response)
    assert.deepEqual(Object.keys(body), ['node_types', 'edge_types', 'warnings'])
    assert.deepEqual(Object.keys(body.edge_types.derived_from), ['from', 'to'])
    assert.doesNotMatch(schema.response, /"(Description|From|To)"/)
  })

  it('marks every graph mutation as a confirmed write', () => {
    const writes = ['PUT /v1/graph/node', 'POST /v1/graph/edges', 'POST /v1/graph/index']
    for (const key of writes) {
      assert.equal(tryMeta[key].write, true, key)
    }
    const reads = ['GET /v1/graph', 'GET /v1/graph/node', 'POST /v1/graph/retrieve', 'POST /mcp']
    for (const key of reads) {
      assert.equal(tryMeta[key].write, false, key)
    }
  })

  it('renders valid JSON samples with placeholder values only', () => {
    for (const entry of endpoints) {
      if (entry.json === false) {
        // A transport sample: an SSE frame, a binary body or 204 No Content.
        assert.ok(entry.response.length > 0, `${entry.method} ${entry.path} sample`)
      } else {
        assert.doesNotThrow(() => JSON.parse(entry.response), `${entry.method} ${entry.path} response`)
      }
      if (entry.raw) {
        // A binary transfer starts with the method and describes its body.
        assert.ok(entry.request.startsWith(`${entry.method} `), `${entry.path} request line`)
      } else if (entry.method === 'GET' || entry.method === 'DELETE') {
        assert.ok(entry.request.startsWith(`${entry.method} `), `${entry.path} request line`)
      } else {
        // POST and PUT both carry a JSON body.
        assert.doesNotThrow(() => JSON.parse(entry.request), `${entry.method} ${entry.path} request`)
      }
      assert.ok(entry.statuses.every((status) => /^\d{3}$/.test(status)))
      assert.ok(!/password|token|secret|dsn/i.test(entry.request + entry.response))
    }
    for (const line of errorLines) {
      assert.doesNotThrow(() => JSON.parse(line), line)
    }
  })

  it('places every endpoint in a declared group and every section in the index', () => {
    const groupIds = new Set(endpointGroups.map((group) => group.id))
    for (const entry of endpoints) assert.ok(groupIds.has(entry.group), entry.group)
    assert.equal(docsSections.length, 3)
    assert.equal(serverBase.addr, '127.0.0.1:8080')
    assert.equal(serverBase.addrEnv, 'AGENTMEM_ADDR')
  })

  it('documents the five backup routes and the binary transports', () => {
    const backup = endpoints.filter((entry) => entry.group === 'backup')
    assert.deepEqual(
      backup.map((entry) => `${entry.method} ${entry.path}`),
      [
        'GET /v1/backup',
        'POST /v1/backup',
        'GET /v1/backup/archive',
        'PUT /v1/backup/archive',
        'POST /v1/backup/restore',
      ],
    )
    for (const entry of backup) {
      const key = `${entry.method} ${entry.path}`
      assert.equal(Boolean(tryMeta[key].raw), entry.json === false, `${key} raw flag`)
    }
    assert.equal(tryMeta['POST /v1/backup/restore'].write, true)
    assert.ok(backupLines.some((line) => line.includes('migrate:run')))
    assert.ok(backupLines.some((line) => line.includes('4 GiB')))
  })

  it('documents an unreadable manifest in the backup status sample', () => {
    const status = JSON.parse(
      endpoints.find((entry) => entry.method === 'GET' && entry.path === '/v1/backup').response,
    )
    const unreadable = status.archives.find((record) => record.manifest_unreadable === true)
    assert.ok(unreadable, 'the sample must show manifest_unreadable')
    assert.deepEqual(unreadable.counts, { concepts: 0, acl: 0, fingerprints: 0, cursors: 0, bodies: 0 })
    assert.equal('git_head' in unreadable, false, 'an unreadable manifest has no git_head')
    assert.ok(backupLines.some((line) => line.includes('manifest_unreadable')))
  })

  it('keeps the samples true to what the server actually answers', () => {
    const health = JSON.parse(endpoints.find((entry) => entry.path === '/healthz').response)
    // Mirrors internal/config: the footer reads the public version tag.
    assert.equal(health.version, 'v1.6.0')
    // The exact revision is a build fingerprint: a public probe never sees it.
    assert.equal('commit' in health, false)
    assert.ok(
      headerLines.some((line) => line.includes('the exact commit appears only when a valid bearer token')),
      'the healthz sample must explain the authenticated commit',
    )
    // Mirrors internal/service/knowledge.go Health: graph and one key per
    // enabled adapter are always part of the snapshot.
    assert.equal(health.graph, 'builtin')
    assert.equal(health['adapter:okf'], 'ok')
    // Mirrors internal/compute/runtime.go: RuntimeNames is the fixed list.
    assert.equal(health.compute_runtimes, 'bigquery,dbt,looker,postgres,python')

    const put = endpoints.find((entry) => entry.method === 'POST' && entry.path === '/v1/knowledge')
    // A private document's owner must match the caller, so the sample omits the
    // field and lets the server default it to the authenticated subject.
    assert.equal('owner' in JSON.parse(put.request).document, false)
  })

  it('documents MCP write tools and the refusal codes that separate ACL from bad input', () => {
    // docs/mcp.md section 5: -32005 write denied is an ACL/owner refusal,
    // -32003 forbidden is a missing tool scope, -32602 write rejected is a
    // malformed request, -32002 is invisible. Different codes, never a message
    // match, so a client can branch on the number alone.
    const samples = errorLines.map((line) => JSON.parse(line).error)
    assert.ok(samples.some((e) => e.code === -32005 && e.message === 'write denied'))
    assert.ok(samples.some((e) => e.code === -32602 && e.message === 'write rejected'))
    assert.ok(samples.some((e) => e.code === -32002 && e.message === 'document not found or access denied'))
    assert.ok(graphLines.some((line) => line.includes('-32003 forbidden')))
    assert.ok(graphLines.some((line) => line.includes('-32005 write denied')))
    assert.ok(graphLines.some((line) => line.includes('write rejected')))
    // The write tools exist behind AGENTMEM_MCP_WRITE, so the transport is not
    // read-only and the neighbours depth follows AGENTMEM_GRAPH_MAX_DEPTH.
    for (const code of LANG_CODES) {
      const table = resolve(apiCopy, code)
      assert.match(table.epMCP, /AGENTMEM_MCP_WRITE=true/, `${code}.epMCP`)
      assert.match(table.epGraphNeighbors, /1[-–〜]8/, `${code}.epGraphNeighbors`)
    }
  })

  it('keeps the route count in .env.example in sync with the endpoint table', () => {
    // .env.example is the file operators copy to .env; a stale count there has
    // drifted twice already. Pin it to the table the first test verifies.
    const template = readFileSync(new URL('../../.env.example', import.meta.url), 'utf8')
    assert.ok(template.includes(`${endpoints.length} API routes`), '.env.example route count')
  })
})

describe('api-content authentication', () => {
  it('documents a bearer token instead of anonymous access', () => {
    const conventions = headerLines.join('\n')
    assert.match(conventions, /authorization: Bearer/)
    assert.doesNotMatch(conventions, /authorization: none/i)
    assert.match(conventions, /knowledge:read/)
    assert.match(conventions, /compute:run/)
    assert.match(conventions, /graph:write/)
    assert.match(conventions, /rate limit/i)
  })

  it('never lets the caller assert a subject', () => {
    for (const entry of endpoints) {
      assert.equal(/"subject"/.test(entry.request), false, `${entry.method} ${entry.path} request`)
      assert.equal(/subject=/.test(entry.request), false, `${entry.method} ${entry.path} query`)
    }
  })

  it('advertises authentication and authorization failures on protected routes', () => {
    for (const entry of endpoints) {
      const route = `${entry.method} ${entry.path}`
      if (route === 'GET /healthz') {
        // Public route: no 401/403, but a wrong method still answers 405.
        assert.deepEqual(entry.statuses, ['200', '405', '429'])
        continue
      }
      assert.ok(entry.statuses.includes('401'), `${route} lacks 401`)
      assert.ok(entry.statuses.includes('403'), `${route} lacks 403`)
      assert.ok(entry.statuses.includes('429'), `${route} lacks 429`)
    }
  })

  it('uses only statuses explained in the error table', () => {
    const explained = new Set(statusGroups.map((group) => group.status))
    assert.deepEqual([...explained], [
      '200',
      '201',
      '202',
      '204',
      '400',
      '401',
      '403',
      '404',
      '405',
      '409',
      '413',
      '415',
      '422',
      '429',
      '500',
      '502',
    ])
    for (const entry of endpoints) {
      for (const status of entry.statuses) {
        assert.ok(explained.has(status), `${entry.method} ${entry.path} answers undocumented ${status}`)
      }
    }
  })

  it('ships an error sample for every documented authentication failure', () => {
    const samples = errorLines.join('\n')
    for (const message of ['authentication required', 'permission denied', 'rate limit exceeded']) {
      assert.ok(samples.includes(message), `${message} has no sample`)
    }
  })
})
