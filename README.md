<div align="center">
<a name="readme-top"></a>

# agentmem

**A knowledge hub for AI agents**

It keeps one authoritative, versioned knowledge body in **OKF + Git** and exposes pluggable<br/>
**RAG channels** (LlamaIndex / PageIndex / GraphRAG / LightRAG / pgvector) for the long tail, with a<br/>
**rule-first smart router** in front of both directions: it decides where every write lands and<br/>
where every read is answered from. Server-side structured state lives in **PostgreSQL via GORM**,<br/>
and **Attested Computations** turn sanctioned SQL kept in Git into verified, auditable numbers.

**English** · [简体中文](./README_cn.md) · [Docs](./docs/architecture.md) · [Release notes](./releasenotes.md) · [Security policy](./SECURITY.md)

[![][release-shield]][release-link] [![][go-shield]][go-link] [![][license-shield]][license-link] [![][lastcommit-shield]][lastcommit-link]
<br/>
[![][httpapi-shield]][httpapi-link] [![][tests-shield]][tests-link] [![][docs-shield]][docs-link] [![][i18n-shield]][web-console-link]
</div>

<details>
<summary><kbd>Table of contents</kbd></summary>

#### TOC

**Get started**

- [✨ Features](#-features)
- [🗺 Architecture](#-architecture)
- [📸 Screenshots](#-screenshots)
- [💾 Storage split](#-storage-split)
- [🚀 Quick start](#-quick-start)
- [🧰 Command line](#-command-line)
- [🔧 Configuration](#-configuration)

**Deploy & serve**

- [🛳 Deployment](#-deployment)
  - [`A` Run from source](#a-run-from-source)
  - [`B` Docker Compose](#b-docker-compose)
  - [`C` Production deployment](#c-production-deployment)
- [🔌 HTTP API](#-http-api)
- [🔐 Authentication and access control](#-authentication-and-access-control)

**Internals**

- [🧭 Smart routing](#-smart-routing)
- [🧩 Engine plugins](#-engine-plugins)
- [🧮 Attested Computations](#-attested-computations)
- [📊 Evaluation](#-evaluation)
- [🌐 Web console](#-web-console)

**Trust & governance**

- [🔏 Trust store security](#-trust-store-security)
- [🧪 Test](#-test)
- [🔨 Development](#-development)
- [📚 Documentation](#-documentation)
- [📝 License](#-license)
- [🤝 Engineering conventions](#-engineering-conventions)

</details>

## ✨ Features

agentmem answers one question for an agent: *which copy of this knowledge is the real one, and where should this question be answered?* The answer is never duplicated state. The body lives in Git as an **OKF bundle**, PostgreSQL holds only metadata keyed by `content_hash` + `commit_sha`, and every RAG index is a rebuildable projection that can be thrown away and recomputed.

The design draws on [HKUDS/DeepTutor][deeptutor-link] (pluggable retrievers, versioned indexes, offline retrieval evaluation) and [GoogleCloudPlatform/open-knowledge-format][okf-link] (OKF v0.2 frontmatter, progressive disclosure, Git as governance).

- 📜 **Git is the only authority for bodies** — Knowledge is reviewable, diffable and revertible. Postgres never stores a second copy, so there is no dual-body consistency problem.
- 🧭 **Rules run before System One** — A probabilistic choice can never override a deterministic authoritative decision. Ambiguity reaches the model; everything else short-circuits.
- 🔒 **Fail closed, not fail open** — Routing timeouts and errors land on the canonical body. There is no switch to disable that fallback.
- 🧪 **Offline tests are a hard constraint** — `go test ./...` passes without Postgres, network or credentials. Every external dependency has a fake.
- ✅ **User-perspective acceptance** — `make e2e` drives the real binary and HTTP API offline: 16 CLI commands, 28 routes, graph reads and writes, the typed ontology, backups and restores, MCP over HTTP and stdio (including JSON-RPC error codes and session bounds), the remote read-only engine, auth and the graph scope matrix, config fail-closed rules and the web console.
- 🧩 **Explicit engine registry** — Plugins are declared in `plugin.yaml` with a machine-checked `sdk_boundary`. Go `.so` plugins are deliberately avoided.
- 🕸️ **The graph is declared, not inferred** — A concept is both a document and a node; typed relations and the ontology live in frontmatter, PostgreSQL keeps only a discardable adjacency index, and unknown types or dangling targets warn instead of rejecting. Reads fuse text and neighbourhood rankers with RRF and report coverage gaps rather than answering from thin evidence.
- 💾 **Portable, verifiable backups** — One `.tar.gz` holds the OKF+Git bundle (including history) and the four metadata tables that cannot be rebuilt; every member is checked against its manifest `size` and SHA-256. Restore into an empty target keeps Git history (`exact`) or merges by `content_hash` with archive-wins (`merge`). CLI, HTTP and the console share one use case, and `serve` can run scheduled backups with retention.
- 🪶 **Zero-dependency console** — `web/` is plain ES modules, monochrome, 13 locales, no runtime framework and no CDN asset.

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 🗺 Architecture

`arch.png` shows the layers and trust boundary at a glance: entry points, the handler/auth gate, the MCP protocol core, service use cases, the rule-first router and attested computation on top of OKF + Git and PostgreSQL. Arrows follow the single-direction dependency rule; only `auth` / `safepath` / `netsafe` / `webui` are standard-library-only leaves. Chinese version: [`arch_cn.png`](./arch_cn.png).

<p align="center">
  <img src="./arch.png" alt="agentmem architecture" width="1100" />
</p>

`dataflow.png` traces five end-to-end paths — write, read, graph, computation and migration — and marks where each one touches Git, PostgreSQL and the rebuildable RAG projections. It also shows the fail-closed points: projection failure never rolls back a body, and a failed computation never returns `display_value`. Chinese version: [`dataflow_cn.png`](./dataflow_cn.png).

<p align="center">
  <img src="./dataflow.png" alt="agentmem data flows" width="1100" />
</p>

For the full narrative, see [docs/architecture.md](./docs/architecture.md).

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 📸 Screenshots

The Service status screen — a live view of health checks and recent routing decisions:

![agentmem console — Service status](screenshots/en/01_Status.png)

<details>
<summary><kbd>All 4 screens · English / 简体中文</kbd></summary>

| # | Screen | English | 简体中文 |
| --- | --- | --- | --- |
| 01 | Status | [PNG](screenshots/en/01_Status.png) | [PNG](screenshots/zh/01_状态.png) |
| 02 | API docs | [PNG](screenshots/en/02_API_docs.png) | [PNG](screenshots/zh/02_API_文档.png) |
| 03 | Knowledge graph | [PNG](screenshots/en/03_Knowledge_graph.png) | [PNG](screenshots/zh/03_知识图谱.png) |
| 04 | Backup | [PNG](screenshots/en/04_Backup.png) | [PNG](screenshots/zh/04_备份.png) |

</details>

The captures are taken from a running instance at a 1440 px viewport. Status and API docs are viewport shots; graph and backup are full-page shots. The graph/backup screens show the token-required notice when no bearer token is stored in the tab.

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 💾 Storage split

| Store | Holds | Authority |
|---|---|---|
| OKF bundle in Git | Knowledge bodies (Markdown + YAML frontmatter), `index.md`, `log.md`, sanctioned `.sql` computation bodies | Only canonical body |
| PostgreSQL (GORM) | Concept metadata, projection state, `content_hash` index, embedding fingerprints, routing decisions, computation verdicts, migration cursors, ACL | Only structured state |
| RAG adapters | Rebuildable projections | Never authoritative |

The two stores are linked by `content_hash` + `commit_sha`. PostgreSQL never copies a knowledge body, so there is no dual-body consistency problem. Conflicts are resolved **OKF-first** and explicitly surfaced, never hidden. See [docs/storage.md](./docs/storage.md).

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 🚀 Quick start

```bash
go test ./...
go run ./cmd/agentmem validate
go run ./cmd/agentmem put --id metrics/churn --type Metric \
  --title "Monthly churn" --description "Churn definition" \
  --body "# Definition" --visibility public --owner alice
go run ./cmd/agentmem query --q "define churn" --subject alice
go run ./cmd/agentmem migrate --direction canonical_to_rag --target memory
go run ./cmd/agentmem decisions --limit 10
```

Without `AGENTMEM_PG_DSN` the service uses a file-backed `MetaStore` fake (snapshot at `data/meta.fake.json`, so separate CLI processes share state), an in-memory vector store and a deterministic System One stub. No network, Postgres or API keys are needed. The snapshot is only an offline fallback; the production path is entirely PostgreSQL. No `.env` is required either: `config.Load` falls back to `Default()` when the file is absent.

The example bundle under `testdata/bundle/` contains a runnable Attested Computation. Copy it into `git.root` before using the `compute` command.

> `make validate` validates `.env.example`, not `.env`. Use `go run ./cmd/agentmem validate --env .env` to check a real configuration.

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 🧰 Command line

| Command | Key flags | Purpose |
|---|---|---|
| `serve` | `--addr` | Start the HTTP API |
| `put` | `--id` `--type` `--title` `--description` `--body` `--visibility` `--owner` `--subject` | Write a knowledge concept |
| `query` | `--q` `--subject` `--top-k` (5) | Route and execute a query |
| `migrate` | `--direction` `--target` `--job` `--dry-run` `--limit` | Reconcile canonical bodies with RAG projections |
| `decisions` | `--id` `--limit` (20) | Show the routing audit trail |
| `concepts` | — | List canonical concept ids |
| `compute` | `--id` `--subject` `--param name=value` (repeatable) | Execute an Attested Computation |
| `computations` | `--id` `--limit` (20) | Show the Attested Computation verdict audit |
| `validate` | — | Validate configuration |
| `eval` | `--dataset` `--k` (5) | Ranking evaluation on a JSONL dataset |
| `backup` | `--out DIR` `--keep N` | Write one archive and prune old ones |
| `backups` | `--dir DIR` | Show scheduler state and archive list (JSON) |
| `restore` | `--in NAME\|PATH` `--mode auto\|exact\|merge` `--conflict archive\|skip\|fail` `--dry-run` `--force` | Restore a bundle and metadata |
| `verify-backup` | `--in FILE` | Verify an archive offline (no config, no database) |
| `mcp` | `--token` `--token-env` `--subject` `--scopes` | Serve MCP over stdio (JSON-RPC per line) |

`serve`, `put`, `query`, `migrate`, `decisions`, `concepts`, `compute`, `computations`, `validate`, `backup`, `backups`, `restore` and `mcp` all accept `--env`; `AGENTMEM_ENV_FILE` selects the default env file. `eval` and `verify-backup` read no configuration.

`agentmem mcp` needs an identity before it starts: prefer `--token` (or `--token-env NAME`, default `AGENTMEM_MCP_TOKEN`) to resolve the same `Principal` a Bearer token would; with `AGENTMEM_AUTH_ENABLED=false` you may instead declare `--subject` plus `--scopes`. Missing both is a hard startup error, and protocol frames are the only thing written to `stdout`.

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 🔧 Configuration

Copy `.env.example` to `.env` and adjust it. `config.Load` reads that file (default `.env`, overridable by `--env` or `AGENTMEM_ENV_FILE`) and layers process environment variables on top; a missing file falls back to `Default()`. A closed whitelist of `AGENTMEM_*` keys is enforced: unknown keys, malformed values and unimplemented capabilities are hard errors (the `.env` equivalent of `KnownFields(true)`). Non-`AGENTMEM_*` keys such as `POSTGRES_*` are left for Docker Compose. Secrets live only in the gitignored `.env`, never in versioned files or logs.

| Variable | Default | Effect |
|---|---|---|
| `AGENTMEM_ENV_FILE` | `.env` | Path to the env file |
| `AGENTMEM_ADDR` | `127.0.0.1:8080` | HTTP listen address |
| `AGENTMEM_MODE` | `dev` | `dev` or `production` (production requires a DSN) |
| `AGENTMEM_CONSOLE_ENABLED` | `true` | Serve the embedded console at `GET /` and `/assets/*`; `false` makes those paths JSON `404` for a pure API deployment (with authentication on, an unauthenticated request still gets `401` first) |
| `AGENTMEM_GIT_ROOT` | `./data/bundle` | Root of the OKF bundle |
| `AGENTMEM_GIT_AUTHOR_NAME` | `agentmem` | Git commit author name |
| `AGENTMEM_GIT_AUTHOR_EMAIL` | `agentmem@localhost` | Git commit author email |
| `AGENTMEM_PG_DSN` | empty | PostgreSQL DSN; empty selects the offline fake |
| `AGENTMEM_VECTOR_DSN` | empty | pgvector DSN; empty reuses `AGENTMEM_PG_DSN` |
| `AGENTMEM_PG_MAX_OPEN_CONNS` | `25` | Max open connections |
| `AGENTMEM_PG_MAX_IDLE_CONNS` | `10` | Max idle connections |
| `AGENTMEM_PG_CONN_MAX_LIFETIME` | `30m` | Connection lifetime |
| `AGENTMEM_PG_LOG_LEVEL` | `warn` | GORM log level |
| `AGENTMEM_CONFLICT_POLICY` | `okf_wins` | Conflict resolution; fixed to `okf_wins` |
| `AGENTMEM_SYSTEMONE_ENDPOINT` | empty | AFM-D System One service endpoint |
| `AGENTMEM_SYSTEMONE_TIMEOUT_MS` | `5000` | System One timeout |
| `AGENTMEM_SYSTEMONE_CACHE_CAPACITY` | `256` | Decision cache size |
| `AGENTMEM_SYSTEMONE_MAX_CHOICES` | `255` | Max candidate count |
| `AGENTMEM_SYSTEMONE_MIN_CONFIDENCE` | `0.5` | Low-score protection threshold |
| `AGENTMEM_SYSTEMONE_FALLBACK` | `okf` | Eligible fallback target for low scores |
| `AGENTMEM_COMPUTE_TIMEOUT_MS` | `5000` | Computation timeout (`0` selects the default) |
| `AGENTMEM_COMPUTE_MAX_ROWS` | `100` | Max result rows (`0` selects the default) |
| `AGENTMEM_ADAPTERS` | `okf` + `memory` | JSON array of adapter entries |
| `AGENTMEM_ACL_DEFAULT_VISIBILITY` | `private` | `private` / `team` / `public` |
| `AGENTMEM_ACL_DEFAULT_OWNER` | `system` | Default owner (also the local subject when auth is off) |
| `AGENTMEM_AUTH_ENABLED` | `false` | Require a bearer token on every route except `GET /healthz` |
| `AGENTMEM_AUTH_TOKENS` | empty | JSON array of `{token_sha256, subject, scopes}`; digests only |
| `AGENTMEM_ALLOWED_ORIGINS` | empty | Comma-separated cross-origin consoles allowed to write |
| `AGENTMEM_EGRESS_ALLOWED_HOSTS` | empty | Outbound host allowlist (`api.example.com`, `*.example.com`) |
| `AGENTMEM_RATE_RPS` / `AGENTMEM_RATE_BURST` | `20` / `40` | Per-client token bucket |
| `AGENTMEM_TEST_PG_DSN` | unset | Optional real-PostgreSQL integration test target; ignored by the service |

Fail-closed routing is unconditional: there is no switch to disable the fallback to the canonical body on timeout or error. `AGENTMEM_EGRESS_ALLOWED_HOSTS` is required **in every mode**, not just production, as soon as an outbound HTTP endpoint is configured (System One, or any non-`cli` adapter); the check runs during `config.Load`, so `validate` catches it before the process starts.

`AGENTMEM_COMPUTE_TIMEOUT_MS` / `AGENTMEM_COMPUTE_MAX_ROWS` bound execution; `0` selects the built-in defaults (5000 ms / 100 rows). `AGENTMEM_ADAPTERS` takes a JSON array such as `[{"name":"okf","kind":"okf","enabled":true}]`; only entries with `"enabled":true` are assembled. `health:read` is an accepted scope but no route currently requires it.

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 🛳 Deployment

Two supported paths: run the binary against a DSN, or bring up the full stack with Docker Compose.

### `A` Run from source

Edit `.env` first: set `AGENTMEM_MODE=production`, `AGENTMEM_PG_DSN` and `POSTGRES_PASSWORD`.

```bash
cp .env.example .env
go run ./cmd/agentmem serve --env .env
go run ./cmd/agentmem validate --env .env
```

`internal/meta/migrations/001_init.sql` creates the metadata tables; `002_pgvector.sql` is best-effort and only applies when the `vector` extension is available; `003_computations.sql` adds the Attested Computation audit table. Migrations are versioned in `schema_migrations` and applied transactionally with an advisory lock. `AutoMigrate` is never the schema source.

### `B` Docker Compose

The repository ships `docker-compose.yml` (PostgreSQL + agentmem) and a multi-stage `Dockerfile`: the Go backend is built under `golang:1.27.3-alpine`, the static web console is bundled with Bun under `oven/bun:alpine`, and both are assembled into a minimal `alpine:3.21` image that runs as an unprivileged `agentmem` user. On a published GitHub release the same image is built from that Dockerfile and pushed to DockerHub (`ariacompute/agentmem-server`), Quay.io (`quay.io/ariacompute/agentmem-server`) and GHCR (`ghcr.io/ariacompute/agentmem-server`), tagged with the release tag and `latest`.

1. Create `.env` from the template:

   ```bash
   cp .env.example .env
   ```

   Compose consumes `.env` twice — for `${POSTGRES_DB}`-style interpolation and as the `env_file` for the app — so no credentials are committed.

2. Set at least the following for a working stack:

   ```dotenv
   POSTGRES_PASSWORD=<strong password>
   AGENTMEM_MODE=production
   AGENTMEM_PG_DSN=postgres://agentmem:<POSTGRES_PASSWORD>@postgres:5432/agentmem?sslmode=require
   AGENTMEM_AUTH_ENABLED=true
   AGENTMEM_AUTH_TOKENS='[{"token_sha256":"<64 hex>","subject":"console","scopes":["knowledge:read","knowledge:write","audit:read"]}]'
   ```

   `audit:read` is required by `GET /v1/decisions`; without it the console's Recent routing decisions card reports that a bearer token is needed. Store only the SHA-256 digest in `.env`, then paste the matching raw token into the API docs workbench so the status view can authenticate.

3. Build and start:

   ```bash
   docker compose up -d --build
   ```

   The `postgres` service uses `pgvector/pgvector:pg16`, is published only on loopback (`127.0.0.1:5432`), and has a `pg_isready` healthcheck; the `agentmem` service waits for it to be healthy, then runs `serve`. The app listens on `0.0.0.0:8080` inside the container and is published only on `127.0.0.1:8080`. Put a TLS-terminating reverse proxy (e.g. Nginx, Caddy) in front before exposing it beyond the host.

4. Verify:

   ```bash
   docker compose ps
   curl -i http://127.0.0.1:8080/healthz
   curl -i -H "Authorization: Bearer <raw token>" 'http://127.0.0.1:8080/v1/decisions?limit=20'
   go run ./cmd/agentmem validate --env .env
   ```

Data and the OKF bundle live in named volumes (`pgdata`, `agentmem_data`); `AGENTMEM_GIT_ROOT` is `/app/data/bundle` inside the container. To seed the bundle, copy `testdata/bundle/` into the volume (e.g. via a temporary container or `docker compose cp` against the running service).

The image carries no static directory: the console is compiled into the binary, so `http://127.0.0.1:8080/` serves the page and the same listener keeps answering the 28 documented API paths. An existing reverse proxy still belongs in front for TLS, but it no longer needs a document root.

**Trust-store refresh.** After the 2026-10 eMudhra/emSign CA key compromise, re-pull `pgvector/pgvector:pg16` and rebuild the agentmem image to refresh the shipped trust stores; verify offline with `make check-trust-store`.

### `C` Production deployment

Put the production values in `.env` (gitignored); never commit real secrets to `.env.example`. Process environment variables override `.env`, so a deployment can inject DSNs or tokens without editing the file.

```dotenv
POSTGRES_DB=agentmem
POSTGRES_USER=agentmem
POSTGRES_PASSWORD=<strong random password>
AGENTMEM_ADDR=127.0.0.1:8080
AGENTMEM_MODE=production
AGENTMEM_CONSOLE_ENABLED=true
AGENTMEM_GIT_ROOT=./data/bundle
AGENTMEM_PG_DSN=postgres://agentmem:<POSTGRES_PASSWORD>@postgres:5432/agentmem?sslmode=prefer
AGENTMEM_VECTOR_DSN=
AGENTMEM_BACKUP_ENABLED=true
AGENTMEM_BACKUP_INTERVAL_MS=21600000
AGENTMEM_BACKUP_DIR=./data/backups
AGENTMEM_BACKUP_KEEP=7
AGENTMEM_AUTH_ENABLED=true
AGENTMEM_AUTH_TOKENS='[{"token_sha256":"<64 hex sha256>","subject":"console","scopes":["knowledge:read","knowledge:write","migrate:run","audit:read","compute:run","graph:write"]}]'
AGENTMEM_ALLOWED_ORIGINS=
AGENTMEM_EGRESS_ALLOWED_HOSTS=
```

`AGENTMEM_MODE=production` fails closed at startup: `AGENTMEM_AUTH_ENABLED=true` and at least one token are mandatory, neither the DSN nor the vector DSN may contain `sslmode=disable`, and any non-empty outbound HTTP endpoint (System One, a non-`cli` adapter, or an `http` compute sidecar) requires `AGENTMEM_EGRESS_ALLOWED_HOSTS`. Store only the SHA-256 digest of the raw token in `.env`; generate it with `printf %s '<raw token>' | sha256sum` and keep the raw token in the client only. The scopes above are the full console/MCP set; trim them to the routes you actually expose. `audit:read` is required by `GET /v1/decisions`; graph writes, attestations and migrations additionally need `graph:write`, `compute:run` and `migrate:run`.

`AGENTMEM_PG_DSN` uses `sslmode=prefer`: it tries TLS and falls back to plaintext when the server does not offer it. That matches the bundled `pgvector/pgvector:pg16` image, which does not enable PostgreSQL TLS by default. Production validation still rejects `sslmode=disable`; if TLS must be enforced, configure server certificates and switch the DSN to `sslmode=require` (or `verify-full` with a trusted CA). `AGENTMEM_BACKUP_DIR` must stay outside `AGENTMEM_GIT_ROOT`; the archives are unencrypted, so protect them with filesystem permissions.

```bash
# 1) Create .env from the template and fill in the production values above
cp .env.example .env

# 2) Validate the production configuration before starting
go run ./cmd/agentmem validate --env .env

# 3) Build and start PostgreSQL + agentmem
docker compose up -d --build
```

Compose passes `GOPROXY=${GOPROXY:-https://goproxy.cn,direct}` into the backend build because WSL2/CN hosts often cannot reach `proxy.golang.org`. On a machine with direct access, run `GOPROXY=https://proxy.golang.org,direct docker compose up -d --build` to use the official proxy instead.

Compose still publishes PostgreSQL on `127.0.0.1:5432` and the service on `127.0.0.1:8080`; put a TLS-terminating reverse proxy in front before exposing either one beyond the host. Data, the OKF bundle and backup archives live in named volumes, so `docker compose down` does not delete them (add `-v` only when you really want to).

Verify:

```bash
curl -fsS http://127.0.0.1:8080/healthz
curl -fsS -H "Authorization: Bearer <raw token>" 'http://127.0.0.1:8080/v1/decisions?limit=20'
docker compose ps
go run ./cmd/agentmem validate --env .env
```

Logs: `docker compose logs -f agentmem`. Stop: `docker compose down` (add `-v` to also remove volumes).

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 🔌 HTTP API

| Method | Path | Scope | Purpose |
|---|---|---|---|
| GET | `/healthz` | public | Health of all adapters, plugins and stores |
| POST | `/v1/knowledge` | `knowledge:write` | Routed write (`concept_id`, `document`) |
| GET | `/v1/knowledge?id=` | `knowledge:read` | Canonical read with ACL check |
| POST | `/v1/query` | `knowledge:read` | Routed read with dual-path merge |
| POST | `/v1/migrate` | `migrate:run` | Incremental reconciliation (dry-run/resume) |
| GET | `/v1/decisions` | `audit:read` | Routing audit trail |
| GET | `/v1/concepts` | `knowledge:read` | Canonical concept ids |
| POST | `/v1/computations` | `compute:run` | Execute and attest a sanctioned computation |
| GET | `/v1/computations?concept_id=&limit=` | `audit:read` | Attested Computation verdict audit |
| GET | `/v1/graph` | `knowledge:read` | Graph size, per-type counts and staleness |
| GET | `/v1/graph/node?id=` | `knowledge:read` | Node detail: lineage, properties, edges, warnings |
| PUT | `/v1/graph/node` | `graph:write` | Create or update a node declaration |
| GET | `/v1/graph/neighbors?from=&depth=&direction=` | `knowledge:read` | Bounded neighbourhood expansion |
| GET | `/v1/graph/path?from=&to=&max_depth=` | `knowledge:read` | Shortest readable path |
| GET | `/v1/graph/search?q=&node_types=` | `knowledge:read` | Keyword lookup over nodes |
| GET | `/v1/graph/schema` | `knowledge:read` | Merged typed ontology |
| POST | `/v1/graph/answerability` | `knowledge:read` | Coverage, verdict and gaps |
| POST | `/v1/graph/retrieve` | `knowledge:read` | RRF fusion of text and graph rankers |
| POST | `/v1/graph/index` | `migrate:run` | Rebuild the projection from Git |
| POST | `/v1/graph/edges` | `graph:write` | Append a declared relation |
| POST | `/mcp` | `knowledge:read` | MCP JSON-RPC transport (Streamable HTTP) |
| GET | `/mcp` | `knowledge:read` | MCP event stream for a session |
| DELETE | `/mcp` | `knowledge:read` | Close an MCP session (`204`) |

Every route except `GET /healthz` requires the scope above; the same matrix is reproduced in [Authentication and access control](#-authentication-and-access-control). `401` / `403` / `429` match the error table in the console; a registered path with an unsupported method answers `405`. `POST /v1/computations` returns `200` for a verified value, `422` for an attestation failure or an unsupported runtime, `400` for an invalid contract or parameters, and `502` for an executor failure. Failed responses never carry `display_value`, and error bodies never echo SQL, DSNs or driver text.

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 🔐 Authentication and access control

With `AGENTMEM_AUTH_ENABLED=true`, every route except `GET /healthz` requires `Authorization: Bearer <token>`.

Configuration stores only the SHA-256 digest of each token:

```bash
printf %s 'your-token' | sha256sum
```

```dotenv
AGENTMEM_AUTH_ENABLED=true
AGENTMEM_AUTH_TOKENS='[{"token_sha256":"<64 hex>","subject":"console","scopes":["knowledge:read","knowledge:write"]}]'
```

| Route | Scope |
|---|---|
| `GET /healthz` | public |
| `GET /v1/knowledge`, `POST /v1/query`, `GET /v1/concepts` | `knowledge:read` |
| `POST /v1/knowledge` | `knowledge:write` |
| `POST /v1/migrate` | `migrate:run` |
| `GET /v1/decisions`, `GET /v1/computations` | `audit:read` |
| `POST /v1/computations` | `compute:run` |
| `GET /v1/graph*`, `POST /v1/graph/answerability`, `POST /v1/graph/retrieve`, `POST /mcp` | `knowledge:read` |
| `PUT /v1/graph/node`, `POST /v1/graph/edges` | `graph:write` |
| `POST /v1/graph/index` | `migrate:run` |

Missing or unknown credentials answer `401` with `WWW-Authenticate: Bearer`; a valid token without the required scope answers `403`; exceeding `AGENTMEM_RATE_RPS` answers `429`. Private documents are readable only by their owner (an explicit `acl` grant wins), anonymous writes are refused, and a read denied by ACL is indistinguishable from a missing document (`404`) so existence cannot be probed.

Tokens are static: rotating one means editing `.env` and restarting. `AGENTMEM_MODE=production` refuses to start without authentication, without at least one token, with a DSN containing `sslmode=disable`, or with an outbound endpoint but no `AGENTMEM_EGRESS_ALLOWED_HOSTS`. Identity is established once, at the handler boundary: a subject in a request body or query string is ignored, never trusted. See [docs/security.md](./docs/security.md) for the threat model.

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 🧭 Smart routing

Deterministic rules run first, in order, and the first match short-circuits:

| Rule | When | Result |
|---|---|---|
| `R1` authoritative write | write + authoritative | canonical only (confidence 1.0) |
| `R2` sensitive write | write + sensitive | canonical only (0.95) |
| `R3` definition query | read + definition | canonical only (1.0) |
| `R4` canonical update | write + existing canonical | canonical + first non-canonical channel (0.9) |
| `R5` large document | write + body ≥ 4096 bytes | canonical + every non-canonical channel (0.85) |
| `R6` exploratory query | read + exploratory | non-canonical channels, canonical as fallback (0.8) |
| `R7` aggregate dual read | read + aggregate | canonical + non-canonical channels (0.75) |

Only ambiguous tasks reach the **AFM-D System One** choice service. The client appends `/v1/systemone` to `AGENTMEM_SYSTEMONE_ENDPOINT` — that path is outbound, it is not a route of this service. It runs with a 5000 ms timeout, a 256-entry decision cache, `min_confidence` low-score protection, a `max_choices` candidate cap, and a fail-closed fallback to the canonical body. The fail-closed fallback is structural: it is hard-set at construction and cannot be configured away.

Routing is **dual-path**: writes decide projections, reads decide query channels, and migration reconciles existing knowledge in both directions. See [docs/routing.md](./docs/routing.md).

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 🧩 Engine plugins

`internal/adapter` defines the `Adapter` port. Built-ins cover the canonical body and local projections; the four Python-ecosystem engines are first-class Go plugin packages under `internal/plugins/<engine>/`.

| Engine | kind | Wire protocol | Capabilities |
|---|---|---|---|
| OKF (built-in) | `okf` | in-process | canonical lookup, query only |
| Memory (built-in) | `memory` | in-process | vector / semantic |
| pgvector (built-in) | `pgvector` | parameterized SQL | vector / semantic |
| LlamaIndex | `llamaindex` | HTTP | vector / semantic |
| PageIndex | `pageindex` | HTTP | semantic / page_level |
| GraphRAG | `graphrag` | CLI stdio | graph |
| LightRAG | `lightrag` | HTTP | vector / semantic / graph |

Each plugin owns a validated `plugin.yaml` with a declarative `sdk_boundary` (sidecar, `agentmem-bridge/v1` wire protocol, endpoints, capability mapping, credential reference), an `Adapter` + `Lifecycle` implementation, health checks and a versioned protocol fingerprint. The real SDK connection lives behind that boundary — a sidecar implements the line protocol — rather than in a code comment. Go `.so` plugins are deliberately avoided; the registry is explicit and configuration-driven. An empty `endpoint` selects the deterministic offline mock, and `make check-boundaries` keeps the boundary declarative. The generic `http` and `cli` kinds remain available for custom engines. See [docs/plugins.md](./docs/plugins.md) and [docs/adapters.md](./docs/adapters.md).

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 🧮 Attested Computations

`POST /v1/computations` and `agentmem compute` load a sanctioned computation from OKF+Git, bind only declared parameter values, execute it through the `postgres` runtime, and return a value **only after** a deterministic Go attester verifies provenance and display-value fidelity. `bigquery`, `dbt`, `python` and `looker` execute through an outbound sidecar declared in `AGENTMEM_COMPUTE_SIDECARS` (`http` endpoint or bare `cli` command); with no sidecar they stay fail-closed and return `Unsupported`. A sidecar receipt must echo the SHA-256 of the body it ran, and job id, result and display value are always recomputed in Go. Protocol: [docs/compute-sidecar.md](docs/compute-sidecar.md); a runnable reference implementation with an offline mode lives in [examples/compute-sidecars](./examples/compute-sidecars). Every outcome (pass, rejection, error) is audited in `computation_runs` (offline: `data/meta.fake.json`).

```bash
go run ./cmd/agentmem compute --id computations/revenue-postgres --param year=2026
go run ./cmd/agentmem computations --limit 10
```

`testdata/bundle/computations/revenue-postgres.md` is a runnable example; see [docs/computations.md](./docs/computations.md).

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 📊 Evaluation

```bash
go run ./cmd/agentmem eval --dataset testdata/eval.jsonl --k 5
```

Reports Recall@k, Precision@k, nDCG@k, MRR, MAP and HitRate@k as pure functions with no LLM judge. See [docs/architecture.md](./docs/architecture.md) for the metric conventions (coverage recall vs binary hit rate).

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 🌐 Web console

`web/` is a dependency-free ES module console with four views: **Status** (health + recent routing decisions), **API docs** (all 28 HTTP method + path combinations, request/response samples, conventions and error codes), **Graph** (index freshness, node search, lineage, neighbourhood walk and answerability) and **Backup** (scheduler state, archive table with download, create, upload and a confirmed restore form with its report).

- **Served by the binary.** Vite bundles `web/` straight into `internal/webui/dist`, `//go:embed` compiles that directory into `agentmem`, and `serve` answers `GET /` with the page and `/assets/*` with the hashed bundles. No reverse-proxy document root, no second process, no runtime JS dependency.
- **Build stamp.** The footer shows `<tag>[@<7-char commit>]` from `GET /healthz`, to the left of the tagline. `version` is public, but the exact `commit` is a build fingerprint: when authentication is on, only a bearer-authenticated probe receives it, so anonymous console visitors see just the tag (auth-disabled dev/offline keeps the full stamp). The console's status loader sends its stored token to `/healthz` as well as `/v1/decisions`, so the footer shows the full stamp once a token is present. Release archives and container images stamp the exact release tag; `make build` stamps only a tag that is on HEAD and otherwise builds as `dev`. `dev`/`unknown` are sentinels, so an unstamped build renders no footer line.
- **Optional.** `AGENTMEM_CONSOLE_ENABLED=false` disables it at configuration time: `GET /` and `/assets/*` answer JSON `404` once a request passes authentication (an unauthenticated request still gets `401` first while authentication is on), and the 28 API routes, the permission matrix, rate limiting and `GET /healthz` are unchanged. Use it when the service only ever needs an API surface.
- **Try it in place.** Every endpoint row expands into a workbench: editable query parameters and JSON body, one click to send a real same-origin request, then status code, duration, a subset of response headers and a pretty-printed body. Write routes (`POST /v1/knowledge`, `POST /v1/migrate`, `POST /v1/computations`, `PUT /v1/graph/node`, `POST /v1/graph/index`, `POST /v1/graph/edges`) require an explicit confirmation first.
- **Graph view.** `?view=graph` adds the graph view: index freshness (`fresh` / `stale` / `rebuilding`), a keyword and type filter over declared nodes, a sticky detail panel with sources and lineage, properties, Attested Computation summary and in/out edge tables, a depth- and direction-bounded neighbourhood walk, and an answerability panel that renders coverage with a native `<progress>` next to the explicit gap list. Tables are query containers: below 560px each cell is relabelled and stacked, and every column header stays sticky while scrolling.
- **Backup view.** `?view=backup` shows scheduler state and the last run, the archive table with a download action, an immediate backup button, an upload control for an existing archive, and a restore form (mode, conflict policy, dry run, explicit confirmation) that renders the report counts plus the first 100 actions. Downloads go `fetch → Blob`; the token never appears in a URL.
- **Credentials stay in the tab.** The bearer token is kept in `sessionStorage` only, sent as an `Authorization` header, never appended to a URL, a saved draft or a log line; closing the tab drops it.
- 13 languages, matching agenthub: `en`, `zh`, `zh-TW`, `es`, `fr`, `de`, `it`, `ru`, `ja`, `ko`, `pt`, `ar`, `hi`. Resolution order is `?lang=` > local storage > browser language > English; English is the fallback for a missing key. Arabic flips the layout to RTL. Status-page notices such as "recent decisions need a bearer token" go through `t()` localisation keys, so a non-Chinese locale never falls back to the Chinese source.
- **One adaptive layout for PC and mobile.** At narrow widths (≤650px) the top bar folds into two rows: brand and refresh/language/theme above, the four view tabs below sharing the full row. Tabs and icon buttons keep a 44px touch target; coarse-pointer devices (tablets, touch laptops) get the same enlarged targets while fine-pointer PCs stay compact. `viewport-fit=cover` pairs with safe-area insets for notched screens, page height and clamped panels use `dvh` fallbacks, and narrow card tables flow with the page instead of nesting a second scroll region (the reset is placed after the baseline `.table-wrap` rule so it wins the cascade). The 621–650px gap is covered by the two-row breakpoint, so no horizontal overflow. Full re-renders return keyboard focus to the same `data-focus-key` control.
- Light and dark themes share one monochrome grey scale. The theme is resolved before the first paint, follows the OS until the visitor picks one, and only an explicit choice is stored in `agentmem.theme`.
- `?view=docs` opens the API documentation directly; `?view=graph` opens the graph view; `?view=backup` opens the backup view.
- Methods, paths, field names and JSON samples render verbatim in every locale; only prose is translated. Endpoint data mirrors `internal/handlers/http.go`.
- The console is a public page (like `GET /healthz`); the API calls it makes still need a token. Its CSP is a response header assembled at startup from the embedded page (`script-src 'self'` plus the inline theme script's SHA-256), so the digest cannot drift, while API answers keep `default-src 'none'`. The meta tag in `web/index.html` remains the static-hosting fallback and `web/tests/security.test.mjs` still recomputes it.
- Console sources render only through DOM nodes: `web/tests/security.test.mjs` masks comments, strings/template text and regex literals, then scans `web/src/**` for `innerHTML` / `outerHTML` / `insertAdjacentHTML` / `document.write` / `writeln` sinks — including computed member keys in both quoted and template-literal form (`` node['innerHTML'] `` / `` node[`innerHTML`] ``) and bare calls — and reports each use with its line number; mentions in comments, strings or plain template text do not trip it.
- Web rendering is checked with [impeccable][impeccable-link]; the monochrome invariant is kept and the `.notice` side-accent border (a known slop tell) is intentionally avoided. The v13 element-level cleanup (functional text ≥11px, failure detail ≥12px, docs prose `66ch`, borderless scroll container, h1→h2→h3 outline) is pinned as CSS/DOM assertions in `web/tests/style.test.mjs`, which resolves the full cascade (all matching rules including nested `@media` / `@container`, ordered by `!important`, specificity and source order) so a later overriding rule cannot bypass it. The size floor expands the `font` shorthand into `font-size`; rendered-value assertions use the cascade resolver rather than text regexes (regexes are only for structural facts such as "the media block is present"), and the phone breakpoint is pinned at ≥650px.

```bash
# Source-level check (no browser needed)
make web-audit

# Live element-level check: backend → dev server → scan
go run ./cmd/agentmem serve  # repo root, listens on :8080
cd web && bun run dev        # Vite dev server on :5173
bun run audit:live           # = bun x impeccable detect http://localhost:5173

# Save the report (redirect output; findings print to the terminal by default)
bun x impeccable detect http://localhost:5173 --json > impeccable-report.json
bun x impeccable detect http://localhost:5173 > impeccable-report.txt
bun x impeccable detect http://localhost:5173 --quiet
```

Editing the console means rebuilding the embed output: `cd web && bun install --frozen-lockfile && bun run build` (or `make web`) rewrites `internal/webui/dist`, which is committed so `go build` and `go test ./...` stay bun-free and offline. `make web-verify` rebuilds and fails if that directory is stale. No runtime framework is required, and the Go binary does not depend on a JS runtime. Frontend checks run offline with `cd web && bun test` (Bun's built-in test runner, no extra dependencies); `web/bunfig.toml` makes that run a real gate by failing below 100% line or function coverage of `web/src/**`.

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 🤖 MCP server

The binary is an MCP server on two transports that share one protocol core (`internal/mcp`) and one authorisation path:

| Transport | Entry point | Identity |
|---|---|---|
| Streamable HTTP | `POST` / `GET` / `DELETE /mcp` | the existing `Authorization: Bearer` middleware |
| stdio | `agentmem mcp` | `--token` / `--token-env`, or `--subject` + `--scopes` when auth is off |

- Revisions: `2025-06-18` (default), `2025-03-26`, and a stateless `2024-11-05` fallback. `initialize` echoes the requested revision; every result carries both `structuredContent` and a `content[0].text` JSON string.
- Sessions: `initialize` returns `Mcp-Session-Id`; a stateful revision without a valid session is `404` + `-32004`; `GET /mcp` streams events for a session and `DELETE /mcp` closes it with `204`.
- Read tools (always listed, all reaching the same ACL): `search_terms`, `get_node`, `neighbors`, `path`, `check_answerable`, `graph_schema`, `graph_stats`, `graph_retrieve`, `query`, `list_concepts`, `read_knowledge`, `list_decisions`, `list_computations`.
- Write tools (`put_knowledge`, `put_graph_node`, `append_graph_edge`, `run_computation`, `rebuild_graph_index`) are registered only when `AGENTMEM_MCP_WRITE=true`, and each call is checked against its own scope (`knowledge:write` / `graph:write` / `compute:run` / `migrate:run`) before it reaches `service`. With the switch off they are indistinguishable from unknown tools (`-32602`).

```json
{
  "mcpServers": {
    "agentmem": {
      "command": "agentmem",
      "args": ["mcp", "--env", "/etc/agentmem.env", "--subject", "alice", "--scopes", "knowledge:read"]
    }
  }
}
```

Full protocol, error codes and client setup: [`docs/mcp.md`](./docs/mcp.md).

### Test the MCP server

stdio — one JSON-RPC frame per line on stdin, and only protocol frames on `stdout`. Every `mcp` process needs an identity before it starts: with `AGENTMEM_AUTH_ENABLED=true` you must supply a bearer token whose SHA-256 digest is listed in `AGENTMEM_AUTH_TOKENS`; the `--subject` + `--scopes` fallback is accepted only when auth is disabled. See [`docs/security.md`](./docs/security.md) for token digest setup.

Both examples below use `--env .env.example` (dev mode, no Postgres) so they run offline; drop that flag to use your own `.env`.

With authentication enabled, register a digest for your token and pass the token at startup:

```bash
TOKEN='local-test-token'
DIGEST=$(printf %s "$TOKEN" | sha256sum | cut -d' ' -f1)
printf '%s\n' \
  '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}' \
  '{"jsonrpc":"2.0","id":2,"method":"tools/list"}' \
  | AGENTMEM_AUTH_ENABLED=true \
    AGENTMEM_AUTH_TOKENS="[{\"token_sha256\":\"$DIGEST\",\"subject\":\"alice\",\"scopes\":[\"knowledge:read\"]}]" \
    AGENTMEM_MCP_TOKEN="$TOKEN" \
    go run ./cmd/agentmem mcp --env .env.example
```

`AGENTMEM_MCP_TOKEN` is read from the process environment only (it is never stored in `.env`); `--token-env NAME` reads any other variable, and `--token <value>` passes it directly. A missing token with auth enabled is a hard startup error (`exit 1`) and nothing is written to `stdout`. If your `.env` already lists the digest, just set `AGENTMEM_MCP_TOKEN` and drop the injected `AGENTMEM_AUTH_*` variables.

For a token-free local test, leave auth off and declare the subject instead:

```bash
printf '%s\n' \
  '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}' \
  '{"jsonrpc":"2.0","id":2,"method":"tools/list"}' \
  | go run ./cmd/agentmem mcp --env .env.example --subject alice --scopes knowledge:read
```

Streamable HTTP — start `go run ./cmd/agentmem serve` in one terminal, then send requests from another. The `curl -N` event stream blocks until you stop it or close the session, so run that line in a separate terminal:

```bash
# 1. initialize: copy Mcp-Session-Id from the response headers
curl -i -sS http://127.0.0.1:8080/mcp \
  -H 'Content-Type: application/json' \
  -H 'Authorization: Bearer <token>' \
  -d '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}'

# 2. call a read tool with that session and the negotiated version
curl -sS http://127.0.0.1:8080/mcp \
  -H 'Content-Type: application/json' \
  -H 'Mcp-Session-Id: <session-id>' \
  -H 'MCP-Protocol-Version: 2025-06-18' \
  -H 'Authorization: Bearer <token>' \
  -d '{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"search_terms","arguments":{"query":"churn","limit":5}}}'

# 3. in another terminal, open the event stream; then close the session
curl -N -sS -H 'Mcp-Session-Id: <session-id>' -H 'Authorization: Bearer <token>' http://127.0.0.1:8080/mcp
curl -i -sS -X DELETE -H 'Mcp-Session-Id: <session-id>' -H 'Authorization: Bearer <token>' http://127.0.0.1:8080/mcp
```

With `AGENTMEM_AUTH_ENABLED=true`, the `Authorization: Bearer <token>` header is required on every `/mcp` call (omit it when auth is off); write tools additionally need `AGENTMEM_MCP_WRITE=true` and the tool's own scope (`put_knowledge` needs `knowledge:write`). The offline acceptance suite covers these paths end to end (`C43`–`C46`, `H51`–`H82`, `S22`–`S25`):

```bash
make e2e E2E_ARGS='--filter ^H'  # HTTP group, including MCP sessions, tools, errors and capacity
```

`--filter` only narrows reporting; the requests still run in the same order so session state stays consistent. See [docs/e2e.md](./docs/e2e.md) for the case matrix.

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 🔏 Trust store security

The 2026-10 eMudhra (emSign) intermediate CA key compromise is covered in two layers: Go 1.27.3 ships the `crypto/x509` blocklist, and the runtime image refreshes its Alpine `ca-certificates` bundle at build time. `make check-trust-store` scans a system or image CA bundle offline for the known root/intermediate SHA-256 fingerprints (exit `0` clean, `1` hit, `2` unreadable):

```bash
make check-trust-store
docker run --rm --entrypoint cat <image> /etc/ssl/certs/ca-certificates.crt > /tmp/image-ca.crt
scripts/check-emudhra.sh /tmp/image-ca.crt
```

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 🧪 Test

agentmem ships a user-perspective black-box acceptance suite that drives the compiled binary and the real HTTP API — no unit tests, no internal packages, fully offline.

```bash
make e2e                               # full run, including existing gates
make e2e E2E_ARGS='--no-gates'         # skip go vet / go test / go build / make validate /
                                       #   check-boundaries / eval / check-trust-store;
                                       #   still proves the coverage gate rejects a 50%
                                       #   profile and that make cover is wired into make and CI
./scripts/e2e.sh --filter '^H' --keep  # HTTP cases only; keep the temp workspace
# Optional: run the same 246 cases against a caller-provisioned PostgreSQL database.
E2E_PG_DSN='postgres://user:pass@127.0.0.1:5432/agentmem_e2e?sslmode=prefer' make e2e
```

What it covers: all 16 CLI commands and all 28 HTTP routes end-to-end, plus the auth/scope matrix, ACL, rate limiting, config fail-closed rules, MCP over HTTP and stdio (JSON-RPC error codes, batching and session capacity), backup artifacts and restores (tamper rejection, exact round-trip, merge with dry-run), Web console static checks, the `bigquery` / `dbt` / `looker` sidecar runtimes through the reference implementation, the API-only posture with the console switched off, and cross-process state. It finishes with the existing `go vet` / `go test` / `go build` / `make validate` / `make check-boundaries` / `make eval` / `make check-trust-store` gates, plus a case that proves the coverage gate rejects an under-covered profile.

By default everything runs offline (`GOPROXY=off`, file-fake store, no Postgres/network/credentials). Set `E2E_PG_DSN` or pass `--postgres-dsn` to run the same cases against real PostgreSQL; the main profile uses that database, while restore and merge use `_restore` / `_merge` databases on the same server so exact restore cannot wipe the metadata that the main profile's later cross-process assertions read. Reset all three databases before every run, and seed the main one with the `orders` fixture required by the sanctioned SQL; the script never creates or drops databases. A missing optional `bun` or `openssl` is reported as `SKIP`, never silently passed. See [docs/e2e.md](./docs/e2e.md) for the full case matrix, exit codes and troubleshooting.

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 🔨 Development

| Target | Effect |
|---|---|
| `make test` | `go test ./... -count=1` |
| `make vet` | `go vet ./...` |
| `make build` | single binary at `bin/agentmem` |
| `make run` | build, then `serve --env .env` |
| `make validate` | strict validation of `.env.example` |
| `make eval` | ranking metrics from `testdata/eval.jsonl` |
| `make check-boundaries` | enforce declarative SDK boundary + plugin tests |
| `make check-trust-store` | offline eMudhra/emSign CA fingerprint scan |
| `make web` | install the console and rebuild `internal/webui/dist` with Vite |
| `make web-verify` | rebuild and fail if the committed embed output is stale |
| `make web-audit` | source-level web rendering/slop check via impeccable |
| `make clean` | remove `bin/` (`internal/webui/dist` is a committed build input) |
| `make e2e` | user-perspective offline black-box acceptance ([Test](#-test)) |
| `make cover` | per-package statement coverage gate at 100% ([docs/testing.md](./docs/testing.md)) |
| `cd web && bun test` | console suites plus the 100% line/function gate from `web/bunfig.toml` |

`go test ./...` passes without Postgres, network or credentials. Set `AGENTMEM_TEST_PG_DSN` to enable the optional real-PostgreSQL integration test.

`make cover` is a hard gate: every package must be exercised by tests inside that package, so a package covered only from another package's tests still fails. The PostgreSQL store is covered offline through `sqlmock`, while the daily `postgres-integration` job keeps proving the real SQL semantics. See [docs/testing.md](./docs/testing.md) for the measurement rules, the exclusion policy (currently empty) and the seam inventory.

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 📚 Documentation

All detailed docs live under [`docs/`](./docs) and are written in Chinese:

| Document | What it covers |
|---|---|
| [Architecture](./docs/architecture.md) | Layering rules, ports and adapters, the no-upward-import contract |
| [HTTP API](./docs/api.md) | Endpoint contract: 28 method+path pairs, permission matrix, error model, samples, compatibility and change rules |
| [Security](./docs/security.md) | Identity, ACL, egress allowlist, error redaction, production fail-closed |
| [Storage](./docs/storage.md) | OKF+Git bodies vs PostgreSQL metadata, hashes, conflict surfacing |
| [OKF conformance](./docs/okf-conformance.md) | The permissive OKF v0.2 subset: only `type` is required |
| [Adapters](./docs/adapters.md) | The unified `Adapter` contract and capability tags |
| [Engine plugins](./docs/plugins.md) | Four engines as Go packages, declarative `sdk_boundary` |
| [Attested Computation](./docs/computations.md) | Contract, parameter binding, attester chain, verdict audit |
| [Routing](./docs/routing.md) | Rule-first decision, System One, dual-path reconciliation |
| [Knowledge graph](./docs/graph.md) | Frontmatter declarations, typed ontology, projection sync, RRF and answerability |
| [MCP server](./docs/mcp.md) | Streamable HTTP + stdio transports, protocol versions, sessions, tool catalogue and scopes |
| [Backup and restore](./docs/backup.md) | Archive format, verification bounds, exact vs merge restore, scheduler, runbook |
| [Testing and coverage](./docs/testing.md) | Per-package 100% statement gate, PostgreSQL doubles, seam inventory |
| [E2E acceptance](./docs/e2e.md) | User-perspective offline black-box suite, case matrix and troubleshooting |

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 📝 License

MIT. See [LICENSE](./LICENSE).

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 🤝 Engineering conventions

This repository follows the Harness Engineering philosophy: the repository is the agent's context, and the documents that govern it are versioned alongside the code.

- [`AGENTS.md`](./AGENTS.md) — agent engineering context entry and directory index
- [`requirements.md`](./requirements.md) — requirements spec (feature boundaries / exceptions / acceptance criteria), human-review-gated before implementation
- [`task.md`](./task.md) — implementation task checklist
- [`SECURITY.md`](./SECURITY.md) — how to report a vulnerability

<div align="right">

[![][back-to-top]](#readme-top)

</div>

---

<div align="center">

Copyright © 2026 [ariacompute][org]. <br/>
This project is [MIT](./LICENSE) licensed.

</div>

<!-- LINK GROUP -->

[org]: https://github.com/ariacompute
[deeptutor-link]: https://github.com/HKUDS/DeepTutor
[okf-link]: https://github.com/GoogleCloudPlatform/open-knowledge-format
[impeccable-link]: https://github.com/pbakaus/impeccable

[release-shield]: https://img.shields.io/github/v/release/ariacompute/agentmem?style=flat-square&labelColor=black&color=555
[release-link]: https://github.com/ariacompute/agentmem/releases
[go-shield]: https://img.shields.io/github/go-mod/go-version/ariacompute/agentmem?style=flat-square&labelColor=black&color=555
[go-link]: ./go.mod
[license-shield]: https://img.shields.io/github/license/ariacompute/agentmem?style=flat-square&labelColor=black&color=555
[license-link]: ./LICENSE
[lastcommit-shield]: https://img.shields.io/github/last-commit/ariacompute/agentmem?style=flat-square&labelColor=black&color=555
[lastcommit-link]: https://github.com/ariacompute/agentmem/commits

[httpapi-shield]: https://img.shields.io/badge/HTTP_API-28_routes-555?style=flat-square&labelColor=black
[httpapi-link]: #-http-api
[tests-shield]: https://img.shields.io/badge/tests-offline_first-555?style=flat-square&labelColor=black
[tests-link]: ./Makefile
[docs-shield]: https://img.shields.io/badge/docs-12_guides-555?style=flat-square&labelColor=black
[docs-link]: ./docs
[i18n-shield]: https://img.shields.io/badge/console-13_locales-555?style=flat-square&labelColor=black
[web-console-link]: #-web-console

[back-to-top]: https://img.shields.io/badge/-BACK_TO_TOP-151515?style=flat-square
