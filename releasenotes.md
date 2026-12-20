# agentmem release notes

A Go knowledge hub built on OKF+Git, PostgreSQL/GORM, pluggable RAG adapters
and a rule-first smart router.

## Highlights

- **OKF v0.2 + Git**: permissive frontmatter conformance, progressive
  `index.md`, `log.md`, link graph, trust tiers, Attested Computation contract
  and execution, versioned bodies via go-git.
- **PostgreSQL + GORM**: metadata-only store with versioned SQL migrations
  (`001`–`004`, including `003_computations.sql` and the `004_graph.sql`
  adjacency index), transactional upserts, ACL, decision audit, computation
  verdicts, migration cursors and embedding fingerprints. No knowledge bodies,
  SQL text or result values in the database.
- **Engine plugins**: unified `Adapter` port, built-in `okf`/`memory`/
  `pgvector`, and four first-class Go plugin packages (LlamaIndex, PageIndex,
  GraphRAG, LightRAG) with validated `plugin.yaml` manifests, a declarative
  `sdk_boundary`, lifecycle/health checks and versioned protocol fingerprints.
  All remain offline-mockable.
- **Attested Computation**: parameter binding, read-only `postgres` execution,
  receipt, deterministic Go attester (SQL provenance + display fidelity),
  rejection on failure, and a versioned `computation_runs` audit. A reference
  sidecar (`examples/compute-sidecars/sidecar.py`) implements the v1 wire
  protocol over both channels — `cli` stdio and `http POST /run` — dispatching
  `bigquery`, `dbt`, `looker` and `python`, with `SIDECAR_OFFLINE=1` returning
  deterministic tables for demos and acceptance runs. Table-driven contract
  tests pin all four outbound runtimes (request fields, `body_digest` match and
  mismatch, unknown reply fields rejected, `postgres` never proxied to a
  sidecar), and black-box cases `C33`–`C35` run `bigquery`, `dbt` and `looker`
  end to end.
- **Declared knowledge graph**: a concept is both a document and a node. The
  `graph` frontmatter block declares node type/label/properties and typed
  relations; an `ontology-schema` document declares the allowed node and edge
  types with `from`/`to` constraints. Only a declared relation type whose
  endpoint types do not match is rejected (`422`); unknown types, unknown node
  types and dangling targets warn, matching OKF conformance. PostgreSQL keeps a
  discardable `graph_nodes`/`graph_edges` adjacency index that is rebuilt from
  Git, pruned of vanished bodies, and repaired per document when
  `content_hash` drifts. Reads add node detail with lineage, bounded
  neighbourhoods and shortest paths in one recursive CTE, RRF fusion of the
  text and graph rankers, and an answerability verdict (0.6/0.15/0.15/0.1
  weighted coverage, seven gap classes) that reports gaps instead of answering
  from thin evidence. An optional HTTP graph engine can serve the read path;
  writes always stay in OKF+Git.
- **Smart routing**: deterministic `R1`–`R7` rules first, AFM-D System One
  fallback with 5000 ms timeout, 256-entry cache, low-score protection and
  fail-closed behaviour. Dual-path reads/writes plus resumable migration.
- **MCP server**: one protocol core (`internal/mcp`) behind two transports —
  Streamable HTTP (`POST` / `GET` / `DELETE /mcp`, `Mcp-Session-Id`, SSE event
  stream, `MCP-Protocol-Version`) and stdio (`agentmem mcp`, JSON-RPC per line).
  Revisions `2025-06-18` / `2025-03-26` negotiate with a stateless
  `2024-11-05` fallback, and every result carries both `structuredContent` and
  a `content[0].text` JSON string. Thirteen read tools mirror the whole read
  surface (graph, `query`, `read_knowledge`, audit lists); five write tools are
  registered only with `AGENTMEM_MCP_WRITE=true` and each call is checked
  against its own scope before reaching `service`, so a forbidden write never
  creates a Git commit. A refused write stays classified: a missing scope
  answers `-32003` (`forbidden`), an ACL/owner refusal answers `-32005`
  (`write denied`), and malformed arguments answer `-32602` (`write rejected` or
  `graph request rejected`), so a client can branch on the code alone to tell a
  permission problem from a bad request. stdio resolves identity from `--token` / `AGENTMEM_MCP_TOKEN`,
  falls back to `--subject` + `--scopes` only while authentication is off, and
  refuses to start with neither.
