# agentmem engineering context

Read this before modifying the repository. Detailed docs live under `docs/`.

## What this is

A Go 1.27.3 service: OKF+Git canonical knowledge bodies, PostgreSQL/GORM for
server-side structured state, pluggable RAG adapters, and a rule-first smart
router with an AFM-D System One fallback. `web/` is a dependency-free ES module
console (status + HTTP API docs + graph + backup + try-it workbench) bundled into
`internal/webui/dist` and embedded in the binary, which serves it on the same
listener as the API. `AGENTMEM_CONSOLE_ENABLED=false` answers JSON `404` for the
page and its assets once a request passes authentication (an unauthenticated
request still gets `401` first while authentication is on), which is the
supported pure-API posture.

Backups are one `.tar.gz` per run (`manifest.json` + `metadata.json` +
`bundle.tar` with `.git`), created and restored through `internal/backup` and the
`meta.BackupStore` port. CLI (`backup` / `backups` / `restore` /
`verify-backup`), HTTP (`/v1/backup*`) and the console view share the same
service use case. See `docs/backup.md`.

The same binary is also an MCP server: `internal/mcp` holds the JSON-RPC core,
tool registry and session table, `POST`/`GET`/`DELETE /mcp` is its Streamable
HTTP transport, and `agentmem mcp` is its stdio transport. Both share one
`Backend` port implemented in `internal/service`. See `docs/mcp.md`.

## Layering (single direction, no upward imports)

```
auth / safepath / netsafe / okf / meta / config (L0, zero internal deps)
  -> vcs / adapter / bridges
  -> plugins (engine packages + manifest)
  -> router / eval / compute / graph / backup
  -> mcp (protocol core; consumes ports, imports nothing above service)
  -> service
  -> handlers / cli
  -> cmd/agentmem
```

Ports are defined where they are consumed. `gorm` may only be imported inside
`internal/meta`; no `*gorm.DB` in any port signature. `compute.SQLExecutor` is a
`meta` port so its GORM implementation stays in L1 without an upward import.
Attested Computation bodies live in OKF+Git; PostgreSQL stores only verdicts.
`internal/backup` imports only `meta` / `okf` / `safepath` and the standard
library (never `store` / `service` / `handlers`): the archive format, creation,
verification, restore planning, retention and scheduler live there, while
`service` composes them with the metadata export/import and the OKF/Git reopen.

Three security leaf packages are standard-library only, so they never create an
upward import: `internal/auth` (consumed by `handlers` / `cli`),
`internal/safepath` (consumed by `okf` / `vcs`) and `internal/netsafe`
(consumed by `bridges` / `router`).

## Hard rules

- **Offline tests are a hard constraint.** `go test ./...` must pass without
  Postgres, network, or credentials. Every external dependency has a fake.
- **Coverage is a gate, measured per package.** `make cover` requires 100%
  statement coverage for *every* package in `go list ./...`; a package covered
  only from another package's tests still fails, and a package with no tests
  fails too. PostgreSQL paths are covered offline with `sqlmock` doubles, so no
  exclusion list is needed; adding one requires a stated reason in
  `docs/testing.md`. New seams default to the production implementation and are
  listed there as well.
- **The web console has the same 100% bar.** `web/bunfig.toml` turns on Bun's V8
  coverage and fails `bun test` below 100% lines or 100% functions for
  `web/src/**` (`tests/**` is scaffolding and excluded). Tests are `node:test`
  plus the dependency-free fake DOM in `web/tests/helpers/dom.mjs`; view tests
  call the exported `render*` functions and shell tests import
  `../src/main.js?case=…` for a fresh module instance per scenario. New branches
  need a passing and a failing case, and the coverage count lives in
  `docs/testing.md`.
- **OKF conformance is permissive.** Only `type` is required. Never reject a
  bundle for unknown keys, unknown types, broken links, or a missing index.
- **Git is the only authority for bodies.** PostgreSQL stores metadata only,
  linked by `content_hash` + `commit_sha`. Conflicts resolve OKF-first and are
  surfaced, never hidden.
