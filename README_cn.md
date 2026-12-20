<div align="center">
<a name="readme-top"></a>

# agentmem

**面向 Agent 的知识中枢**

以 **OKF + Git** 保存唯一权威、可版本化的知识正文，用可插拔的<br/>
**RAG 通道**（LlamaIndex / PageIndex / GraphRAG / LightRAG / pgvector）覆盖长尾检索，<br/>
再由 **规则优先的智能路由** 同时管住两个方向：每条知识写向哪里、每次提问从哪里取回。<br/>
服务端自身的结构化数据存放在 **PostgreSQL（GORM）**；**Attested Computation** 把 Git 中<br/>
受批准的 SQL 变成经过验证、可审计的数值。

[English](./README.md) · **简体中文** · [文档](./docs/architecture.md) · [发布说明](./releasenotes_cn.md) · [安全策略](./SECURITY.md)

[![][release-shield]][release-link] [![][go-shield]][go-link] [![][license-shield]][license-link] [![][lastcommit-shield]][lastcommit-link]
<br/>
[![][httpapi-shield]][httpapi-link] [![][tests-shield]][tests-link] [![][docs-shield]][docs-link] [![][i18n-shield]][web-console-link]
</div>

<details>
<summary><kbd>Table of contents</kbd></summary>

#### TOC

**上手**

