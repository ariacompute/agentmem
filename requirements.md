# agentmem 需求规格 v0.3.0

## 1. OKF+Git 存储知识数据

- 实现 OKF v0.2 兼容读写：YAML frontmatter、必填 `type`、`sources` / `generated` / `verified` / `status` / `stale_after` 信任族、Attested Computation 契约建模。
- 宽松 conformance：仅 `type` 非空为硬性要求；未知 `type`、未知 frontmatter 键、断链、缺 `index.md` 均不拒绝；`verified` bare mapping 视为单元素列表；未知键 round-trip 保留。
- `index.md` 渐进式披露（按受影响目录增量重生成）、`log.md` 日期分组变更史、markdown 跨链接解析（断链合法）。
- Git 为正文唯一权威：`go-git/v5` 纯 Go 后端，每次写入生成 `content_hash` 与 `commit_sha`，支持 Log / Show / Diff / 回放；批量文件合并为单次提交；原子写（临时文件 + rename）。
- 路径安全：拒绝 `..`、绝对路径、反斜杠、保留名 `index` / `log`。
- ACL 扩展字段 `visibility` / `owner` 写入 frontmatter 作为可移植副本。
- 图声明写在 frontmatter：`graph.node`（类型 / 标签 / 属性）与 `graph.edges[]`（目标 / 关系类型 / 证据）；`type: ontology-schema` 的文档用 `graph_schema` 声明允许的节点类型与关系类型首尾约束。未知键、未知类型、断链一律不拒绝，只有「已声明关系类型的首尾类型不匹配」是硬拒绝（`422`）。预算：单文档 ≤ 64 条边、属性 ≤ 32 键且单值 ≤ 256 字节、`evidence` ≤ 1024 字节、类型名 ≤ 128 字节、本体每侧 ≤ 256 个类型。

## 2. PostgreSQL + GORM 存储服务端结构化数据

- 依赖 `gorm.io/gorm` + `gorm.io/driver/postgres` + `pgx/v5`；两仓版本独立维护，同在 gorm v1 / pgx v5 兼容线（不要求逐字版本一致）。
- 库内只存：概念元数据、RAG 投影状态、`content_hash` 索引、embedding `Fingerprint`、路由决策审计、Attested Computation verdict、迁移游标/断点、ACL、引擎指纹与配置版本。**不存知识正文、SQL 文本、参数值或结果值**。
- 版本化迁移 `migrations/*.sql` 由 `db.Exec` 在事务内按序应用（advisory lock + `schema_migrations`）；`003_computations.sql` 建 `computation_runs`，`004_graph.sql` 建 `graph_nodes` / `graph_edges`；`AutoMigrate` 不作为 schema 来源；pgvector 迁移为尽力而为。
- GORM 仅出现在 `internal/meta`：`MetaStore` 端口签名不含 `*gorm.DB`，上层包不 import gorm；CRUD 使用模型、`clause.OnConflict` upsert 与事务；日志默认 `Warn` 且不打印 SQL 参数。
- `pgvector` 的 `vector` 类型用自定义 `Scanner/Valuer` + 原生参数化 SQL，经 `VectorStore` 窄端口暴露。
- 生产 `AGENTMEM_PG_DSN` 必填；dev/测试注入文件持久化 fake（`data/meta.fake.json`），保证 CLI 多进程共享 ACL、投影与审计状态。

## 3. 插件化第三方 RAG

- 统一 `Adapter` 端口：`Name` / `Capabilities` / `Put` / `Query` / `Delete` / `Fingerprint` / `Health`；显式注册表 + 配置驱动工厂，未知 kind 显式报错，未实现能力返回 `Unsupported`（禁止静默 no-op）。
- 内置可用实现：`okf`、`memory`（倒排 + 哈希向量）、`pgvector`（含记录调用序列的 fake）。
- 五个目标引擎：`LlamaIndex`、`PageIndex`、`GraphRAG`、`LightRAG`、`pgvector`；前四者为 `internal/plugins/<engine>/` 独立 Go 插件包，含 `plugin.yaml`（`sdk_boundary` 正式声明真实 SDK 边界）、`Adapter` + `Lifecycle`、健康检查、版本化协议指纹与注册表装配，经泛型 HTTP/CLI 线协议与 sidecar 通信。`make check-boundaries` 保证边界结构化、仓库内无内联 SDK 边界注释。
- 所有外部依赖置于接口之后，`go test ./...` 离线全绿，不依赖外部服务与密钥。