- **The graph is a projection.** Nodes and typed edges are declared in the
  `graph` / `graph_schema` frontmatter; `graph_nodes` / `graph_edges` are
  discardable and rebuilt from Git. Only a declared edge type with mismatched
  endpoint types is rejected (`422`) — unknown types and dangling targets warn.
  Graph reads never bypass `CheckACL`, and `/mcp` reads never bypass it either.
- **Backups carry authoritative data only.** An archive is the OKF+Git bundle
  (including `.git`) plus `concepts_meta` / `acl` / `engine_fingerprints` /
  `migration_cursors`. RAG projections, `graph_nodes` / `graph_edges`, vectors,
  `decisions` and `computation_runs` are never exported and are rebuilt or kept
  after restore. Every member is verified against the manifest `size` + `sha256`;
  extraction rejects traversal, links, duplicates and the 16 GiB bound, and
  uploads are capped at 4 GiB. Archives are unencrypted (`0700` / `0600`) and
  must never contain `.env`, DSNs, tokens or audit rows. `exact` replaces the
  bundle and must reopen `okf` / `vcs` (old handles cache the replaced `.git`);
  `merge` rewrites bodies through `OKFStore.Put` and imports only ACL,
  fingerprints and cursors. Concurrency is one in-process single-flight slot, and archive
  *publish* is exclusive across processes (hard link, never an overwrite; filesystems without
  hard links fall back to a stat-guarded rename). Restore still rewrites the bundle and metadata
  with no cross-process lock, so CLI and `serve` must not restore at the same time.
- **MCP write tools are off by default.** `/mcp` (Streamable HTTP) and
  `agentmem mcp` (stdio) share one protocol core in `internal/mcp`. Read tools
  are always listed; write tools are registered only when
  `AGENTMEM_MCP_WRITE=true`, and every call still checks its own scope
  (`knowledge:write` / `graph:write` / `compute:run` / `migrate:run`) *before*
  reaching `service`, so a forbidden call creates no Git commit. A hidden write
  tool must answer `-32602 unknown tool`, never a distinct status that would
  advertise the disabled surface.
- **Config is `.env` only.** `config.Load` reads `.env` (`--env` /
  `AGENTMEM_ENV_FILE` override the path), then layers process env on top;
  a missing file falls back to `Default()`. Docker Compose consumes the same
  `.env` via `env_file` and `${...}` interpolation.
- **Config validation fails closed.** A closed whitelist of `AGENTMEM_*`
  keys is enforced: unknown keys, malformed values and unimplemented
  capabilities error (the `.env` equivalent of `KnownFields(true)`).
  Non-`AGENTMEM_*` keys such as `POSTGRES_*` belong to Compose and are ignored.
- **Rules run before System One.** A probabilistic choice must never override
  a deterministic authoritative decision. Timeouts/error → fail closed to OKF.
- **No secrets in files or logs.** `.env` is gitignored; `.env.example` holds
  placeholders only. `AGENTMEM_PG_DSN` may be injected by the process env;
  never log bodies, PII, credentials, or GORM SQL parameters. `AGENTMEM_AUTH_TOKENS`
  stores SHA-256 digests only — never a raw bearer value.
- **Identity is established once, at the Handler boundary.** The security
  middleware turns `Authorization: Bearer` into a `Principal`, injects it into
  the `context`, and handlers pass a plain subject string downstream. A subject
  in a request body or query string is ignored, never trusted, and any new route
  must be added to `routePermissions` in `internal/handlers/security.go`.
- **Errors are redacted at the edge.** Clients see a fixed class string and a
  stable status code; internal logs may record the error type (`%T`) but never
  bodies, DSNs, SQL parameters or external stderr. In `internal/router` this is
  enforced statically: a package test rejects any non-test source that builds a
  caller-visible string with `.Error()`; route through `redactError` instead.
- **Production fails closed.** `AGENTMEM_MODE=production` requires
  `AGENTMEM_AUTH_ENABLED=true`, at least one token, a DSN without
  `sslmode=disable`, and `AGENTMEM_EGRESS_ALLOWED_HOSTS` whenever an outbound
  endpoint is configured.
- **Schema source is SQL migrations**, not `AutoMigrate`. Movement is versioned
  in `schema_migrations` with an advisory lock.