- [✨ 功能](#-功能)
- [🗺 架构](#-架构)
- [📸 快照](#-快照)
- [💾 存储职责](#-存储职责)
- [🚀 快速开始](#-快速开始)
- [🧰 命令行](#-命令行)
- [🔧 配置](#-配置)

**部署与服务**

- [🛳 部署](#-部署)
  - [`A` 源码运行](#a-源码运行)
  - [`B` Docker Compose](#b-docker-compose)
  - [`C` 生产环境部署](#c-生产环境部署)
- [🔌 HTTP API](#-http-api)
- [🔐 身份认证与访问控制](#-身份认证与访问控制)

**内部机制**

- [🧭 智能路由](#-智能路由)
- [🧩 引擎插件](#-引擎插件)
- [🧮 受批准计算](#-受批准计算)
- [📊 评测](#-评测)
- [🌐 Web 控制台](#-web-控制台)

**信任与治理**

- [🔏 信任库安全](#-信任库安全)
- [🧪 测试](#-测试)
- [🔨 开发](#-开发)
- [📚 文档](#-文档)
- [📝 许可证](#-许可证)
- [🤝 工程约定](#-工程约定)

</details>

## ✨ 功能

agentmem 只回答 Agent 的一个问题：*这份知识的哪一份副本才算数，这个问题又该由谁回答？* 答案绝不是「两份状态」。正文以 **OKF bundle** 形式活在 Git 里，PostgreSQL 只保存以 `content_hash` + `commit_sha` 为键的元数据，每个 RAG 索引都是可以随时丢弃重建的投影。

设计参考 [HKUDS/DeepTutor][deeptutor-link]（可插拔检索、索引版本化、离线检索评测）与 [GoogleCloudPlatform/open-knowledge-format][okf-link]（OKF v0.2 frontmatter、渐进式披露、Git 治理）。

- 📜 **Git 是正文唯一权威** —— 知识可评审、可 diff、可回滚；Postgres 不存第二份正文，因此不存在双正文一致性问题。
- 🧭 **规则先于 System One** —— 概率选择永远不能覆盖确定性的权威判断；只有真正模糊的任务才交给模型，其余一律短路。
- 🔒 **失败关闭而非失败放行** —— 路由超时或报错一律回落到主干正文，且不存在关闭该行为的开关。
- 🧪 **离线测试是硬约束** —— `go test ./...` 无需 Postgres、网络或凭据即可通过，每个外部依赖都有 fake。
- ✅ **用户视角验收** —— `make e2e` 离线驱动真实二进制与 HTTP API，覆盖 16 条 CLI 命令、28 条路由、图读写、类型化本体、备份与恢复、HTTP 与 stdio 两条 MCP 传输（含 JSON-RPC 错误码与会话上限）、远程只读引擎、鉴权与图 scope 矩阵、配置故障关闭与 Web 控制台。
- 🧩 **显式引擎注册表** —— 插件由 `plugin.yaml` 声明，`sdk_boundary` 由机器校验；刻意不使用 Go `.so` 动态插件。
- 🕸️ **图靠声明而非推断** —— 概念既是文档也是节点：类型化关系与本体写在 frontmatter，PostgreSQL 只存可丢弃的邻接索引，未知类型与断链只告警不拒绝；读路径用 RRF 融合文本与邻域排序，并在证据不足时给出覆盖率缺口而不是硬答。
- 💾 **可移植、可校验的备份** —— 单个 `.tar.gz` 装着 OKF+Git bundle（含历史）与四张无法重建的元数据表；每个成员都按 manifest 的 `size` 与 SHA-256 校验。空目标 `exact` 恢复保留 Git 历史，`merge` 按 `content_hash` 逐概念合并且默认归档赢。CLI、HTTP 与控制台共享同一用例，`serve` 可定时备份并按份数保留。
- 🪶 **零依赖控制台** —— `web/` 是原生 ES module，单色、13 语言、无运行时框架、无 CDN 资源。

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 🗺 架构

`arch_cn.png` 总览分层与信任边界：入口层、handler/auth 关卡、MCP 协议内核、service 用例、规则优先路由与受批准计算，底层是 OKF + Git 与 PostgreSQL。箭头遵循单向依赖规则；只有 `auth` / `safepath` / `netsafe` / `webui` 是仅依赖标准库的叶子包。英文版：[`arch.png`](./arch.png)。

<p align="center">
  <img src="./arch_cn.png" alt="agentmem 架构图" width="1100" />
</p>

`dataflow_cn.png` 追踪五条端到端路径 —— 写入、读取、图、计算与迁移 —— 并标出每条路径与 Git、PostgreSQL、可重建 RAG 投影的交点，以及失败关闭点：投影失败不回滚正文，计算失败不返回 `display_value`。英文版：[`dataflow.png`](./dataflow.png)。

<p align="center">
  <img src="./dataflow_cn.png" alt="agentmem 数据流图" width="1100" />
</p>

完整说明见 [docs/architecture.md](./docs/architecture.md)。

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 📸 快照

服务状态屏 —— 实时展示健康检查结果与最近路由决策：

![agentmem 控制台 —— 服务状态](screenshots/zh/01_状态.png)

<details>
<summary><kbd>全部 4 个界面 · English / 简体中文</kbd></summary>

| # | 屏幕 | English | 简体中文 |
| --- | --- | --- | --- |
| 01 | 状态 | [PNG](screenshots/en/01_Status.png) | [PNG](screenshots/zh/01_状态.png) |
| 02 | API 文档 | [PNG](screenshots/en/02_API_docs.png) | [PNG](screenshots/zh/02_API_文档.png) |
| 03 | 知识图谱 | [PNG](screenshots/en/03_Knowledge_graph.png) | [PNG](screenshots/zh/03_知识图谱.png) |
| 04 | 备份 | [PNG](screenshots/en/04_Backup.png) | [PNG](screenshots/zh/04_备份.png) |

</details>

截图来自运行中的实例，视口宽度 1440 px；状态与 API 文档为视口截图，图谱与备份为全页截图。标签页中未保存 Bearer 令牌时，图谱与备份会显示需要访问令牌的提示。

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 💾 存储职责

| 存储 | 内容 | 地位 |
|---|---|---|
| Git 中的 OKF bundle | 知识正文（Markdown + YAML frontmatter）、`index.md`、`log.md`、受批准的 `.sql` 计算体 | 正文唯一权威 |
| PostgreSQL（GORM） | 概念元数据、投影状态、`content_hash` 索引、embedding 指纹、路由决策、计算 verdict、迁移游标、ACL | 结构化状态权威 |
| RAG 适配器 | 可重建的投影 | 从不作为权威 |

两者通过 `content_hash` + `commit_sha` 关联；库内不复制正文，因此不存在双正文一致性问题。结论冲突时 **OKF 优先**，且显式标注、绝不隐藏。详见 [docs/storage.md](./docs/storage.md)。

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 🚀 快速开始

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

未设置 `AGENTMEM_PG_DSN` 时，服务使用**文件持久化**的 `MetaStore` fake（快照位于 `data/meta.fake.json`，使多个 CLI 进程共享状态）、内存向量库与确定性 System One stub，不需要网络、Postgres 或 API 密钥。该快照仅为离线 fallback，生产路径完全走 PostgreSQL。此路径也不需要 `.env`：文件缺失时 `config.Load` 回退 `Default()`。

`testdata/bundle/` 下的示例 bundle 含一个可直接运行的 Attested Computation；使用 `compute` 前请先将其复制到 `git.root`。

> `make validate` 校验的是 `.env.example`，不是 `.env`。要校验真实配置，请用 `go run ./cmd/agentmem validate --env .env`。

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 🧰 命令行

| 命令 | 主要参数 | 用途 |
|---|---|---|
| `serve` | `--addr` | 启动 HTTP API |
| `put` | `--id` `--type` `--title` `--description` `--body` `--visibility` `--owner` `--subject` | 写入知识概念 |
| `query` | `--q` `--subject` `--top-k`（5） | 路由并执行查询 |
| `migrate` | `--direction` `--target` `--job` `--dry-run` `--limit` | 对账权威正文与 RAG 投影 |
| `decisions` | `--id` `--limit`（20） | 查看路由决策审计 |
| `concepts` | — | 列出权威概念 ID |
| `compute` | `--id` `--subject` `--param name=value`（可重复） | 执行 Attested Computation |
| `computations` | `--id` `--limit`（20） | 查看 Attested Computation verdict 审计 |
| `validate` | — | 校验配置 |
| `eval` | `--dataset` `--k`（5） | 在 JSONL 数据集上跑排序评测 |
| `backup` | `--out DIR` `--keep N` | 生成一份归档并按份数裁剪旧归档 |
| `backups` | `--dir DIR` | 查看调度状态与归档列表（JSON） |
| `restore` | `--in NAME\|PATH` `--mode auto\|exact\|merge` `--conflict archive\|skip\|fail` `--dry-run` `--force` | 恢复 bundle 与元数据 |
| `verify-backup` | `--in FILE` | 离线校验归档（不读配置、不连库） |
| `mcp` | `--token` `--token-env` `--subject` `--scopes` | 以 stdio 提供 MCP（逐行 JSON-RPC） |

`serve`、`put`、`query`、`migrate`、`decisions`、`concepts`、`compute`、`computations`、`validate`、`backup`、`backups`、`restore`、`mcp` 均支持 `--env`；`AGENTMEM_ENV_FILE` 指定默认 env 文件。`eval` 与 `verify-backup` 不读配置。

`agentmem mcp` 启动前必须有身份：优先 `--token`（或 `--token-env NAME`，默认读 `AGENTMEM_MCP_TOKEN`）换取与 Bearer 完全相同的 `Principal`；`AGENTMEM_AUTH_ENABLED=false` 时可用 `--subject` + `--scopes` 声明。两者都没有则拒绝启动，`stdout` 只写协议帧。

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 🔧 配置

复制 `.env.example` 为 `.env` 并按需调整。`config.Load` 读取该文件（默认 `.env`，可由 `--env` 或 `AGENTMEM_ENV_FILE` 覆盖），再把进程环境变量叠加其上；文件缺失时回退 `Default()`。`AGENTMEM_*` 采用封闭白名单：未知键、非法值与未实现能力一律报错（相当于 `.env` 版 `KnownFields(true)`）。`POSTGRES_*` 等非 `AGENTMEM_*` 键留给 Docker Compose。密钥只存在于被 git 忽略的 `.env`，不写入版本化文件或日志。

| 变量 | 默认值 | 作用 |
|---|---|---|
| `AGENTMEM_ENV_FILE` | `.env` | env 文件路径 |
| `AGENTMEM_ADDR` | `127.0.0.1:8080` | HTTP 监听地址 |
| `AGENTMEM_MODE` | `dev` | `dev` 或 `production`（production 必须有 DSN） |
| `AGENTMEM_CONSOLE_ENABLED` | `true` | 是否在同一端口的 `GET /` 与 `/assets/*` 托管内嵌控制台；设为 `false` 后这些路径返回 JSON `404`，即纯 API 部署（鉴权开启时未带令牌仍先得到 `401`） |
| `AGENTMEM_GIT_ROOT` | `./data/bundle` | OKF bundle 根目录 |
| `AGENTMEM_GIT_AUTHOR_NAME` | `agentmem` | Git 提交作者名 |
| `AGENTMEM_GIT_AUTHOR_EMAIL` | `agentmem@localhost` | Git 提交作者邮箱 |
| `AGENTMEM_PG_DSN` | 空 | PostgreSQL DSN；留空走离线 fake |
| `AGENTMEM_VECTOR_DSN` | 空 | pgvector DSN；留空复用 `AGENTMEM_PG_DSN` |
| `AGENTMEM_PG_MAX_OPEN_CONNS` | `25` | 最大打开连接数 |
| `AGENTMEM_PG_MAX_IDLE_CONNS` | `10` | 最大空闲连接数 |
| `AGENTMEM_PG_CONN_MAX_LIFETIME` | `30m` | 连接生命周期 |
| `AGENTMEM_PG_LOG_LEVEL` | `warn` | GORM 日志级别 |
| `AGENTMEM_CONFLICT_POLICY` | `okf_wins` | 冲突策略，固定为 `okf_wins` |
| `AGENTMEM_SYSTEMONE_ENDPOINT` | 空 | AFM-D System One 服务地址 |
| `AGENTMEM_SYSTEMONE_TIMEOUT_MS` | `5000` | System One 超时 |
| `AGENTMEM_SYSTEMONE_CACHE_CAPACITY` | `256` | 决策缓存容量 |
| `AGENTMEM_SYSTEMONE_MAX_CHOICES` | `255` | 候选数量上限 |
| `AGENTMEM_SYSTEMONE_MIN_CONFIDENCE` | `0.5` | 低分保护阈值 |
| `AGENTMEM_SYSTEMONE_FALLBACK` | `okf` | 低分时可用的回落目标 |
| `AGENTMEM_COMPUTE_TIMEOUT_MS` | `5000` | 计算超时（`0` 选默认值） |
| `AGENTMEM_COMPUTE_MAX_ROWS` | `100` | 最大结果行数（`0` 选默认值） |
| `AGENTMEM_ADAPTERS` | `okf` + `memory` | 适配器条目的 JSON 数组 |
| `AGENTMEM_ACL_DEFAULT_VISIBILITY` | `private` | `private` / `team` / `public` |
| `AGENTMEM_ACL_DEFAULT_OWNER` | `system` | 默认 owner（关闭鉴权时也是本地主体） |
| `AGENTMEM_AUTH_ENABLED` | `false` | 除 `GET /healthz` 外所有路由要求 Bearer 令牌 |
| `AGENTMEM_AUTH_TOKENS` | 空 | `{token_sha256, subject, scopes}` 的 JSON 数组，只存摘要 |
| `AGENTMEM_ALLOWED_ORIGINS` | 空 | 允许写入的跨源控制台来源（逗号分隔） |
| `AGENTMEM_EGRESS_ALLOWED_HOSTS` | 空 | 出向主机白名单（`api.example.com`、`*.example.com`） |
| `AGENTMEM_RATE_RPS` / `AGENTMEM_RATE_BURST` | `20` / `40` | 每客户端令牌桶 |
| `AGENTMEM_TEST_PG_DSN` | 未设置 | 可选的真实 PostgreSQL 集成测试目标；服务本身不读取 |

失败关闭是无条件的：不存在关闭「超时/错误回落到主干」的开关。只要配置了出向 HTTP 端点（System One，或任何非 `cli` 适配器），`AGENTMEM_EGRESS_ALLOWED_HOSTS` 在**任何模式下**都必须设置，而不是只在 production 下；该检查在 `config.Load` 阶段执行，因此进程启动前 `validate` 就会拦住。

`AGENTMEM_COMPUTE_TIMEOUT_MS` / `AGENTMEM_COMPUTE_MAX_ROWS` 限定执行边界；`0` 使用内置默认值（5000 ms / 100 行）。`AGENTMEM_ADAPTERS` 接受 JSON 数组，例如 `[{"name":"okf","kind":"okf","enabled":true}]`；仅 `"enabled":true` 的条目会被装配。`health:read` 是被接受的权限名，但当前没有路由需要它。

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 🛳 部署

支持两条路径：直接运行二进制并连 DSN，或用 Docker Compose 拉起整套栈。

### `A` 源码运行

先编辑 `.env`：设置 `AGENTMEM_MODE=production`、`AGENTMEM_PG_DSN` 与 `POSTGRES_PASSWORD`。

```bash
cp .env.example .env
go run ./cmd/agentmem serve --env .env
go run ./cmd/agentmem validate --env .env
```

`internal/meta/migrations/001_init.sql` 创建元数据表；`002_pgvector.sql` 为尽力而为，仅在 `vector` 扩展可用时生效；`003_computations.sql` 增加 Attested Computation 审计表。迁移版本记录在 `schema_migrations`，通过事务与 advisory lock 应用；`AutoMigrate` 不作为 schema 来源。

### `B` Docker Compose

仓库附带 `docker-compose.yml`（PostgreSQL + agentmem）与多阶段 `Dockerfile`：Go 后端在 `golang:1.27.3-alpine` 下构建，静态 web 控制台在 `oven/bun:alpine` 下用 Bun 打包，二者合并进以非特权用户 `agentmem` 运行的极简 `alpine:3.21` 镜像。发布 GitHub Release 时用同一份 Dockerfile 构建镜像，并以 release tag 与 `latest` 推送到 DockerHub（`ariacompute/agentmem-server`）、Quay.io（`quay.io/ariacompute/agentmem-server`）与 GHCR（`ghcr.io/ariacompute/agentmem-server`）。

1. 基于模板生成 `.env`：

   ```bash
   cp .env.example .env
   ```

   Compose 会两次消费 `.env`：既用于 `${POSTGRES_DB}` 式插值，也作为 app 的 `env_file`，因此凭据不会提交进版本库。

2. 至少设置以下项以启动可用栈：

   ```dotenv
   POSTGRES_PASSWORD=<strong password>
   AGENTMEM_MODE=production
   AGENTMEM_PG_DSN=postgres://agentmem:<POSTGRES_PASSWORD>@postgres:5432/agentmem?sslmode=require
   AGENTMEM_AUTH_ENABLED=true
   AGENTMEM_AUTH_TOKENS='[{"token_sha256":"<64 hex>","subject":"console","scopes":["knowledge:read","knowledge:write","audit:read"]}]'
   ```

   `audit:read` 是 `GET /v1/decisions` 所需权限；缺少它时，控制台的“最近路由决策”卡片会提示需要 Bearer 令牌。`.env` 只保存令牌的 SHA-256 摘要；随后在 API 文档工作台中粘贴对应的明文令牌，状态页才能完成鉴权。

3. 构建并启动：

   ```bash
   docker compose up -d --build
   ```

   `postgres` 服务使用 `pgvector/pgvector:pg16`，仅绑定回环地址（`127.0.0.1:5432`）并带 `pg_isready` 健康检查；`agentmem` 服务等待其健康后再以 `serve` 启动。容器内监听 `0.0.0.0:8080`，对外仅发布到 `127.0.0.1:8080`。在跨主机暴露前，请在其前方放置一个终结 TLS 的反向代理（如 Nginx、Caddy）。

4. 验证：

   ```bash
   docker compose ps
   curl -i http://127.0.0.1:8080/healthz
   curl -i -H "Authorization: Bearer <raw token>" 'http://127.0.0.1:8080/v1/decisions?limit=20'
   go run ./cmd/agentmem validate --env .env
   ```

数据与 OKF bundle 存于命名卷（`pgdata`、`agentmem_data`）；容器内 `AGENTMEM_GIT_ROOT` 为 `/app/data/bundle`。如需初始化 bundle，可将 `testdata/bundle/` 复制进该卷（例如通过临时容器或对运行中的服务执行 `docker compose cp`）。

镜像内不含静态目录：控制台已编入二进制，`http://127.0.0.1:8080/` 即控制台页面，同一监听端口继续提供文档中的 28 条 API 路径。前置反向代理仍建议保留用于 TLS，但不再需要配置 document root。

**信任库刷新。** 2026-10 eMudhra/emSign 中间 CA 私钥泄露后，请重新拉取 `pgvector/pgvector:pg16` 并重建 agentmem 镜像以刷新随附信任库；可用 `make check-trust-store` 离线核验。

### `C` 生产环境部署

将生产配置写入 `.env`（已 gitignore）；真实密钥不要写进 `.env.example`。进程环境变量优先级高于 `.env`，因此部署时也可以直接注入 DSN 或令牌而不改文件。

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

`AGENTMEM_MODE=production` 在启动时失败关闭：`AGENTMEM_AUTH_ENABLED=true` 与至少一枚令牌为必填项，主 DSN 和向量 DSN 都不得包含 `sslmode=disable`；只要配置了非空出向 HTTP 端点（System One、非 `cli` 适配器或 `http` 计算 sidecar），就必须填写 `AGENTMEM_EGRESS_ALLOWED_HOSTS`。`.env` 只保存令牌的 SHA-256 摘要，用 `printf %s '<raw token>' | sha256sum` 生成，明文令牌只留在客户端。上面的 scopes 是控制台/MCP 的完整集合，可按实际暴露的路由缩减；`audit:read` 是 `GET /v1/decisions` 所需权限，图写入、受批准计算和迁移还分别需要 `graph:write`、`compute:run` 与 `migrate:run`。

`AGENTMEM_PG_DSN` 使用 `sslmode=prefer`：先尝试 TLS，服务端不支持时回落到明文。这与仓库使用的 `pgvector/pgvector:pg16` 镜像一致，该镜像默认不启用 PostgreSQL TLS。生产校验仍会拒绝 `sslmode=disable`；若必须强制加密，请先为服务端配置证书，并把 DSN 改为 `sslmode=require`（配合可信 CA 时可用 `verify-full`）。`AGENTMEM_BACKUP_DIR` 必须位于 `AGENTMEM_GIT_ROOT` 之外；归档未加密，请用文件系统权限保护。

```bash
# 1) 基于模板生成 .env，并按上文填入生产值
cp .env.example .env

# 2) 启动前先校验生产配置
go run ./cmd/agentmem validate --env .env

# 3) 构建并启动 PostgreSQL + agentmem
docker compose up -d --build
```

Compose 把 `GOPROXY=${GOPROXY:-https://goproxy.cn,direct}` 传入 backend 构建，因为 WSL2/国内网络常无法访问 `proxy.golang.org`。有直连能力的机器可用 `GOPROXY=https://proxy.golang.org,direct docker compose up -d --build` 改回官方代理。

Compose 仍只把 PostgreSQL 发布到 `127.0.0.1:5432`、服务发布到 `127.0.0.1:8080`；跨主机暴露前请在两者前方放置终结 TLS 的反向代理。数据、OKF bundle 与备份归档都位于命名卷中，`docker compose down` 不会删除它们（只有确实需要时才加 `-v`）。

验证：

```bash
curl -fsS http://127.0.0.1:8080/healthz
curl -fsS -H "Authorization: Bearer <raw token>" 'http://127.0.0.1:8080/v1/decisions?limit=20'
docker compose ps
go run ./cmd/agentmem validate --env .env
```

日志：`docker compose logs -f agentmem`。停止：`docker compose down`（加 `-v` 同时删除卷）。

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 🔌 HTTP API

| 方法 | 路径 | 权限 | 用途 |
|---|---|---|---|
| GET | `/healthz` | 公开 | 各适配器、插件与存储的健康状态 |
| POST | `/v1/knowledge` | `knowledge:write` | 路由写入（`concept_id`、`document`） |
| GET | `/v1/knowledge?id=` | `knowledge:read` | 带 ACL 的权威读取 |
| POST | `/v1/query` | `knowledge:read` | 路由查询与双路合并 |
| POST | `/v1/migrate` | `migrate:run` | 增量对账（dry-run / 断点续跑） |
| GET | `/v1/decisions` | `audit:read` | 路由决策审计 |
| GET | `/v1/concepts` | `knowledge:read` | 权威概念列表 |
| POST | `/v1/computations` | `compute:run` | 执行并验证受批准计算 |
| GET | `/v1/computations?concept_id=&limit=` | `audit:read` | 计算 verdict 审计 |
| GET | `/v1/graph` | `knowledge:read` | 图规模、按类型计数与陈旧数量 |
| GET | `/v1/graph/node?id=` | `knowledge:read` | 节点详情：血缘、属性、关系与告警 |
| PUT | `/v1/graph/node` | `graph:write` | 新建或更新节点声明 |
| GET | `/v1/graph/neighbors?from=&depth=&direction=` | `knowledge:read` | 有界邻域展开 |
| GET | `/v1/graph/path?from=&to=&max_depth=` | `knowledge:read` | 最短可读路径 |
| GET | `/v1/graph/search?q=&node_types=` | `knowledge:read` | 按关键词检索节点 |
| GET | `/v1/graph/schema` | `knowledge:read` | 合并后的类型化本体 |
| POST | `/v1/graph/answerability` | `knowledge:read` | 覆盖率、结论与缺口 |
| POST | `/v1/graph/retrieve` | `knowledge:read` | 文本与图邻域的 RRF 融合检索 |
| POST | `/v1/graph/index` | `migrate:run` | 从 Git 重建投影 |
| POST | `/v1/graph/edges` | `graph:write` | 追加声明关系 |
| POST | `/mcp` | `knowledge:read` | MCP JSON-RPC 传输（Streamable HTTP） |
| GET | `/mcp` | `knowledge:read` | 为会话打开 MCP 事件流 |
| DELETE | `/mcp` | `knowledge:read` | 关闭 MCP 会话（`204`） |

除 `GET /healthz` 外每条路由都需要上表中的权限，同一矩阵在 [身份认证与访问控制](#-身份认证与访问控制) 处复述。`401` / `403` / `429` 与控制台里的错误码表一致；路径存在但方法不支持返回 `405`。`POST /v1/computations` 验证通过返回 `200`；attestation 失败或 runtime 未实现返回 `422`；契约/参数非法返回 `400`；执行器故障返回 `502`。失败响应一律不携带 `display_value`，错误体也不会回显 SQL、DSN 或驱动信息。

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 🔐 身份认证与访问控制

开启 `AGENTMEM_AUTH_ENABLED=true` 后，除 `GET /healthz` 之外的每条路由都需要 `Authorization: Bearer <token>`。

配置里只存令牌的 SHA-256 摘要：

```bash
printf %s 'your-token' | sha256sum
```

```dotenv
AGENTMEM_AUTH_ENABLED=true
AGENTMEM_AUTH_TOKENS='[{"token_sha256":"<64 hex>","subject":"console","scopes":["knowledge:read","knowledge:write"]}]'
```

| 路由 | 权限 |
|---|---|
| `GET /healthz` | 公开 |
| `GET /v1/knowledge`、`POST /v1/query`、`GET /v1/concepts` | `knowledge:read` |
| `POST /v1/knowledge` | `knowledge:write` |
| `POST /v1/migrate` | `migrate:run` |
| `GET /v1/decisions`、`GET /v1/computations` | `audit:read` |
| `POST /v1/computations` | `compute:run` |
| `GET /v1/graph*`、`POST /v1/graph/answerability`、`POST /v1/graph/retrieve`、`POST /mcp` | `knowledge:read` |
| `PUT /v1/graph/node`、`POST /v1/graph/edges` | `graph:write` |
| `POST /v1/graph/index` | `migrate:run` |

令牌缺失或未知返回 `401`（带 `WWW-Authenticate: Bearer`）；令牌缺少权限返回 `403`；超过 `AGENTMEM_RATE_RPS` 返回 `429`。私有文档仅 owner 可读（`acl` 表显式授权优先），匿名写入一律拒绝，因 ACL 被拒的读取与文档不存在同样返回 `404`，无法探测私有文档是否存在。

令牌是静态的：轮换需修改 `.env` 并重启。`AGENTMEM_MODE=production` 时，缺少鉴权、没有令牌、DSN 含 `sslmode=disable`，或存在出向端点却没有 `AGENTMEM_EGRESS_ALLOWED_HOSTS`，都会拒绝启动。身份只在 Handler 边界确立一次：请求体或查询串里的 subject 一律忽略、从不采信。威胁模型见 [docs/security.md](./docs/security.md)。

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 🧭 智能路由

确定性规则按顺序求值，首个命中即短路：

| 规则 | 触发条件 | 结果 |
|---|---|---|
| `R1` 权威写入 | 写入 + authoritative | 仅主干（置信度 1.0） |
| `R2` 敏感写入 | 写入 + sensitive | 仅主干（0.95） |
| `R3` 定义查询 | 读取 + definition | 仅主干（1.0） |
| `R4` 主干更新 | 写入 + 已存在权威副本 | 主干 + 首个非主干通道（0.9） |
| `R5` 大文档 | 写入 + 正文 ≥ 4096 字节 | 主干 + 所有非主干通道（0.85） |
| `R6` 探索查询 | 读取 + exploratory | 非主干通道，主干兜底（0.8） |
| `R7` 聚合双读 | 读取 + aggregate | 主干 + 非主干通道（0.75） |

仅模糊样本进入 **AFM-D System One** 决策服务。客户端在 `AGENTMEM_SYSTEMONE_ENDPOINT` 后追加 `/v1/systemone` —— 该路径是出向调用，不是本服务的路由。其配置为 5000 ms 超时、256 条决策缓存、`min_confidence` 低分保护、`max_choices` 候选上限，以及失败关闭回落到主干。失败关闭是结构性的：在构造时硬编码，无法通过配置关闭。

路由为**读写双程**：写入决定投影，读取决定查询通道，迁移负责存量知识双向对账。详见 [docs/routing.md](./docs/routing.md)。

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 🧩 引擎插件

`internal/adapter` 定义 `Adapter` 端口。内置实现覆盖权威正文与本地投影；四个 Python 生态引擎是 `internal/plugins/<engine>/` 下的一等 Go 插件包。

| 引擎 | kind | 线协议 | 能力标签 |
|---|---|---|---|
| OKF（内置） | `okf` | 进程内 | 权威查找，仅查询 |
| Memory（内置） | `memory` | 进程内 | vector / semantic |
| pgvector（内置） | `pgvector` | 参数化 SQL | vector / semantic |
| LlamaIndex | `llamaindex` | HTTP | vector / semantic |
| PageIndex | `pageindex` | HTTP | semantic / page_level |
| GraphRAG | `graphrag` | CLI stdio | graph |
| LightRAG | `lightrag` | HTTP | vector / semantic / graph |

每个插件持有严格校验的 `plugin.yaml`，以声明式 `sdk_boundary` 描述 sidecar、`agentmem-bridge/v1` 线协议、端点、能力映射与凭据引用，并实现 `Adapter` + `Lifecycle`、健康检查与版本化协议指纹。真实 SDK 连接位于该边界之后（由 sidecar 实现线协议），而不是写在代码注释里。刻意不使用 Go `.so` 动态插件，注册表为显式配置驱动；`endpoint` 留空即选择确定性离线 mock，`make check-boundaries` 保持边界为声明式。泛型 `http` 与 `cli` kind 仍可用于自定义引擎。详见 [docs/plugins.md](./docs/plugins.md) 与 [docs/adapters.md](./docs/adapters.md)。

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 🧮 受批准计算

`POST /v1/computations` 与 `agentmem compute` 从 OKF+Git 加载受批准计算，只绑定声明参数值，经 `postgres` runtime 执行；只有确定性 Go attester 校验 provenance 与展示值 fidelity 通过后才返回数值。`bigquery` / `dbt` / `python` / `looker` 通过 `AGENTMEM_COMPUTE_SIDECARS` 声明的出向 sidecar 执行（`http` 端点或 `cli` 裸命令）；未配置 sidecar 时保持 fail-closed 并返回 `Unsupported`。sidecar 回执必须回传所执行正文的 SHA-256，job id、result 与 display value 始终由 Go 侧重算；协议见 [docs/compute-sidecar.md](docs/compute-sidecar.md)，可运行的参考实现（含离线模式）在 [examples/compute-sidecars](./examples/compute-sidecars)。成功、拒绝与错误都写入 `computation_runs` 审计（离线为 `data/meta.fake.json`）。

```bash
go run ./cmd/agentmem compute --id computations/revenue-postgres --param year=2026
go run ./cmd/agentmem computations --limit 10
```

`testdata/bundle/computations/revenue-postgres.md` 是可运行示例；详见 [docs/computations.md](./docs/computations.md)。

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 📊 评测

```bash
go run ./cmd/agentmem eval --dataset testdata/eval.jsonl --k 5
```

输出 Recall@k、Precision@k、nDCG@k、MRR、MAP、HitRate@k，全部为纯函数、无 LLM 裁判。两套口径（覆盖率 Recall 与二值 HitRate）的区别见 [docs/architecture.md](./docs/architecture.md)。

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 🌐 Web 控制台

`web/` 是零运行时依赖的原生 ES module 控制台，包含四个视图：**状态**（健康状态 + 最近路由决策）、**API 文档**（全部 28 个 HTTP method + path 组合、请求/响应样例、通用约定与错误码）、**图谱**（索引新鲜度、节点检索、血缘、邻域探索与可回答性）与 **备份**（调度状态、归档表与下载、立即备份、上传、带二次确认的恢复表单与报告）。

- **由二进制托管**：Vite 把 `web/` 直接打包输出到 `internal/webui/dist`，`//go:embed` 把该目录编进 `agentmem`，`serve` 用 `GET /` 返回页面、`/assets/*` 返回带哈希的产物。不再需要反向代理的 document root 或第二个进程，也不依赖运行时 JS。
- **构建标记**：页脚在标语左侧显示来自 `GET /healthz` 的 `<tag>[@<7-char commit>]`；`version` 公开，但精确 `commit` 属于构建指纹——开启鉴权时只有带 Bearer 令牌的健康探针能拿到，因此匿名访问控制台只显示 tag（无认证的开发/离线部署仍保留完整标记）。控制台状态加载器会把已保存的令牌一并发给 `/healthz` 与 `/v1/decisions`，所以带令牌时页脚显示完整标记。发布归档与容器镜像写入精确发布 tag，`make build` 只在 HEAD 正好是 tag 时写入，否则构建为 `dev`。`dev`/`unknown` 是哨兵值，未打戳构建不渲染该行。
- **可关闭**：`AGENTMEM_CONSOLE_ENABLED=false` 在配置层关掉控制台，`GET /` 与 `/assets/*` 在通过鉴权后返回 JSON `404`（鉴权开启时未带令牌仍先得到 `401`），28 条 API 路由、权限矩阵、限流与 `GET /healthz` 均不变。服务只需要 API 面时使用它。
- **文档页可直接试调用**：展开任意端点即出现内联工作区——可编辑查询参数与 JSON 请求体，一键发出真实的同源请求，随后展示状态码、耗时、响应头子集与美化后的响应体。写操作（`POST /v1/knowledge`、`POST /v1/migrate`、`POST /v1/computations`、`PUT /v1/graph/node`、`POST /v1/graph/index`、`POST /v1/graph/edges`）必须先显式确认。
- **图谱视图**：`?view=graph` 打开图谱视图——索引新鲜度徽标（`fresh` / `stale` / `rebuilding`）、按关键词与节点类型过滤的结果列表、粘性详情面板（来源与血缘、属性、受批准计算摘要、出边/入边表格）、深度与方向有界的邻域探索，以及用原生 `<progress>` 表达覆盖率并并列缺口清单的可回答性面板。表格是查询容器：窄于 560px 时逐格注入列名并堆叠，滚动时表头始终粘住。
- **备份视图**：`?view=backup` 展示调度状态与最近一次结果、带下载动作的归档表、立即备份、上传既有归档，以及带显式确认的恢复表单（模式、冲突策略、dry-run）并渲染报告计数与前 100 条动作。下载走 `fetch → Blob`，令牌不进 URL。
- **凭据只留在当前标签页**：Bearer 令牌仅存于 `sessionStorage`，只作为 `Authorization` 头发送，绝不进入 URL、草稿或日志；关闭标签页即失效。
- 13 种语言，与 agenthub 一致：`en`、`zh`、`zh-TW`、`es`、`fr`、`de`、`it`、`ru`、`ja`、`ko`、`pt`、`ar`、`hi`。优先级为 `?lang=` > 本地存储 > 浏览器语言 > 英文；缺失键回退英文，阿拉伯语自动切换 RTL。状态页「最近决策需要 Bearer 令牌」等提示均走 `t()` 本地化键，非中文语言不会回退到中文原文。
- **PC 与移动端同一套自适应布局**：窄屏（≤650px）顶栏折为两行——品牌与刷新/语言/主题按钮在上，四个视图 tab 在下并均分整行；tab 与图标按钮保持 44px 触控命中区，粗指针设备（平板/触屏笔记本）同样放大命中区而 PC 细指针维持紧凑尺寸。`viewport-fit=cover` 配合安全区内边距适配刘海屏；页面高度与表格限高使用 `dvh` 回退，窄屏表格按卡片堆叠后随页面自然滚动，不再出现嵌套滚动条（该重置置于基线 `.table-wrap` 规则之后，由源序胜出）。两行断点覆盖此前 621–650px 的横向溢出空档。整页重渲染会按 `data-focus-key` 把键盘焦点还给同一控件。
- light / dark 双主题共用一套纯黑白灰灰阶。主题在首屏绘制前解析，未选择时跟随系统，仅显式切换才写入 `agentmem.theme`。
- `?view=docs` 可直接打开 API 文档视图，`?view=graph` 直接打开图谱视图，`?view=backup` 直接打开备份视图。
- 方法、路径、字段名与 JSON 样例在所有语言下逐字呈现，仅说明文字翻译；端点数据与 `internal/handlers/http.go` 保持一致。
- 控制台页面与 `GET /healthz` 一样公开，但页面内发起的 API 调用仍需令牌。其 CSP 响应头由服务端在启动时基于内嵌页面现算（`script-src 'self'` 加内联主题脚本的 SHA-256），因此摘要不会漂移；JSON 响应仍保持 `default-src 'none'`。`web/index.html` 里的 meta 保留为纯静态托管时的兜底，`web/tests/security.test.mjs` 继续校验它。
- 控制台源码只经 DOM 节点渲染：`web/tests/security.test.mjs` 先剥离注释、字符串/模板文本与正则字面量，再扫描 `web/src/**` 中的 `innerHTML` / `outerHTML` / `insertAdjacentHTML` / `document.write` / `writeln` sink（含引号与模板字面量两种形式的计算属性键，如 `` node['innerHTML'] `` / `` node[`innerHTML`] ``，以及裸调用）并逐条报告行号；注释、字符串或纯模板文本中提及不会误报。
- Web 渲染质量使用 [impeccable][impeccable-link] 检查，单色不变式保持不变；`.notice` 的侧边强调边框作为已知「AI 痕迹」被刻意避免。v13 的元素级清理（功能文字 ≥11px、失败详情 ≥12px、docs 正文 `66ch`、无边框滚动容器、h1→h2→h3 大纲）以 CSS/DOM 断言固定在 `web/tests/style.test.mjs`，该断言解析完整级联（含嵌套 `@media` / `@container` 的全部匹配规则，按 `!important`、特指度与源序排序），后置覆盖规则无法绕过；字号下限把 `font` 简写展开为 `font-size` 长属性，后置 `font: 9px/…` 无法绕过；渲染值断言一律走级联解析而非文本正则（正则仅用于「媒体块存在」这类结构事实），窄屏断点钉在 ≥650px。

```bash
# 源码级检查（无需浏览器）
make web-audit

# 运行态元素级检查：先起后端，再起前端，最后扫描
go run ./cmd/agentmem serve  # 仓库根目录，监听 :8080
cd web && bun run dev        # Vite 开发服务器 :5173
bun run audit:live           # 等价：bun x impeccable detect http://localhost:5173

# 保存报告（重定向输出；检测结论默认打印到终端）
bun x impeccable detect http://localhost:5173 --json > impeccable-report.json
bun x impeccable detect http://localhost:5173 > impeccable-report.txt
bun x impeccable detect http://localhost:5173 --quiet
```

修改控制台后需要重建内嵌产物：`cd web && bun install --frozen-lockfile && bun run build`（或 `make web`）会重写 `internal/webui/dist`；该目录已入库，因此 `go build` 与 `go test ./...` 无需 Bun、全程离线。`make web-verify` 会重建并在产物过期时失败。不需要运行时框架，且 Go 二进制不依赖 Bun 或任何 JS 运行时。前端校验使用 Bun 内置测试运行器，离线执行且无新增依赖：`cd web && bun test`；`web/bunfig.toml` 把这次运行变成门禁，`web/src/**` 的行或函数覆盖率低于 100% 即失败。

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 🤖 MCP server

同一个二进制同时是 MCP server，两条传输共用一份协议内核（`internal/mcp`）与同一条授权路径：

| 传输 | 入口 | 身份 |
|---|---|---|
| Streamable HTTP | `POST` / `GET` / `DELETE /mcp` | 现有 `Authorization: Bearer` 中间件 |
| stdio | `agentmem mcp` | `--token` / `--token-env`，或鉴权关闭时的 `--subject` + `--scopes` |

- 协议版本：`2025-06-18`（默认）、`2025-03-26`，以及无状态的 `2024-11-05` 回退。`initialize` 回显请求的版本，每条结果同时给 `structuredContent` 与 `content[0].text` 的 JSON 字符串。
- 会话：`initialize` 下发 `Mcp-Session-Id`；声明有状态版本却没有合法会话时返回 `404` + `-32004`；`GET /mcp` 为该会话推事件流，`DELETE /mcp` 以 `204` 关闭。
- 只读工具（常驻，全部走同一 ACL）：`search_terms`、`get_node`、`neighbors`、`path`、`check_answerable`、`graph_schema`、`graph_stats`、`graph_retrieve`、`query`、`list_concepts`、`read_knowledge`、`list_decisions`、`list_computations`。
- 写工具（`put_knowledge`、`put_graph_node`、`append_graph_edge`、`run_computation`、`rebuild_graph_index`）仅在 `AGENTMEM_MCP_WRITE=true` 时登记，且每次调用都先按自身 scope（`knowledge:write` / `graph:write` / `compute:run` / `migrate:run`）校验再进入 `service`；关闭时与未知工具不可区分（`-32602`）。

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

完整协议、错误码与客户端配置见 [`docs/mcp.md`](./docs/mcp.md)。

### 本地测试 MCP

stdio —— 在 stdin 上每行写一个 JSON-RPC 请求，`stdout` 只输出协议帧。每个 `mcp` 进程启动前都必须确定身份：`AGENTMEM_AUTH_ENABLED=true` 时必须提供 bearer 令牌，且其 SHA-256 摘要已登记在 `AGENTMEM_AUTH_TOKENS` 中；`--subject` + `--scopes` 仅在鉴权关闭时才允许作为回退。令牌摘要的配置见 [`docs/security.md`](./docs/security.md)。

下面两个例子都用 `--env .env.example`（dev 模式、无 Postgres），因此可完全离线运行；去掉该参数即使用你自己的 `.env`。

鉴权开启时，先为令牌登记摘要，再在启动时传入令牌：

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

`AGENTMEM_MCP_TOKEN` 只从进程环境变量读取（绝不会写入 `.env`）；`--token-env NAME` 可改读其他变量名，`--token <value>` 则直接传入。鉴权开启却缺令牌会直接拒绝启动（`exit 1`），且 `stdout` 不输出任何内容。若你的 `.env` 已经登记了摘要，只需设置 `AGENTMEM_MCP_TOKEN`，无需再注入 `AGENTMEM_AUTH_*` 变量。

若只想免令牌做本地测试，保持鉴权关闭并声明主体即可：

```bash
printf '%s\n' \
  '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}' \
  '{"jsonrpc":"2.0","id":2,"method":"tools/list"}' \
  | go run ./cmd/agentmem mcp --env .env.example --subject alice --scopes knowledge:read
```

Streamable HTTP —— 在一个终端运行 `go run ./cmd/agentmem serve`，再从另一个终端发请求。`curl -N` 事件流会一直阻塞，直到你中断它或关闭会话，因此该行请放到单独的终端执行：

```bash
# 1. initialize：从响应头复制 Mcp-Session-Id
curl -i -sS http://127.0.0.1:8080/mcp \
  -H 'Content-Type: application/json' \
  -H 'Authorization: Bearer <token>' \
  -d '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}'

# 2. 带上会话与协商版本调用只读工具
curl -sS http://127.0.0.1:8080/mcp \
  -H 'Content-Type: application/json' \
  -H 'Mcp-Session-Id: <session-id>' \
  -H 'MCP-Protocol-Version: 2025-06-18' \
  -H 'Authorization: Bearer <token>' \
  -d '{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"search_terms","arguments":{"query":"churn","limit":5}}}'

# 3. 在另一个终端打开事件流，随后关闭会话
curl -N -sS -H 'Mcp-Session-Id: <session-id>' -H 'Authorization: Bearer <token>' http://127.0.0.1:8080/mcp
curl -i -sS -X DELETE -H 'Mcp-Session-Id: <session-id>' -H 'Authorization: Bearer <token>' http://127.0.0.1:8080/mcp
```

开启 `AGENTMEM_AUTH_ENABLED=true` 后，每次调用 `/mcp` 都必须带 `Authorization: Bearer <token>`（鉴权关闭时省略该头）；写工具还需要 `AGENTMEM_MCP_WRITE=true` 及对应 scope（`put_knowledge` 需要 `knowledge:write`）。离线验收套件已端到端覆盖这些路径（`C43`–`C46`、`H51`–`H82`、`S22`–`S25`）：

```bash
make e2e E2E_ARGS='--filter ^H'  # HTTP 组，包含 MCP 会话、工具、错误与容量用例
```

`--filter` 只缩小报告范围，请求仍按原顺序执行，以免会话状态被打乱。用例矩阵见 [docs/e2e.md](./docs/e2e.md)。

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 🔏 信任库安全

2026-10 的 eMudhra（emSign）中间 CA 私钥泄露事件由两层兜底：Go 1.27.3 内置 `crypto/x509` 屏蔽列表，运行时镜像在构建时刷新 Alpine 的 `ca-certificates`。`make check-trust-store` 离线扫描系统或镜像 CA bundle 中已知根/中间证书的 SHA-256 指纹（退出码 `0` 干净、`1` 命中、`2` 无法读取）：

```bash
make check-trust-store
docker run --rm --entrypoint cat <image> /etc/ssl/certs/ca-certificates.crt > /tmp/image-ca.crt
scripts/check-emudhra.sh /tmp/image-ca.crt
```

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 🧪 测试

agentmem 内置一套用户视角黑盒验收套件：驱动编译后的真实二进制与 HTTP API，不做单元测试、不引用内部包，全程离线。

```bash
make e2e                               # 完整运行（含既有门禁）
make e2e E2E_ARGS='--no-gates'         # 跳过 go vet / go test / go build / make validate /
                                       #   check-boundaries / eval / check-trust-store；
                                       #   仍会验证覆盖率门禁会拒绝 50% 的 profile，
                                       #   且 make cover 仍接在 Makefile 与 CI 上
./scripts/e2e.sh --filter '^H' --keep  # 只报告 HTTP 组；保留临时目录
# 可选：用调用方准备好的 PostgreSQL 库跑同一套 246 条用例。
E2E_PG_DSN='postgres://user:pass@127.0.0.1:5432/agentmem_e2e?sslmode=prefer' make e2e
```

覆盖范围：全部 16 个 CLI 命令与 28 条 HTTP 路由的端到端流程，外加鉴权/scope 权限矩阵、ACL、限流、配置故障关闭、HTTP 与 stdio 两条 MCP 传输（JSON-RPC 错误码、批处理与会话容量）、备份产物与恢复（篡改拒绝、exact 往返、merge + dry-run）、Web 控制台静态检查、`bigquery` / `dbt` / `looker` 三个 runtime 经参考 sidecar 的真实执行、关闭控制台的纯 API 姿态，以及跨进程状态；最后串联 `go vet` / `go test` / `go build` / `make validate` / `make check-boundaries` / `make eval` / `make check-trust-store` 等既有门禁，并包含一条证明覆盖率门禁会拒绝未达标 profile 的用例。

默认全程离线（`GOPROXY=off`、文件版 fake 存储、无 Postgres / 网络 / 凭据）；设置 `E2E_PG_DSN` 或传 `--postgres-dsn` 可用同一套用例改连真实 PostgreSQL：主档位用给定库，restore/merge 档位分别用同服务器上的 `_restore` / `_merge` 库，避免 exact 恢复清掉主库里后续跨进程断言要读的元数据。每次运行前都要重建这三个库，并在主库写入 sanctioned SQL 需要的 `orders` fixture；脚本本身不创建或删除数据库。可选工具 `bun`、`openssl` 缺失时明确记为 `SKIP`，绝不静默通过。完整用例矩阵、退出码与排错方式见 [docs/e2e.md](./docs/e2e.md)。

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 🔨 开发

| 目标 | 作用 |
|---|---|
| `make test` | `go test ./... -count=1` |
| `make vet` | `go vet ./...` |
| `make build` | 生成单一二进制 `bin/agentmem` |
| `make run` | 构建后执行 `serve --env .env` |
| `make validate` | 严格校验 `.env.example` |
| `make eval` | 基于 `testdata/eval.jsonl` 的排序指标 |
| `make check-boundaries` | 检查声明式 SDK 边界并跑插件测试 |
| `make check-trust-store` | 离线扫描 eMudhra/emSign CA 指纹 |
| `make web` | 安装并用 Vite 重建 `internal/webui/dist` |
| `make web-verify` | 重建并在入库的内嵌产物过期时失败 |
| `make web-audit` | 通过 impeccable 做源码级 web 渲染/反模式检查 |
| `make clean` | 清理 `bin/`（`internal/webui/dist` 是入库的构建输入，不会被清理） |
| `make e2e` | 用户视角离线黑盒验收（见[测试](#-测试)） |
| `make cover` | 每包语句覆盖率 100% 门禁（见 [docs/testing.md](./docs/testing.md)） |
| `cd web && bun test` | 控制台套件 + `web/bunfig.toml` 的行/函数 100% 门禁 |

`go test ./...` 无需 Postgres、网络或凭据即可通过。设置 `AGENTMEM_TEST_PG_DSN` 可启用可选的真实 PostgreSQL 集成测试。

`make cover` 是硬门禁：每个包都必须由**本包内**的测试覆盖，只靠其他包的测试顺带跑到仍然算失败。PostgreSQL 存储层用 `sqlmock` 离线覆盖，真实 SQL 语义仍由每日 `postgres-integration` 作业验证。测量口径、排除策略（当前为空）与接缝清单，见 [docs/testing.md](./docs/testing.md)。

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 📚 文档

完整细节文档位于 [`docs/`](./docs)，均以中文撰写：

| 文档 | 覆盖内容 |
|---|---|
| [架构](./docs/architecture.md) | 分层规则、端口与适配器、禁止上向依赖的契约 |
| [HTTP API](./docs/api.md) | 端点契约：28 条方法+路径、权限矩阵、错误模型、请求/响应样例、兼容性与变更规则 |
| [安全](./docs/security.md) | 身份、ACL、出向白名单、错误脱敏、production 失败关闭 |
| [存储](./docs/storage.md) | OKF+Git 正文与 PostgreSQL 元数据的分工、哈希、冲突显式化 |
| [OKF 兼容性](./docs/okf-conformance.md) | 宽松的 OKF v0.2 子集：只有 `type` 必填 |
| [适配器](./docs/adapters.md) | 统一的 `Adapter` 契约与能力标签 |
| [引擎插件](./docs/plugins.md) | 四个引擎作为 Go 包，声明式 `sdk_boundary` |
| [受批准计算](./docs/computations.md) | 契约、参数绑定、attester 链路、verdict 审计 |
| [路由](./docs/routing.md) | 规则优先决策、System One、双程对账 |
| [知识图谱](./docs/graph.md) | frontmatter 声明、类型化本体、投影同步、RRF 与可回答性 |
| [MCP server](./docs/mcp.md) | Streamable HTTP 与 stdio 两条传输、协议版本、会话、工具清单与 scope |
| [备份与恢复](./docs/backup.md) | 归档格式、校验上限、exact 与 merge、定时备份、运行手册 |
| [测试与覆盖率](./docs/testing.md) | 每包 100% 语句门禁、PostgreSQL 替身、接缝清单 |
| [端到端验收](./docs/e2e.md) | 用户视角离线黑盒套件、用例矩阵与排错 |

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 📝 许可证

MIT，详见 [LICENSE](./LICENSE)。

<div align="right">

[![][back-to-top]](#readme-top)

</div>

## 🤝 工程约定

本仓库遵循 Harness Engineering：仓库本身即 Agent 的上下文，治理它的文档与代码一同版本化。

- [`AGENTS.md`](./AGENTS.md) —— Agent 工程上下文入口与目录索引
- [`requirements.md`](./requirements.md) —— 需求规格（功能边界 / 异常 / 验收标准），人审通过后再编码
- [`task.md`](./task.md) —— 实施清单
- [`SECURITY.md`](./SECURITY.md) —— 漏洞报告方式

<div align="right">

[![][back-to-top]](#readme-top)

</div>

---

<div align="center">

Copyright © 2026 [ariacompute][org]. <br/>
This project is [MIT](./LICENSE) licensed.

</div>

<!-- 链接定义 -->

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
[web-console-link]: #-web-控制台

[back-to-top]: https://img.shields.io/badge/-BACK_TO_TOP-151515?style=flat-square