- **Interfaces**: JSON HTTP API (including `/v1/computations`, the
  `/v1/graph*` family, `/v1/backup*` and the `/mcp` transport), sixteen CLI
  commands (including `compute`, `computations`, `graph`, `backup`, `restore`
  and `mcp`) and pure-function ranking and routing evaluation. The endpoint
  contract is versioned in `docs/api.md`: 28 method+path pairs, the permission
  matrix, the error model and request/response samples.
- **Web console, compiled in**: a dependency-free ES module page with a status
  view, an in-app HTTP API reference (28 method+path combinations), a graph
  view (index freshness, node search, sticky lineage and edge tables, bounded
  neighbourhood walk, answerability meter) and a backup view (scheduler state,
  archive table with download, create, upload and a confirmed restore form),
  with request/response JSON samples, conventions and error/status codes. Vite
  writes straight into `internal/webui/dist` and `//go:embed` compiles it into
  the binary, so `serve` answers `GET /` and `/assets/*` on the same listener as
  the API — no reverse proxy, document root or second process. The page CSP is
  assembled at startup from the inline theme script's SHA-256 while JSON
  answers keep `default-src 'none'`; hashed assets are `immutable` and the page
  is `no-cache`. Prose is fully translated into 13 languages (English fallback,
  Arabic RTL), and a monochrome black/white/grey light/dark theme follows the OS
  until explicitly chosen. The footer renders the public `/healthz` build stamp
  as `tag@commit` and drops the line for `dev`/`unknown`, and a failed graph or
  backup load names the cause, the scope the call needed and the ordered steps
  that fix it. Offline `node:test` suites guard copy coverage,
  endpoint drift and the palette. `AGENTMEM_CONSOLE_ENABLED` (default `true`)
  switches the page off: with it set to `false`, `GET /`, `/assets/*` and
  unknown static paths answer JSON `404` once a request passes authentication
  (an unauthenticated request still gets `401` first while authentication is
  on), while the 28 API routes, the permission matrix, rate limiting and
  `GET /healthz` stay identical — an API-only deployment needs no rebuild.
- **Console for PC and mobile**: one adaptive layout serves desktop and phone
  browsers. At narrow widths (≤650px) the top bar folds into two rows — brand
  and refresh/language/theme above, the four view tabs below sharing the full
  row — while tabs and icon buttons keep a 44px touch target. Coarse-pointer
  devices (tablets, touch laptops) get the same enlarged targets; fine-pointer
  PCs stay compact. `viewport-fit=cover` pairs with safe-area insets for
  notched screens, page height and clamped panels use `dvh` fallbacks, narrow
  card tables drop their internal height cap and scroll to avoid a nested
  scrollbar, and full re-renders return keyboard focus to the same
  `data-focus-key` control. The two-row breakpoint covers 621–650px so that
  range cannot overflow horizontally, and the table reset is placed after the
  baseline `.table-wrap` rule so it wins the cascade. The status-page "recent
  decisions need a bearer token" notice goes through the `decisionsAuth`
  localisation key: all 13 languages have a real translation and a non-Chinese
  locale never falls back to the Chinese source. The snapshot stores that notice
  as a machine-readable descriptor and the view resolves it through `t()` on
  every render, so switching language updates the hint at once without another
  fetch or a page refresh. `style.test.mjs`, `copy-fallback.test.mjs`,
  `views-status.test.mjs` and `status-lang-switch.test.mjs` pin these invariants
  as CI gates.