## 4. 智能路由（读写双程）

- 有序确定性规则表优先短路，输出 `rule_id` / 理由 / 置信度；仅模糊样本进入 System One。
- System One 对齐本机 `router/afm_d` 契约：`POST {endpoint}/v1/systemone` → choice + confidence；超时 5000ms、缓存 cap 256（命中 confidence 0.5、`cache:` 前缀）、候选上限 255、`min_confidence` 低分保护、fallback 必须在 eligible 池内、错误/超时 fail closed 回落到主干。
- 写入分流：主干先提交 → GORM 事务落元数据 → 幂等投影；投影失败不回滚正文，记入 failed 投影由迁移补偿。支持 projection-only 模式（仅写 RAG，元数据标记、不写 Git 正文）。
- 读取路由：OKF-only / 单 RAG / 双路并发（总延迟取 max）、OKF 优先合并、去重、引用保留、冲突显式标注、ACL 过滤。
- 存量迁移：基于 `content_hash` 增量对账、指纹漂移重建、dry-run、幂等、断点续跑（游标存 PG）、双向失效标记。
- 决策审计：`slog` 结构化输出 + PG 持久化，可查询可回放，不含正文/PII/凭据。

## 5. Attested Computation

- 受批准计算体存于 OKF+Git（bundle 内资源文件或正文内联块）；围栏语言与资源后缀由 runtime 推导：`sql`（`.sql`）、`script`（```python / `.py`）、`model` / `query`（```yaml）。Agent 只能填声明参数值，不得改写计算体。
- 参数类型 `integer/number/string/boolean/date`；SQL runtime 做 `:name` 转 `$N` 参数化绑定并拒绝多语句与变更 SQL；非 SQL runtime 的正文原样传给 sidecar，参数只以类型化值随行。
- 五 runtime：`bigquery / postgres / dbt / python / looker`；`postgres` 始终进程内执行（只读事务、参数化、超时、行数上限），其余四个通过 `AGENTMEM_COMPUTE_SIDECARS` 声明的出向执行器（`http` 端点或 `cli` 裸命令）真实执行；未配置的 runtime 保持 fail-closed，返回 `Unsupported` 而不是静默降级。
- 线协议 v1：请求携带 `runtime / concept_id / contract_hash / body_kind / body / parameters`；响应只允许 `columns / rows / body_digest`。`body_digest`（正方体 SHA-256）由 Go 侧重算比对，job id、result、display value 一律由 Go 侧重算，sidecar 无权提供。
- `executor → receipt`；确定性 Go attester 做正文规范化 provenance（含 sidecar 正文摘要）与展示值 fidelity 校验；失败拒绝展示 `display_value`。
- HTTP `POST /v1/computations` + `GET /v1/computations`；CLI `compute`（可重复 `--param`）与 `computations`；成功/拒绝/错误都写入 PG 审计。

## 6. `.env` 配置加载

- `.env` 为唯一配置文件；`.env.example` 是带占位值的模板，`cp .env.example .env` 后使用；`.env` 被 `.gitignore` / `.dockerignore` 排除，镜像内不含配置文件与凭据。
- `config.Load` 默认读 `.env`，`--env` 与 `AGENTMEM_ENV_FILE` 可改路径；进程环境变量覆盖文件值；文件缺失回退 `Default()` 以保证离线开箱可用。
- 自研零依赖 dotenv 解析：`KEY=VALUE`、可选 `export`、注释、单/双引号、`#` 行内注释；重复键、缺 `=`、非法键、非法数值、非法 `AGENTMEM_ADAPTERS` JSON 一律报错。
- 封闭 `AGENTMEM_*` 键白名单（等价 `KnownFields(true)`）：未知键与未实现能力显式报错；`POSTGRES_*` 等非 `AGENTMEM_*` 键留给 Compose。`AGENTMEM_ADAPTERS` 为 JSON 数组，仅 `enabled: true` 条目装配。
- `docker compose` 同时用 `.env` 做 `${...}` 插值与 `env_file`，版本化文件中不出现密码或 DSN。
- 镜像构建期的 Go module 代理通过 `GOPROXY` 构建参数注入，默认 `https://goproxy.cn,direct` 以适配 WSL2/受限网络；有直连能力时可覆盖为 `https://proxy.golang.org,direct`，不写入 `.env` 或镜像配置。

