# agentmem 架构 / 特性 / 部署 ✨

> 本文按当前代码基线重写，描述 `agentmem` **是什么、怎么组织、怎么跑起来**。
> 配置项的完整语义见 `README_cn.md` §「配置」；生产部署以 `README_cn.md`
> `C 生产环境部署`（英文 README 的 `C Production deployment`）为准。

## 🧭 一句话

`agentmem` 是一个 **OKF+Git 正文权威 + PostgreSQL 元数据** 的 Go 知识中枢：
可插拔 RAG 与规则优先智能路由串起读写，MCP 与内嵌 Web 控制台把同一套能力
暴露给程序和人。

## 🏗️ 架构

### 🧱 技术栈

- 🦀 **Go 1.27.3 服务与 CLI**：`serve` 提供 HTTP API、MCP 传输与内嵌控制台；
  `CLI` 覆盖知识写入、查询、迁移、评测、图谱、备份与 MCP stdio 等十六个命令。
- 📚 **OKF v0.2 + go-git**：宽松 frontmatter 兼容，渐进式 `index.md` / `log.md` /
  链接图 / 信任等级；正文版本化只由 Git 负责，冲突按 OKF 优先并显式暴露。
- 🗄️ **PostgreSQL + GORM**：只存元数据——版本化迁移、事务 upsert、ACL、决策审计、
  计算 verdict、迁移游标与 embedding 指纹；库内不存正文、SQL 文本或结果值。
  `002_pgvector.sql` 为尽力而为，扩展不可用时元数据层仍可启动。
- 🧩 **Adapter 端口与插件注册表**：内置 `okf` / `memory` / `pgvector`，
  LlamaIndex / PageIndex / GraphRAG / LightRAG 是独立 Go 插件包，带
  `plugin.yaml` 清单、`sdk_boundary` 声明、生命周期/健康检查与协议指纹，离线可测。
- 🕸️ **声明式图谱投影**：概念既是文档也是节点，`graph` / `graph_schema` 写在
  frontmatter；PostgreSQL 的 `graph_nodes` / `graph_edges` 是可丢弃的邻接索引，
  随时从 Git 重建。
- 🤖 **MCP 协议内核**：`internal/mcp` 一份内核对接 Streamable HTTP 与 stdio
  两条传输；写工具默认隐藏，按 scope 逐个放行。
- 🌐 **零依赖 Web 控制台**：原生 ES module 单页由 Vite 输出到
  `internal/webui/dist`，`//go:embed` 编入二进制，`GET /` 与 `/assets/*`
  和 API 同端口提供；13 语、RTL、黑白灰双主题。
- 🔐 **安全叶子包**：`auth` / `safepath` / `netsafe` / `config` 不依赖上层，
  分别负责身份与权限、路径防逃逸、出向白名单与逐跳重定向复检、闭白名单配置校验。

### 🔄 一轮读写的数据流

1. 📝 **写入**：`POST /v1/knowledge` → 智能路由 → OKF+Git 提交正文 →
   PostgreSQL 记录 `concepts_meta` / `acl` / 指纹 / 游标 → `decisions` 审计。
2. 🔍 **读取**：查询经 ACL 边界后取 Git 权威正文，再按需叠加 RAG 适配器、
   图邻域 RRF 融合与可回答性判定；证据不足只报缺口，不硬答。
3. 🧮 **受批准计算**：参数绑定 → 只读 `postgres` 执行 → sidecar receipt →
   确定性 Go attester → `computation_runs` 审计；失败即拒绝展示数值。
4. 💾 **备份恢复**：`manifest.json` 首成员 + `metadata.json` + 含 `.git` 的
   `bundle.tar`，逐成员校验 `size` 与 SHA-256；`exact` 整目录换入，
   `merge` 经正常写路径逐概念合并。

### 🧩 模块速览