- **Explicit plugin registry**, not Go `.so` plugins.
- **Web is dependency-free, monochrome and fully localised.** `web/` ships plain
  ES modules with no runtime framework, external CSS or CDN assets. Vite only
  bundles it, and the output directory *is* the embedded package
  (`internal/webui/dist`, set in `web/vite.config.js`); that directory is
  committed so `go build`/`go test ./...` never need bun. Every colour sits on
  the black/white/grey luminance axis (`web/tests/style.test.mjs` enforces it).
  All 13 languages need real translations in `web/src/lib/copy/`; methods,
  paths, field names, status codes and JSON samples are machine data and are
  never translated.
- **One adaptive layout serves PC and mobile browsers.** The desktop top bar
  stays compact; at ≤650px it folds into two rows (brand plus refresh/language/theme
  above, four full-width tabs below) and `--topbar-h` rises from 62px to 104px so
  the sticky offset and `.main` min-height stay in step. Tabs and icon buttons keep
  a 44px target, extended to coarse-pointer tablets/touch laptops while fine-pointer
  PCs stay compact; `viewport-fit=cover` plus `env(safe-area-inset-*)` handles
  notched screens and page height / clamped panels use `dvh` with `vh` fallbacks.
  Narrow card tables drop their internal `max-block-size` and `overflow` so they
  flow with the page rather than nesting a scrollbar — a container cannot style
  itself via `@container`, so the reset lives in `@media (max-width: 650px)` placed
  after the baseline `.table-wrap` rule (equal specificity, later source order wins).
  The two-row layout must cover the 621–650px gap; `web/tests/style.test.mjs` pins
  the breakpoint at ≥650px so that range cannot overflow horizontally again.
  Because `render()` rebuilds the whole tree, controls carry a stable
  `data-focus-key` and focus is restored after each rebuild. `web/tests/style.test.mjs`
  pins the breakpoint, touch targets, table flow and viewport meta;
  `web/tests/copy-fallback.test.mjs` pins that every locale's `decisionsAuth` is a
  real translation, never the Chinese source or an English fallback. Status-page
  notices are stored as machine-readable descriptors (`auth` / `badStatus` /
  `api` plus a verbatim detail), never frozen prose: `renderStatus()` resolves
  them through `t()` on every render, so `setLang()` re-renders the token hint in
  the new language without another fetch. `web/tests/views-status.test.mjs` and
  `web/tests/status-lang-switch.test.mjs` pin that the same snapshot renders in
  the active language.
- **The console is a public page; the API is not.** `GET /` and `/assets/*` are
  anonymous like `GET /healthz` (`handlers.Console.Public` is the closed
  allowlist). Every attempt to call the API from the page still needs a bearer
  token, which the try-it workbench keeps in `sessionStorage` only — never in a
  URL, a draft, a log line or `localStorage`. `AGENTMEM_CONSOLE_ENABLED=false`
  is the one supported way to remove that public surface: `cmdServe` then
  leaves `handlers.Options.Console` nil (never a typed-nil `*webui.Handler`) and
  the mux answers JSON `404` for `/` and `/assets/*` once the request passes
  authentication (with authentication on, an unauthenticated request still gets
  `401` first) while every API route, the permission matrix and `/healthz` stay
  identical. `/healthz` is liveness-public but not a build-fingerprint leak:
  the handler strips `commit` from anonymous probes whenever authentication is
  enabled; only a valid bearer token reveals the exact revision (with no
  authenticator, dev/offline keeps the full stamp for local diagnostics).