- **Backup and restore**: one `.tar.gz` per run (`manifest.json` first, then
  `metadata.json` and `bundle.tar`) captures the OKF+Git bundle including `.git`
  history plus `concepts_meta`, `acl`, `engine_fingerprints` and
  `migration_cursors`; RAG projections, graph rows, vectors and audit streams
  stay out and are rebuilt afterwards. Every member is verified against its
  manifest `size` and SHA-256, extraction rejects traversal, links, duplicates
  and the 16 GiB bound, uploads are capped at 4 GiB and archives are written
  `0600` inside a `0700` directory. Publishing is a hard link, never an
  overwrite: an occupied name answers `409`, with rename only where hard links
  are unsupported. The status list caches each manifest by path, size and mtime
  and marks an unreadable one `manifest_unreadable` instead of reporting zero
  counts. `exact` restores into an empty target
  (reopening OKF and Git after the swap, reporting hash mismatches instead of
  rewriting bodies), `merge` rewrites concepts through the normal write path
  with archive-wins/skip/fail conflict policies, and `--dry-run` touches
  nothing. The five backup routes require `audit:read` for reads and `migrate:run`
  for writes; CLI (`backup` / `backups` / `restore` / `verify-backup`), HTTP and
  the console share one single-flight use case, and `serve` can run scheduled
  backups with retention.
- **Coverage gate**: `make cover` requires 100% statement coverage for every
  package in `go list ./...`, measured per package so a package covered only
  from another package's tests still fails. The PostgreSQL store is covered
  offline through `sqlmock` doubles (no database, no network) while the daily
  `postgres-integration` job keeps proving the real SQL semantics. The gate
  prints a per-package table, fails on missing coverage data, supports a
  documented exclusion file (currently empty), and runs in CI. Provably
  unreachable branches were deleted or wrapped in production-defaulted seams,
  each listed in `docs/testing.md`.
- **User-perspective acceptance**: `make e2e` compiles the real binary and drives
  it like an operator would — `curl` against the live HTTP API and CLI
  subprocesses — without importing `internal/` or reusing unit-test doubles. The
  246 checks cover 16 CLI commands, 28 routes, the typed ontology, graph reads
  and writes, backup and restore, MCP over HTTP and stdio (all 18 tools,
  JSON-RPC error codes, session bounds), the ACL-versus-argument refusal split
  (`-32005 write denied` vs `-32602 write rejected`), the connector's shared
  subject contract for private bodies, auth and the graph scope matrix, config
  fail-closed rules, the remote read-only engine and the console. It runs fully
  offline by default (`GOPROXY=off`, file-fake store, per-run random tokens) and
  the same cases can target real PostgreSQL through `E2E_PG_DSN`.
- **Interactive API reference**: every endpoint row expands into a workbench
  that fires a real same-origin request — editable query parameters and JSON
  body, `Ctrl/Cmd+Enter` to send, then status code, duration, response headers
  and a pretty-printed body. The bearer token lives in `sessionStorage` only and
  travels as an `Authorization` header (never in a URL, a draft or a log), and
  the three state-changing routes require an explicit confirmation before they
  fire. Drafts survive a re-render; results stay in memory.