| 模块 | 角色 |
|------|------|
| `internal/okf` / `internal/vcs` | OKF 正文与 Git 权威 |
| `internal/meta` | PostgreSQL/GORM、版本化迁移与备份存储端口 |
| `internal/router` / `internal/eval` | 规则优先路由、System One 兜底、纯函数评测 |
| `internal/compute` / `internal/graph` | 受批准计算与可丢弃图谱投影 |
| `internal/backup` / `internal/mcp` | 归档格式/保留策略与 MCP 协议内核 |
| `internal/service` / `internal/handlers` / `internal/cli` | 用例编排、HTTP 边界与命令行 |
| `internal/webui` / `internal/config` | 内嵌控制台与 `.env` 配置 |
| `internal/auth` / `internal/safepath` / `internal/netsafe` | 身份权限、路径与出向安全 |

## ✨ 核心特性

- 📦 **OKF v0.2 + Git**：宽松兼容、版本化正文、Attested Computation 契约与执行。
- 🗄️ **PostgreSQL + GORM**：仅元数据；版本化迁移、事务 upsert、ACL、决策与计算审计。
- 🧩 **引擎插件**：统一 `Adapter` 端口；四个 Python 引擎作为独立 Go 插件包，
  以 `sdk_boundary` 声明边界，离线可 mock。
- ✅ **Attested Computation**：`postgres` 进程内只读执行，`bigquery` / `dbt` /
  `python` / `looker` 通过 `AGENTMEM_COMPUTE_SIDECARS` 声明的 `cli` / `http`
  sidecar 执行；回执必须回传正文 SHA-256，否则拒绝展示。
- 🕸️ **声明式知识图谱**：类型化节点与边写在 frontmatter；只有已声明关系类型的
  首尾错配是 `422`，未知类型和断链只告警；读侧提供邻域、最短路径、RRF 融合与缺口报告。
- 🧭 **智能路由**：`R1`–`R7` 规则优先，AFM-D System One 兜底，超时/错误一律回落 OKF。
- 🤖 **MCP server**：13 个只读工具常驻；5 个写工具仅在 `AGENTMEM_MCP_WRITE=true`
  时登记并逐个校验 scope，越权写入不产生 Git 提交；缺 scope 返回 `-32003`（`forbidden`），
  ACL/owner 拒绝返回 `-32005`（`write denied`），参数错误返回 `-32602`（`write rejected` / `graph request rejected`）。
- 🌐 **Web 控制台（编入二进制）**：状态页、交互式 API 文档、图谱视图与备份视图；
  页脚显示 `tag@commit` 构建标记，图谱/备份加载失败给出所需 scope 与按序的修复步骤；
  `AGENTMEM_CONSOLE_ENABLED=false` 可在不重编译的前提下切成纯 API 部署。
- 📱 **控制台 PC / 移动端双场景**：一套自适应布局同时服务桌面与手机——窄屏（≤650px）顶栏折为两行（品牌+操作在上，四个 tab 在下均分整行），tab 与图标按钮保持 44px 触控命中区，粗指针设备宽屏同样放大；`viewport-fit=cover` + 安全区适配刘海屏，`dvh` 回退，窄屏卡片表格取消内部限高与滚动消除双层滚动条（重置置于基线 `.table-wrap` 之后由源序胜出），两行断点覆盖 621–650px 消除该区间横向溢出，重渲染按 `data-focus-key` 归还键盘焦点；状态页「最近决策需要 Bearer 令牌」走 `decisionsAuth` 本地化键，13 语均有真实译文，非中文语言不回退中文原文；快照只存机器可读提示描述符、视图每次渲染经 `t()` 解析，切换语言即更新提示、无需重新抓取或刷新；`style.test.mjs` / `copy-fallback.test.mjs` / `views-status.test.mjs` / `status-lang-switch.test.mjs` 固定为 CI 门禁。
- 💾 **数据备份与恢复**：单文件 `.tar.gz`、逐成员校验、防穿越解包、`exact` / `merge`
  两种恢复、`serve` 定时备份与保留策略；发布用硬链接、同名 `409`，
  manifest 按路径/大小/mtime 缓存，读不出时标 `manifest_unreadable`。