- **Web rendering is checked with impeccable, and the element-level fixes are
  pinned as assertions.** `make web-audit` runs `impeccable detect` on the
  `web/` source (no browser required) and then `bun test tests/style.test.mjs`;
  the "element-level rendering invariants" block there guards the v13 cleanup
  (11px functional-text floor, 12px failure detail, docs `max-width: 66ch`,
  borderless `.table-scroll`, h1→h2→h3 heading outline) by resolving the CSS
  cascade (all matching rules including nested `@media` / `@container`,
  `!important`, specificity and source order) instead of reading the first
  matching block, so a later overriding CSS/JS edit cannot silently regress it.
  Assertions about rendered values must use this cascade resolver, never a text
  regex over declarations (a regex only proves a string exists in a media block);
  regexes are reserved for structural facts like "the media block is present".
  The size floor also expands the `font` shorthand into its `font-size` longhand,
  so `font: 9px/…` cannot bypass the 11px minimum. That block also runs with the
  full `bun test` in CI. The
  CLI version is pinned exactly in `web/package.json` (`devDependencies`,
  mirrored in `bun.lock`); never run `impeccable@latest` — CI installs from the
  lockfile and then runs `bun run audit`. The full browser pass — live contrast,
  spacing — still needs a running app plus a local Chrome/Edge: `cd web &&
  bun run dev` then `bun run audit:live`, and is not a CI gate. Keep the
  monochrome invariant; the `.notice` side-accent border is a known slop tell
  and is intentionally avoided. Shared config lives in
  `web/.impeccable/config.json` (telemetry disabled).
- **Outbound computation is a declared sidecar, never an in-process SDK.**
  `postgres` always executes locally through `meta.SQLExecutor`. `bigquery`,
  `dbt`, `python` and `looker` execute only through a sidecar declared in
  `AGENTMEM_COMPUTE_SIDECARS` (`http` endpoint or bare `cli` command, protocol in
  `docs/compute-sidecar.md`); with no sidecar they stay fail-closed and return
  `Unsupported`. A sidecar receipt must echo the SHA-256 of the body it ran, and
  job id, result and display value are always recomputed in Go.
- **The web page carries its own CSP.** `web/index.html` is served as a static
  file, so the policy is a `Content-Security-Policy` meta with
  `default-src 'none'` and the single inline theme script admitted by SHA-256.
  Editing that script invalidates the digest: rerun `web/tests/security.test.mjs`
  and update the hash — or move the script to `web/src/theme-boot.js`.
- **External skill manuals call the read-only tools by name.** The four manuals
  in the `agentskill` repository invoke `search_terms`, `graph_retrieve`,
  `read_knowledge`, `query`, `neighbors`, `path` and `check_answerable` as
  documented tools. Renaming, removing or narrowing the scope of any of them is a
  breaking change for that repository: update `agentskill/skills/**/SKILL.md` and
  the matching `tools` arrays in `agentskill/registry/skills.json` in the same
  change. The five write tools are not part of that contract.

## Trust stores

The eMudhra (emSign) weak intermediate CAs are handled twice: Go 1.27.3 ships
the `crypto/x509` blocklist, and `scripts/check-emudhra.sh` scans a system or
image CA bundle for the known root/intermediate SHA-256 fingerprints. Run
`make check-trust-store` before a release and after refreshing a base image. The
scan is offline by design (forward and intercepting proxies produce false
positives); to check a container, export the bundle with
`docker run --rm --entrypoint cat <image> /etc/ssl/certs/ca-certificates.crt`
and scan the file on the host. Never install `openssl` into the runtime image
just for this check.

## Commands

```bash
make test        # go test ./... -count=1
make cover       # per-package 100% statement coverage gate
make vet         # go vet ./...
make build       # single binary
make e2e         # black-box acceptance: real binary, CLI + HTTP; offline by default,
                 #   or set E2E_PG_DSN / pass --postgres-dsn for real PostgreSQL
make eval        # ranking metrics from testdata/eval.jsonl
make validate    # strict validation of .env.example
make check-boundaries  # SDK boundaries stay declarative; no inline annotations
make check-trust-store # offline eMudhra/emSign CA fingerprint scan
cd web && bun test  # offline node:test suites + 100% line/function gate (bunfig.toml)
cd web && bun run build  # rebuild internal/webui/dist (the embedded console)
make web-verify  # rebuild and fail if internal/webui/dist is stale

# backup / restore (writes data/backups; default keep 7)
agentmem backup  --env .env [--out DIR] [--keep N]
agentmem restore --env .env --in NAME|PATH [--mode auto|exact|merge] [--dry-run] [--force]
agentmem verify-backup --in FILE
```

## Where to look