## 7. 交付与验收

- CLI：`serve` / `put` / `query` / `migrate` / `decisions` / `concepts` / `compute` / `computations` / `validate` / `eval` / `graph`（`stats` / `node` / `neighbors` / `path` / `search` / `answerable` / `retrieve` / `put` / `edge` / `reindex`）/ `backup` / `backups` / `restore` / `verify-backup` / `mcp`（stdio MCP server）；命令用 `--env` 指定配置文件。
- HTTP API：`/healthz`、`/v1/knowledge`、`/v1/query`、`/v1/migrate`、`/v1/decisions`、`/v1/concepts`、`/v1/computations`、`/v1/graph`（`node` / `neighbors` / `path` / `search` / `schema` / `answerability` / `retrieve` / `index` / `edges`）、`/v1/backup`（`GET|POST`、`archive` 的 `GET|PUT`、`restore` 的 `POST`）与 MCP `/mcp`（`POST` JSON-RPC、`GET` 事件流、`DELETE` 会话）；同一 listener 另提供控制台静态路由 `GET /`（含 `/index.html`）与 `GET /assets/*`，匿名可读白名单只含 `GET /healthz` 与控制台（详见第 8 节）。
- 评测：Recall@k / Precision@k / nDCG / MRR / MAP / HitRate@k 纯函数；显式区分覆盖率 Recall 与二值 HitRate。
- 文档、CI、Docker、compose；`web/` 零运行时依赖原生 ES module 控制台（详见第 8 节）。
- 镜像：发布 GitHub Release 时用仓库根 `Dockerfile` 构建 `linux/amd64` 镜像，同一镜像以 release tag 与 `latest` 推送到 DockerHub（`ariacompute/agentmem-server`）、Quay.io（`quay.io/ariacompute/agentmem-server`）与 GHCR（`ghcr.io/ariacompute/agentmem-server`），并带 `org.opencontainers.image.*` 的 source/version/revision/created 标签。
- 验收线：`go test ./...`、`go vet ./...`、`go build ./cmd/agentmem`、`make cover`（每个包语句覆盖率 100%，PostgreSQL 层用 `sqlmock` 替身离线覆盖）、`make check-boundaries`、`make check-trust-store`、`make web-audit`（impeccable 版本由 `web/package.json` 精确固定）、`make e2e`、`cd web && bun test`、`cd web && bun run build` 全绿，离线无外部服务（`make web-audit` 源码级渲染检查 0 反模式；`make e2e` 以真实二进制驱动 CLI 与 HTTP 服务；`cd web && bun test` 由 `web/bunfig.toml` 打开 V8 覆盖率，把 `web/src/**` 的行与函数钉在 100%）。上述门禁全部在 CI 中执行。`scripts/e2e.sh` 默认离线，也支持 `E2E_PG_DSN` / `--postgres-dsn` 把同一套黑盒用例切到调用方预置的真实 PostgreSQL：主档位用给定库（每次运行前重建，并写入 sanctioned SQL 需要的 `orders` fixture），restore/merge 档位用同服务器上的 `_restore` / `_merge` 空库，脚本只连接、不建库删库；用例数与断言口径不变，只是 `H01` / `H02` / `X04` 改为验证 `configured`、无 fake 快照及跨进程元数据可读。真实 Postgres 的 SQL 语义另由 `postgres-integration` 作业每日定时（保留手动派发）在临时 pgvector service container 上验证；两条真实 PG 路径都不参与离线验收线。覆盖率口径、排除策略与接缝清单见 [docs/testing.md](./docs/testing.md)。

## 8. Web 控制台