- 🧪 **交互式 API 文档**：端点行展开即可试调用；Bearer 令牌只存 `sessionStorage`，
  只走 `Authorization` 头，写端点需显式确认。
- 🎨 **Web 渲染检查（impeccable）**：`make web-audit` 做源码级扫描，
  `bun run audit:live` 做元素级检查；保持单色、对比度与无「AI 痕迹」样式。
  另用 `impeccable detect --cdp` 对四个视图补跑渲染态检查，修复源码级漏报的
  50 个元素级 finding：功能文字提到 11/12px、文档正文限宽 `66ch`、
  表格容器去边框消除卡片嵌套、docs 标题层级改为连续的 h1→h2→h3；
  primary finding 归零，仅余 1 条非阻塞建议，内嵌 `dist` 已重建。元素级断言按完整级联（`@media` / `@container`、`!important`、特指度与源序）解析取值、不用文本正则；字号门禁把 `font` 简写展开为 `font-size`，后置 `font: 9px/…` 无法绕过 11px 下限；DOM sink 扫描识别模板字面量计算键 `` node[`innerHTML`] ``，纯模板文本与数组字面量不误报。
- ⚙️ **`.env` 配置**：唯一 gitignored 配置文件，闭白名单 + 进程环境覆盖；
  Compose 同时用它做插值与 `env_file`。
- 🔐 **安全加固（不兼容变更）**：Bearer 令牌只存 SHA-256 摘要，七权限覆盖 28 条路由；
  私有正文仅 owner 可读，拒绝读取与不存在不可区分；错误体脱敏、出向白名单、
  路径防逃逸、`0600` 原子写、危险 SQL 拦截；production 缺鉴权/令牌或带
  `sslmode=disable` 时拒绝启动。
- 🧪 **离线可测性**：外部依赖全部收敛到可注入接缝；每个包语句覆盖率 100%，
  由 `make cover` 强制，PostgreSQL 层用 `sqlmock` 离线覆盖。
- 🖥️ **用户视角验收**：`make e2e` 编译真实二进制，用 `curl` 与 CLI 子进程跑 246 条
  黑盒检查，覆盖 16 条命令、28 条路由、18 个 MCP 工具与 `-32005` / `-32602` 的拒绝区分；
  默认离线，可用 `E2E_PG_DSN` 改连真实 PostgreSQL。
- ⏱️ **真实 Postgres 持续验证**：`postgres-integration` 每日定时并保留手动派发，
  在临时 pgvector 容器上验证 GORM、迁移、`computation_runs` 与向量 `Scanner/Valuer`。

## 🚀 生产环境部署

> 以下步骤对齐 `README_cn.md` 的 `C 生产环境部署`
> （英文 README 的 `C Production deployment`）；完整变量表见 §「配置」。

### 1. 在 `.env` 中设置生产值

真实密钥只放本地、git-ignored 的 `.env`，不要写进 `.env.example`：

```dotenv
POSTGRES_DB=agentmem
POSTGRES_USER=agentmem
POSTGRES_PASSWORD=<强随机密码>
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
AGENTMEM_AUTH_TOKENS='[{"token_sha256":"<64 位十六进制摘要>","subject":"console","scopes":["knowledge:read","knowledge:write","migrate:run","audit:read","compute:run","graph:write"]}]'
AGENTMEM_ALLOWED_ORIGINS=
AGENTMEM_EGRESS_ALLOWED_HOSTS=
```

- 🔐 `AGENTMEM_MODE=production` 在启动时失败关闭：`AGENTMEM_AUTH_ENABLED=true`
  与至少一枚令牌为必填项，主 DSN 和向量 DSN 都不得包含 `sslmode=disable`；
  只要配置了非空出向 HTTP 端点，就必须填写 `AGENTMEM_EGRESS_ALLOWED_HOSTS`。
- 🗝️ `.env` 只保存令牌的 SHA-256 摘要，用 `printf %s '<明文令牌>' | sha256sum`
  生成；明文令牌只留在客户端。`audit:read` 是 `GET /v1/decisions` 所需权限，
  图写入、受批准计算和迁移还分别需要 `graph:write`、`compute:run` 与 `migrate:run`。