| Concern | Entry point |
|---|---|
| Configuration (`.env`) | `internal/config/config.go`, `dotenv.go`, `.env.example`, `docker-compose.yml` |
| OKF document model | `internal/okf/document.go`, `frontmatter.go` |
| Bundle read/write | `internal/okf/bundle.go` |
| Git backend | `internal/vcs/git.go` |
| GORM models & migrations | `internal/meta/models.go`, `internal/meta/migrations/` |
| Adapter contract | `internal/adapter/port.go`, `registry.go`, `lifecycle.go` |
| HTTP/CLI bridges | `internal/bridges/` |
| Engine plugins & SDK boundary | `internal/plugins/manifest/`, `internal/plugins/<engine>/plugin.yaml` |
| Attested Computation | `internal/compute/`, `internal/meta/postgres_exec.go` |
| Compute sidecars (bigquery/dbt/looker/python) | `internal/compute/sidecar.go`, `internal/compute/runtime.go`, `internal/bridges/outbound.go`, `docs/compute-sidecar.md` |
| Routing rules | `internal/router/rules.go` |
| System One | `internal/router/systemone.go` |
| Write / read / migrate | `internal/router/write.go`, `read.go`, `migrate.go` |
| Assembly | `internal/service/knowledge.go` |
| MCP server (protocol, tools, sessions, both transports) | `internal/mcp/`, `internal/handlers/mcp.go`, `internal/handlers/mcp_http.go`, `internal/cli/mcp.go`, `internal/service/mcp_backend.go`, `docs/mcp.md` |
| Backup & restore (archive, verify, scheduler, metadata port) | `internal/backup/`, `internal/meta/backup.go`, `internal/service/backup.go`, `internal/handlers/backup.go`, `internal/cli/backup.go`, `docs/backup.md` |
| API / CLI | `internal/handlers/http.go`, `internal/cli/root.go` |
| Authentication & permissions | `internal/auth/auth.go`, `internal/handlers/security.go` |
| Path safety | `internal/safepath/safepath.go` |
| Outbound allowlist | `internal/netsafe/netsafe.go` |
| Security posture docs | `docs/security.md`, `SECURITY.md` |
| Coverage gate, doubles and seams | `scripts/coverage/`, `docs/testing.md`, `Makefile` (`make cover`) |
| Trust-store scan | `scripts/check-emudhra.sh`, `make check-trust-store` |
| Web shell / views | `web/index.html`, `web/src/main.js`, `web/src/views/` |
| Embedded console, CSP, `AGENTMEM_CONSOLE_ENABLED` | `internal/webui/`, `internal/cli/root.go`, `.env.example` |
| Compute sidecar reference implementation | `examples/compute-sidecars/`, `internal/compute/sidecar.go` |
| Web languages & copy | `web/src/lib/languages.js`, `i18n.js`, `copy/` |
| Web themes | `web/src/lib/theme.js`, `web/src/style.css` |
| API docs skeleton | `web/src/lib/api-content.js`, `internal/handlers/http.go` |
| Web tests | `web/tests/` |

Real third-party engine SDK wiring belongs in a sidecar, not in agentmem. Each
compiled-in engine plugin declares that boundary as data in `plugin.yaml`
(`sdk_boundary`: sidecar, wire protocol version, endpoints/commands, capability
mapping, credential reference) and is validated by `make check-boundaries`.
Do not "silently" replace a bridge with an untestable native client: the offline
mock must stay reachable and observable, and every new capability needs a fake.

The endpoint table in `web/src/lib/api-content.js` is the user-facing half of
`internal/handlers/http.go`: a route, status code or auth requirement change must
be mirrored there, including the `headerLines` bearer/scope/rate-limit rows and
the `statusGroups` table. Request samples never carry a `subject` field.
`tryMeta` is the interactive half of the same table: one entry per route with
its query samples and a `write` flag, so a new endpoint cannot ship without a
request form; binary upload/download routes add `raw: true`, which shows an
explanation and disables sending. `web/tests/api-content.test.mjs` pins the 28
method+path combinations and the documented statuses, `api-try.test.mjs` pins
URL/header building, the write-confirmation rule and the raw branches,
`copy-fallback.test.mjs` demands a non-English translation for every key,
`style.test.mjs` keeps the console monochrome, and `security.test.mjs` keeps the
page CSP honest. The outbound sidecar wire protocol in `internal/bridges/` is not
part of the public API; do not document `/put`, `/query` or `/delete` as
agentmem endpoints.