- **Web rendering checks (impeccable)**: adopted
  [pbakaus/impeccable](https://github.com/pbakaus/impeccable) for design and
  anti-pattern detection. `make web-audit` runs a source-level `impeccable
  detect` over `web/` with no browser, while `bun run audit:live` covers the
  full element-level pass (contrast, tiny-text, spacing) against a running app
  with local Chrome/Edge. The monochrome invariant is preserved: the `.notice`
  side-accent border was removed as a flagged AI-slop tell and tertiary-text
  contrast was raised to meet WCAG AA.
  A full rendered-page pass using `impeccable detect --cdp` over all four
  console views then surfaced 50 element-level findings that the regex-only
  source scan undercounts. All primary findings were fixed: sub-11px functional
  text was raised to 11px (failure detail to 12px), docs prose was capped at
  `66ch` for readable line length, the scrollable table wrapper was un-nested
  from its card to remove visual depth, and docs section headings were promoted
  h3→h2 with subsections h4→h3 to restore a continuous h1→h2→h3 outline. Primary
  findings are now zero; one non-blocking `straggler` advisory remains, and the
  embedded `dist` was rebuilt from source. The element-level gate resolves the
  full CSS cascade (nested `@media` / `@container`, `!important`, specificity
  and source order) for values rather than matching declarations as text,
  expands the `font` shorthand into a `font-size` longhand so a later
  `font: 9px/…` cannot bypass the 11px floor, and the DOM-sink scanner now
  recognises template-literal computed keys such as `` node[`innerHTML`] ``
  while still ignoring plain template text and array literals.
- **`.env` configuration**: a single gitignored `.env` file (template:
  `.env.example`) with a closed `AGENTMEM_*` key whitelist, process-env
  overrides and zero-dependency parsing. Docker Compose consumes the same file
  via `env_file` and `${...}` interpolation, with no credentials in versioned
  files.
- **Security hardening (breaking)**: a request can no longer assert its own
  identity. Bearer tokens are configured as SHA-256 digests, map to a subject
  and scopes, and the seven-scope permission matrix covers all 28 routes
  (`401` / `403` / `429` are now part of the contract). Private bodies are
  readable only by their owner, and a denied read is indistinguishable from a
  missing document. Error bodies are redacted, outbound calls go through a host
  allow-list with per-hop redirect re-validation, bundle writes are
  symlink-safe and atomic at mode `0600`, OKF/YAML parsing and computation
  execution are bounded, dangerous SQL functions are refused, and the CLI
  bridge only runs bare executable names. Production fails closed without auth,
  without tokens, with `sslmode=disable`, or without an egress allow-list.
  Containers run unprivileged with loopback-only published ports, CI/release use
  least-privilege `permissions`, and `make check-trust-store` scans CA bundles
  offline for the eMudhra (emSign) weak-certificate fingerprints.
- **Offline testability**: every external dependency now sits behind an
  injectable seam — embedded manifests and SQL migrations, the GORM open call,
  temp-file creation in the bundle, the plugin table, and the `os.Exit` /
  assembly / serve-loop entry points — so branches that used to need live
  PostgreSQL, a 100k-entry bundle or a broken manifest are exercised by plain
  `go test ./...` with no database, network or credentials. Helpers such as
  `safepath.Clean`, `nodeFromYAML` and the commit-key derivation in `vcs`
  replaced duplicated path/rel logic, and defensive branches that cannot fail
  were deleted instead of left untested. Every package holds 100% statement
  coverage, enforced by `make cover`. Permission failures are injected through
  seams instead of `os.Chmod`, so the gate behaves the same for root and
  non-root processes.
- **Continuous real-Postgres verification**: the `postgres-integration` job runs
  on a daily schedule as well as on manual dispatch, against an ephemeral
  `pgvector/pgvector:pg16` service container. GORM, the versioned migrations,
  `computation_runs` and the pgvector `Scanner/Valuer` — the one production path
  the offline suite cannot prove — are therefore exercised within 24 hours of
  every change instead of only on demand.

## Known limitations

- Python SDK clients are not linked into the Go binary: a sidecar implements
  the line protocol declared by each plugin's `sdk_boundary`.
- Attested Computation covers all five runtimes. `postgres` always executes
  in-process; `bigquery`, `dbt`, `python` and `looker` execute through an
  outbound executor declared in `AGENTMEM_COMPUTE_SIDECARS` (`http` endpoint or
  bare `cli` command, protocol in `docs/compute-sidecar.md`). A runtime with no
  configured sidecar stays fail-closed and returns `Unsupported`; every sidecar
  receipt must echo the SHA-256 of the body it ran or no value is displayed.
- The embedded console is a build artifact: UI changes need `make web` (or
  `bun run build`) so `internal/webui/dist` is refreshed and committed. CI fails
  on a stale copy and `make web-verify` reproduces the check locally. Try-it
  results are in-memory only and are dropped on reload or a theme switch.
- The default `go test ./...` suite still runs entirely on fakes. Real
  PostgreSQL coverage comes from the scheduled (or manually dispatched)
  `postgres-integration` job, which does not gate pull requests.
- Tokens are static: rotation means editing `.env` and restarting. Distributed
  rate limiting, OIDC/SSO, mTLS and full commit-SHA pinning of actions/images
  remain follow-ups documented in `SECURITY.md`.
- `002_pgvector.sql` is best-effort; the metadata layer starts without the
  extension and logs a warning.