- 🔄 `AGENTMEM_PG_DSN` 使用 `sslmode=prefer`：先尝试 TLS，服务端不支持时回落到明文。
  这与仓库使用的 `pgvector/pgvector:pg16` 镜像一致，该镜像默认不启用 PostgreSQL TLS。
  若必须强制加密，请先为服务端配置证书，再把 DSN 改为 `sslmode=require`
  （配合可信 CA 时可用 `verify-full`）。
- 💾 `AGENTMEM_BACKUP_DIR` 必须位于 `AGENTMEM_GIT_ROOT` 之外；归档未加密，
  请用文件系统权限保护。

### 2. compose 已带的挂载与端口

- 🗄️ PostgreSQL 使用 `pgvector/pgvector:pg16`，仅发布到 `127.0.0.1:5432`，
  数据落在命名卷 `pgdata`，带 `pg_isready` 健康检查。
- 🚀 `agentmem` 服务在容器内监听 `0.0.0.0:8080`，仅发布到 `127.0.0.1:8080`；
  等待 PostgreSQL 健康后再启动，数据落在命名卷 `agentmem_data`。
- 📚 容器内 OKF+Git 根目录为 `/app/data/bundle`；备份目录为 `/app/data/backups`。
- 🔒 跨主机暴露前请在两个端口前方放置终结 TLS 的反向代理（如 Nginx / Caddy）。

### 3. 构建与启动

```bash
# 1) 基于模板生成 .env，并按上文填入生产值
cp .env.example .env

# 2) 启动前先校验生产配置
go run ./cmd/agentmem validate --env .env

# 3) 构建并启动 PostgreSQL + agentmem
docker compose up -d --build
```

### 4. 验证

```bash
curl -fsS http://127.0.0.1:8080/healthz
curl -fsS -H "Authorization: Bearer <明文令牌>" 'http://127.0.0.1:8080/v1/decisions?limit=20'
docker compose ps
go run ./cmd/agentmem validate --env .env
```

日志：`docker compose logs -f agentmem`。停止：`docker compose down`（加 `-v` 同时删除卷）。

### 5. 几个容易踩的点

- 🗝️ 令牌是静态的：轮换需修改 `.env` 并重启服务。
- 🤖 MCP 写工具默认不登记：需要写入时设 `AGENTMEM_MCP_WRITE=true`，并让令牌覆盖
  `knowledge:write` / `graph:write` / `compute:run` / `migrate:run`；共享 private 正文的
  多个客户端应使用同一 `subject`，否则读取按 `-32002` 不可见。
- 🔄 `sslmode=prefer` 会静默降级；生产若要求加密链路，必须配置 PostgreSQL TLS 并改用 `require` / `verify-full`。
- 🌐 内嵌控制台是构建产物：改界面后需 `make web`（或 `bun run build`）刷新并提交
  `internal/webui/dist`；CI 会在产物过期时失败。
- 🧮 未配置 sidecar 的出向 runtime 保持 fail-closed 并返回 `Unsupported`；
  回执不带正文 SHA-256 时不展示计算结果。
- 🧪 默认 `go test ./...` 完全跑在 fake 上；真实 PostgreSQL 覆盖来自定时或手动派发的
  `postgres-integration` 作业，不门禁 PR。
- 🧰 2026-10 eMudhra/emSign 中间 CA 私钥泄露后，请重新拉取 `pgvector/pgvector:pg16`
  并重建镜像刷新信任库，可用 `make check-trust-store` 离线核验。

## ⚠️ 已知限制

- 🐍 Go 二进制不链接 Python 原生 SDK，由 sidecar 实现各插件 `sdk_boundary` 声明的线协议。
- 🗃️ `002_pgvector.sql` 为尽力而为；扩展不可用时元数据层仍可启动并输出告警。
- 📈 分布式限流、OIDC/SSO、mTLS 与 actions/镜像的完整 SHA 钉住仍属后续项，见 `SECURITY.md`。