- 零运行时依赖的原生 ES module 单页（HTML + JS + 独立 `web/src/style.css`），不引入框架、路由、CDN 或外部资源；Vite 6 仅作打包与开发代理，产物直接输出到 `internal/webui/dist`，由 `//go:embed all:dist` 编入二进制。`serve` 在**同一 listener** 上应答 `GET /`（含 `/index.html`）与 `/assets/*`，首页 `no-cache`、带内容哈希的资产 `immutable`；该产物目录已入库，因此 `go build` / `go test ./...` 无需 Bun 与网络，产物仍可由任意静态服务器直接托管。
- 控制台开关 `AGENTMEM_CONSOLE_ENABLED`（默认 `true`）：关闭后不装配控制台，`GET /`、`/assets/*` 与未知静态路径统一返回 JSON `404`（鉴权开启时，未带令牌的请求仍按中间件顺序先得到 `401`，通过鉴权后才落到 `404`），服务退化为纯 API 部署；既有 28 条 API 路由、鉴权顺序与错误体不变，关闭无需重新编译二进制。
- 页脚在标语「OKF+Git 权威正文 · PostgreSQL/GORM 结构化数据 · 智能路由」左侧展示构建标记 `<tag>[@<7 位 commit>]`（如 `v1.6.0@5086903` 或仅 `v1.6.0`）：数据来自 `/healthz` 的 `version` / `commit`，由构建期 `-ldflags` 注入 `internal/config`；`version` 对匿名健康探针可见，精确的 `commit` 是构建指纹——开启鉴权时仅对携带有效 Bearer 令牌的请求返回，匿名探针拿不到该键（认证关闭的开发/离线部署仍返回，供本地排障）。因此匿名访问控制台时页脚只显示 tag；控制台状态加载器在已有令牌时会把同一 Bearer 令牌一并发给 `/healthz`，此时页脚显示完整标记。发布二进制与容器镜像写入精确发布 tag，`make build` 只在 HEAD 正好是 tag 时写入，否则构建为 `dev`。`dev` / `unknown` 是哨兵值：未打戳、健康探针失败或没有标记时不渲染该行；commit 在前端截取前 7 位。
- 交互式 try-it 工作台：文档视图的每个端点可展开为请求面板，查询参数与 JSON 正文可编辑，`Ctrl/Cmd+Enter` 发送同源真实请求，返回状态码、耗时、响应头与美化正文，写入类请求需二次确认。令牌只存 `sessionStorage`，只经 `Authorization` 头传输，不进 URL、草稿、日志或 `localStorage`；响应一律以 `textContent` + `createElement` 渲染，品牌标记用 `createElementNS` 组装 SVG（`web/src/lib/dom.js` 的 `svgEl`），`web/src/` 不含 `innerHTML` / `outerHTML` / `insertAdjacentHTML` / `document.write`——这条不含例外，由 `web/tests/security.test.mjs` 对 `web/src/**` 的源码扫描守卫；扫描先剥离注释与字符串/模板文本（保留 `${…}` 表达式为代码），识别正则字面量、计算属性（含单/双引号与模板字面量形式，如 `node['innerHTML']` / `` node[`innerHTML`] ``）、`document.writeln` 与裸 `insertAdjacentHTML(...)` 调用，只匹配真正的属性赋值或方法调用并带行号，因此注释里写「never use innerHTML」、字符串里提到 sink 或模板字面量仅作文本（如 `` `innerHTML` ``、`[\`innerHTML\`]` 数组字面量）都不会误报。
- 四个视图：状态（`/healthz` 健康字段 + `/v1/decisions?limit=20` 最近决策，含刷新、加载与错误提示）、API 文档、图谱与备份；`?view=docs` / `?view=graph` / `?view=backup` 可直达对应视图。图谱视图含索引新鲜度徽标、节点检索与类型过滤、粘性详情面板（血缘 / 属性 / 计算摘要 / 出边入边表格）、深度与方向有界的邻域探索、覆盖率进度与缺口清单，以及需二次确认的节点写入；表格为容器查询对象，窄于 560px 时逐格注入列名并堆叠，表头滚动时粘住，行链接支持上下方向键移动焦点。备份视图含调度状态与最近一次结果、归档表与下载、立即备份、上传、带二次确认的恢复表单与报告（计数 + 前 100 条动作），令牌同样只经 `Authorization` 头。
- 同一套自适应布局同时覆盖 PC 与移动端浏览器，不引入第二套前端或框架：桌面顶栏保持紧凑，窄屏（≤650px）折为两行——品牌与刷新/语言/主题在上，四个视图 tab 在下均分整行，`--topbar-h` 相应从 62px 提到 104px 以保持 sticky 偏移与 `.main` 最小高度同步。tab 与图标按钮保持 44px 触控命中区，粗指针设备（平板/触屏笔记本）在宽屏下同样放大，PC 细指针维持紧凑尺寸。`viewport-fit=cover` 配合 `env(safe-area-inset-*)` 适配刘海屏，页面高度与粘性详情面板用 `dvh` 回退到 `vh`；窄屏表格按容器查询堆叠为卡片后取消内部限高与滚动，避免双层滚动条——该重置置于基线 `.table-wrap` 规则之后、由源序胜出，并把断点钉在 ≥650px，覆盖此前 621–640px 的横向溢出空档。整页重渲染按 `data-focus-key` 把键盘焦点还给同一控件。状态页「最近决策需要 Bearer 令牌」提示在渲染时经 `t('shell', 'decisionsAuth')` 解析，13 语均有真实译文，非中文语言不回退中文原文；`loadStatusSnapshot()` 只回机器可读的提示描述符（`auth` / `badStatus` / `api` + 原文 detail），抓取时不冻结译文，因此切换语言时整页重渲染即换成新语言文案、无需重新抓取。`web/tests/style.test.mjs`、`web/tests/copy-fallback.test.mjs`、`web/tests/views-status.test.mjs` 与 `web/tests/status-lang-switch.test.mjs` 把这些不变式固定为 CI 门禁。
- 元素级渲染成果纳入门禁：v13 用 impeccable 把控制台的 primary finding 清零（功能文字 ≥11px、失败详情 ≥12px、docs 正文 `max-width: 66ch`、滚动表格容器无 border 不套卡片、docs 章节 h2/h3 配页面唯一 h1 形成连续大纲）；`web/tests/style.test.mjs` 的「element-level rendering invariants」把这些写成 CSS/DOM 断言，解析全部匹配规则（含 `@media` / `@container`）并按 `!important`、特指度与源序取级联后的最终值，同时覆盖 `max-inline-size`、`border-*` 等逻辑/分边写法，后置覆盖规则无法绕过；字号下限把 `font` 简写展开为 `font-size` 长属性，后置 `font: 9px/…` 无法绕过；手机顶栏与表格的值断言一律走级联解析，不用文本正则匹配声明（正则只用于「媒体块存在」这类结构事实），断点钉在 ≥650px。随 `bun test` 在 CI 运行，`make web-audit` 也跑这一文件。浏览器级的实时对比度/间距检查仍需 `bun run audit:live` 配本地站点与 Chrome/Edge，不作为 CI 门禁。
- 13 种语言与 agenthub 一致：`en / zh / zh-TW / es / fr / de / it / ru / ja / ko / pt / ar / hi`。优先级 `?lang=` > localStorage(`agentmem.lang`) > 浏览器语言 > 英文；英文浅合并兜底，阿拉伯语 RTL 镜像 `<html lang|dir>`；界面文案与文档正文在 13 语言下均有各自译文。
- light / dark 双主题共用纯黑白灰灰阶，不含任何色相；`index.html` 首屏脚本写 `data-theme`，未选择时跟随系统，仅显式切换持久化到 `agentmem.theme`；状态差异由亮度、描边、字重、形状与克制动效表达。
- API 文档覆盖 `internal/handlers/http.go` 的 28 个 method+path 组合，含章节索引、分组端点表、可展开的请求/响应 JSON 样例，以及 Base URL、Content-Type、4 MiB 上限、`{"error":...}` 错误体、202/204/401/403/405/409/413/415/422/429/502 状态码、Bearer 令牌与权限范围、MCP 会话与协议版本头、`limit` 边界、无 CORS 响应头与无分页等通用约定；请求样例不出现 `subject` 字段（主体由服务端从令牌推导），出站 sidecar 线协议不属于对外 API。方法、路径、字段名、状态码与 JSON 样例在所有语言下逐字呈现。
- 页面级 CSP 为 `default-src 'none'`，仅允许同源脚本/样式与同源 `connect-src`，唯一的内联首屏主题脚本以 SHA-256 摘要白名单放行。由二进制托管时，`serve` 启动期从内嵌 `index.html` 现算该摘要并组装响应头（Go 头与页面永不失配）；`web/index.html` 的 `Content-Security-Policy` meta 保留为纯静态托管时的兜底，`web/tests/security.test.mjs` 校验哈希与脚本文本一致、无外链资源与内联事件处理器。
- Node 内置 `node:test` 套件（零新增依赖）：语言目录、译文完整性与英文兜底、copy 表构建器、端点表与后端路由一致性、try-it 的 URL/头部构造与写入确认、图请求构造（URL/头部/载荷/覆盖率与新鲜度派生）、备份请求构造（状态/创建/下载/上传/恢复确认）、单色守卫、主题解析/持久化、视图渲染（状态 / 文档 / 图谱 / 备份的正常与异常分支）、壳层动作（语言与主题切换、图谱检索/选择/邻域/可回答性/重建/写入、备份创建/上传/下载/恢复）与假 DOM 基础设施；`web/bunfig.toml` 让覆盖率成为门禁（`web/src/**` 行与函数 100%，`tests/**` 不计入）；CI 的 web job 执行 `bun test`、`bun run build`，并用 `git diff --exit-code -- internal/webui/dist` 阻止陈旧产物发布。
- 页面不输出日志、不记录 API 响应正文；示例仅用占位值，不含正文、PII 或凭据。
- Web 渲染质量采用 [pbakaus/impeccable](https://github.com/pbakaus/impeccable) 检查与优化：`make web-audit` 对 `web/` 做源码级 `impeccable detect`（无需浏览器），完整元素级规则（对比度、过小字号、间距）需运行中站点加本地 Chrome/Edge（`cd web && bun run dev` 后 `bun run audit:live`）。保持单色不变式，刻意避免 `.notice` 侧边强调边框等已知「AI 痕迹」；共享配置 `web/.impeccable/config.json`（关闭遥测），临时缓存被 `.gitignore` 排除。

## 9. 安全基线

- 身份：`Authorization: Bearer <token>`；令牌以 SHA-256 摘要配置（`AGENTMEM_AUTH_TOKENS`），比较为常量时间，原始令牌不进入配置文件、日志或错误。主体与权限由服务端推导，请求体/查询串中的 `subject` 一律忽略。
- 授权：`knowledge:read` / `knowledge:write` / `migrate:run` / `audit:read` / `compute:run` / `graph:write` / `health:read` 七个权限映射到 28 条路由（`GET /healthz` 公开；图读复用 `knowledge:read`，图写单列 `graph:write`，重建投影与备份写入口用 `migrate:run`，备份读取与下载用 `audit:read`，`/mcp` 三个传输方法只要 `knowledge:read` 并在工具级再校验 scope）；缺令牌 `401`、缺权限或来源不允许 `403`、超限 `429`、私有文档无权限与不存在统一 `404`。
- 隔离：`private` 文档仅 owner 可读（`acl` 表显式授权优先），匿名写入拒绝，覆盖 CLI 路径；写入不得把 `owner` 指定为他人。
- 出向：`AGENTMEM_EGRESS_ALLOWED_HOSTS` 主机白名单（裸名匹配自身、`*.x` 仅匹配子域），私网/回环/链路本地 IP 字面量须逐字点名，重定向逐跳复检且禁止 TLS 降级。
- 资源：请求体 4 MiB、文档 8 MiB、frontmatter 1 MiB、YAML 节点/深度/别名与 bundle 条目数、资源 1 MiB 均有上限；`top_k` ≤ 100，`limit` 1–1000；服务端读头/读/写/空闲超时与 1 MiB 头上限，退出时优雅关闭。
- 配置：`AGENTMEM_*` 闭白名单（含进程环境）；`production` 强制鉴权 + 至少一枚令牌 + 拒绝 `sslmode=disable` + 出向端点必配白名单；未知键、非法值与未实现能力一律启动失败。
- 交付：镜像以非 root 运行且仅 `/app/data` 可写，compose 端口绑定 `127.0.0.1`，构建时刷新 CA bundle；`make check-trust-store` 离线扫描 eMudhra/emSign 弱证书指纹；CI/release 采用最小 `permissions` 与 `persist-credentials: false`，镜像推送使用仅具 `write:packages` 的 `ARIACOMPUTE_TOKEN`（PAT，需定期轮换）。
- 可观测：日志只记录分类与错误类型，不记录正文、PII、凭据、DSN 或 SQL 参数；认证失败日志节流。
- 明确不在本轮范围：分布式限流、OIDC/SSO、mTLS、令牌热轮换与集中吊销、基础镜像与 actions 的完整 digest/SHA 钉住（见 `SECURITY.md` 的后续项清单）。

## 10. 知识图谱与本体

- 概念文档即图节点：`graph.node` 声明节点类型、标签与扁平属性，`type` 作为默认节点类型；`graph.edges[]` 声明出边（目标概念 id、关系类型、可选证据与属性）。派生边由 `sources[].resource`（`sourced_from`）、`resource`（`references`）与正文概念链接（`links_to`）产生，并用 `origin` 标注来源，读方永远能区分断言与推导。
- 类型化本体：`type: ontology-schema` 的文档用 `graph_schema.node_types` / `graph_schema.edge_types` 声明合法类型与首尾约束，多个本体文档合并（冲突记告警）。已声明关系类型连错节点类型返回 `422`；未知关系类型、未知节点类型、目标缺失只告警，与 OKF 宽松 conformance 一致。
- 投影：写入走 `store.PutAs`（Git 提交 + `content_hash` + `commit_sha`）后再同步 `graph_nodes` / `graph_edges`；同步失败不回滚正文。读路径比对索引与元数据的 `content_hash` 做单文档惰性重建；`POST /v1/graph/index` 全量重建并按 hash 跳过未变更文档，最后清理 Git 中已消失的节点。索引可随时删库重建，不是权威。
- 查询：节点详情（血缘、属性、计算摘要、出边/入边、告警）、有界邻域（递归 CTE，深度由 `AGENTMEM_GRAPH_MAX_DEPTH` 夹紧、行数由 `MAX_NODES` / `MAX_EDGES` 与 `limit ≤ 200` 封顶）、最短路径、关键词检索、合并后的本体。所有读路径先 ACL 过滤再计数，私有节点与不存在统一 `404`。
- 检索融合：`POST /v1/graph/retrieve` 把文本命中与图邻域命中按 RRF（`AGENTMEM_GRAPH_RRF_K`，默认 60）融合，同分按 id 排序，结果确定可复现。
- 可回答性：分词后解析到节点，覆盖率 = `0.6×词覆盖 + 0.15×已认证 + 0.15×有来源 + 0.1×未过期`；三档结论 `answerable` / `partial` / `insufficient`（阈值 `AGENTMEM_GRAPH_COVERAGE_MIN`，默认 0.6；命中集合全未认证或无来源时最多 `partial`）；缺口分类 `missing_term` / `dangling_edge` / `stale` / `unverified` / `no_source` / `unknown_edge_type` / `empty_index`，最多 50 条。证据不足时只给缺口，不生成答案，全程无 LLM 与 embedding。
- 权限：读接口 `knowledge:read`，写接口新增 `graph:write`，重建用 `migrate:run`。`/mcp` 是完整 MCP server：Streamable HTTP（`POST` JSON-RPC / `GET` 事件流 / `DELETE` 会话）与 stdio（`agentmem mcp`）共用一份协议内核，支持 `2025-06-18` / `2025-03-26` 协商并回退 `2024-11-05`，通知返回 `202`、超限返回 `413`；13 个只读工具（图读、`query`、`read_knowledge`、审计列表）常驻，5 个写工具仅在 `AGENTMEM_MCP_WRITE=true` 时登记并逐个校验 scope，写路径与 REST/CLI 共用同一 `service` 与 ACL。详见 [docs/mcp.md](./docs/mcp.md)。
- 外部图引擎（可选）：`AGENTMEM_GRAPH_BACKEND=builtin|remote`。`remote` 只把只读查询转发给外部 HTTP 图引擎，写入仍落 OKF+Git 并维护本地索引；URL 主机必须在 `AGENTMEM_EGRESS_ALLOWED_HOSTS` 内，凭据只以环境变量名（`AGENTMEM_GRAPH_REMOTE_TOKEN_ENV`）引用并在启动时读取，超时与错误只回固定分类；配置不完整时启动失败，不静默降级。
- 关闭开关：`AGENTMEM_GRAPH_ENABLED=false` 时 `/v1/graph*` 与 `/mcp` 返回 JSON `404`，其余路由、鉴权顺序与错误体不变。
- 验收：图能力全部离线可测（fake 与 PG 语义一致：同样的深度/行数上限与确定性排序）；e2e 覆盖图写入、检索、邻居、可回答性与重建；详见 [docs/graph.md](./docs/graph.md)。
- **外部消费者**：`agentskill` 的四份运维手册按名称调用 `search_terms`、`graph_retrieve`、`read_knowledge`、`query`、`neighbors`、`path` 与 `check_answerable`。重命名、删除或收紧其中任一工具的 scope 都属于对该仓库的破坏性变更，必须在同一次改动里更新 `agentskill/skills/**/SKILL.md` 与 `agentskill/registry/skills.json` 的 `tools`；五个写工具不在该契约内。

## 11. 非目标

完整管理台（写入 / RBAC 管理界面、多租户运维面板）；LLM 自动建模（profiling、外键推断、列 embedding）、图算法服务端计算（社区发现、PageRank）、三元组级细粒度授权与图数据库后端；Go 二进制内直接链接四个 Python 引擎的原生 SDK（由 sidecar 承担 `sdk_boundary`）；自动 commit/push 源码仓库；跨组织知识同步协议；前端框架/组件库与 CDN 资源。

自 v0.2.0 起，"二进制内嵌控制台"与"交互式 try-it 工作台"属于已实现范围（见第 8 节），不再列为非目标；`bigquery` / `dbt` / `python` / `looker` 经声明式 sidecar 真实执行（见第 5 节），也不再是非目标。

## 12. 数据备份与恢复

- 归档：单个 `.tar.gz`，首成员 `manifest.json`（格式、版本、创建时间、`git_head`、计数、成员 `size`/`sha256`），随后 `metadata.json`（`concepts_meta` / `acl` / `engine_fingerprints` / `migration_cursors`）与 `bundle.tar`（完整 OKF+Git 根目录，含 `.git` 历史与资源文件）。归档名固定为 `agentmem-backup-YYYYMMDDTHHMMSSmmmZ.tar.gz`（UTC 毫秒），同毫秒重复触发顺延到下一个空闲毫秒而不互相覆盖。列表（CLI `backups`、`GET /v1/backup` 与控制台归档表）从每个归档的 manifest 读取 `git_head` 与计数，因此与创建响应同源。RAG 投影、图邻接索引、pgvector、`decisions` 与 `computation_runs` 不进归档。
- 校验：`verify-backup`、上传与恢复都按 manifest 逐成员核对名称、大小与 sha256；拒绝重复/未知成员、绝对路径、`..`、反斜杠、NUL、硬链接/符号链接、成员数与解压总量超限（16 GiB）；上传上限 4 GiB，内容类型必须 `application/gzip`。归档不加密、不签名，目录 `0700`、文件 `0600`，不含 `.env`、DSN、令牌或审计流水。
- 恢复：`auto`（默认；目标正文与 concept 元数据均为空时选 `exact`，否则 `merge`）、`exact`（空目标或 `--force`；整目录原子换入并重新打开 OKF/Git，四张表 `Replace` 导入，逐概念报告 `mismatched`）与 `merge`（逐概念按 `content_hash` 决策，默认归档赢，可选 `skip`/`fail`；正文经 `OKFStore.Put` 重写，只导入 ACL/指纹/游标）。`--dry-run` 只计算报告不写盘；报告含 `applied`/`skipped`/`conflicts`/`mismatched`/`metadata`/≤100 条动作与 `reindex_required`。
- 入口：CLI `backup` / `backups` / `restore` / `verify-backup`；HTTP `GET|POST /v1/backup`、`GET|PUT /v1/backup/archive`、`POST /v1/backup/restore`（读 `audit:read`、写 `migrate:run`，忙 `409`、超限 `413`、类型不符 `415`、损坏 `400`、不存在 `404`）；控制台第 4 个视图 `?view=backup`。HTTP 恢复的 `name` 只接受 `AGENTMEM_BACKUP_DIR` 内的规范归档名（含分隔符一律 `400`，且先于磁盘访问），显式路径只由 CLI `restore --in` 使用。三者共享同一 `service` 用例与进程内单飞，无跨进程锁（CLI 与 `serve` 同时操作需先停写）。
- 定时：`AGENTMEM_BACKUP_ENABLED`（默认 `false`）、`INTERVAL_MS`（60 000–604 800 000，默认 6 小时）、`DIR`（默认 `./data/backups`，不得位于 `git.root` 内）、`KEEP`（1–365，默认 7）；`serve` 启用时启动调度器，退出 `Stop()`，失败只告警不拖垮服务，按名称倒序裁剪。详见 [docs/backup.md](./docs/backup.md)。
- 验收：`make cover` 全包 100%（含 `internal/backup`）；e2e 覆盖归档产物与 manifest、篡改拒绝、exact 往返、merge + dry-run + 归档赢、非法/不存在恢复、列表 `counts`/`git_head` 与创建响应一致、非规范名恢复被拒（存在与不存在的路径同答 `400`）、配置边界、五条路由的鉴权/路径/冲突边界（4 GiB 上传 `413` 由包内单测覆盖，e2e 不传多 GiB 请求体）；定时调度由包内单测覆盖（最短间隔 60s，不做秒级 e2e）。
