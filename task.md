# agentmem 实施任务与验收清单

## 阶段 1 · 骨架与 OKF+Git 内核

- [x] `go.mod` / `Makefile` / `.env.example`；`.env` 单一配置源（`--env` / `AGENTMEM_ENV_FILE`、进程环境覆盖、封闭 `AGENTMEM_*` 键白名单、生产 DSN 必填），Docker Compose 用 `env_file` 与 `${...}` 插值读取同一文件。
- [x] `internal/okf`：frontmatter 解析与 round-trip、文档模型、信任派生、Attested 契约、Bundle 读写、渐进索引、变更日志、路径安全。
- [x] `internal/vcs`：Repository 端口、go-git 实现、内存 fake、Log/Show/Diff。
- [x] `internal/meta`：MetaStore 端口、GORM 模型、PostgresStore、版本化迁移、内存 fake、VectorStore（含 `Scanner/Valuer`）。
- [x] `internal/store`：OKFStore 正文+元数据联动、幂等写入、ACL 默认值、投影状态与指纹。

## 阶段 2 · 适配器注册表

- [x] `Adapter` / `Embedder` 端口与 `Capabilities`。
- [x] 显式注册表、配置驱动工厂、未知 kind 显式报错。
- [x] 内置 `okf` / `memory` / `pgvector`，记录调用序列的向量 fake。
- [x] 统一契约测试套件覆盖所有实现。

## 阶段 3 · 第三方 RAG 桥接

- [x] 通用 HTTP 桥接（超时、重试上限、健康检查、JSON 线协议；SDK 边界由插件清单 `sdk_boundary` 正式声明）。
- [x] 通用 CLI 桥接（无 shell、参数白名单、stdin/stdout JSON）。
- [x] 五引擎 YAML 声明与离线确定性 mock；`RegisterKinds` 幂等注册。

## 阶段 4 · 智能写入路由

- [x] 特征提取（仅特征与摘要，不发正文）。
- [x] 有序规则表 `R1`–`R7` 与确定性短路。
- [x] AFM-D System One 客户端（缓存、低分保护、fail closed）与离线 stub。
- [x] 写入分流：主干优先、元数据事务、幂等投影、失败不回滚、projection-only。
- [x] 决策审计（slog + PG）。

## 阶段 5 · 读取合并与迁移

- [x] 双路并发查询、OKF 优先合并、冲突标注、ACL 过滤、超时可见。
- [x] 基于 `content_hash` 的双向增量迁移、dry-run、断点续跑、指纹漂移重建、孤儿失效。

## 阶段 6 · 交付面

- [x] `internal/service` 装配、`internal/handlers` HTTP API、端到端 httptest。
- [x] `cmd/agentmem` 入口与 CLI 命令。
- [x] `internal/eval` 纯函数指标与路由准确率。
- [x] 文档、CI、Docker、compose、最小 Vite 页面、示例 bundle 与评测数据集（Web 控制台后续升级见阶段 9）。

## 阶段 7 · 四引擎 Go 插件化

- [x] `internal/plugins/manifest` 严格清单解析、`sdk_boundary` 正式化 SDK 边界、协议指纹。
- [x] `internal/plugins/<engine>/plugin.yaml` 与 `Adapter` + `Lifecycle` 实现（四份）。
- [x] `pluginbase` 组合泛型 HTTP/CLI 桥接、引擎级引用、离线 mock 可见性、fail-closed 启动。
- [x] `adapter.Registry.StartAll/Close`、config kind 白名单、`service.Assemble` 显式注册装配。
- [x] 仓库内旧版 SDK 边界注释清零；`make check-boundaries` 与 CI 防回潮；`docs/plugins.md`。

## 阶段 8 · Attested Computation

- [x] `internal/compute`：契约加载、参数绑定、SQL 规范化、receipt、确定性 attester、五 runtime 骨架。
- [x] `meta.SQLExecutor` 端口与 `internal/meta/postgres_exec.go` 只读 GORM 执行；离线 fake。
- [x] `computation_runs` 审计：`003_computations.sql`、`MetaStore` 扩展、快照往返、幂等。
- [x] HTTP `/v1/computations`、CLI `compute` / `computations`、`docs/computations.md`。

## 阶段 9 · Web 控制台本地化与 API 文档

- [x] `web/src/lib/languages.js` + `i18n.js`：13 语言目录、`?lang=` > localStorage > 浏览器语言 > 英文、英文浅合并兜底、`<html lang|dir>` 与 RTL。
- [x] `web/src/lib/copy/shell-copy.js` / `api-copy.js`：界面文案与文档正文 13 语言完整译文。
- [x] `web/src/lib/theme.js` + `web/src/style.css` + `index.html` 首屏脚本：纯黑白灰双主题、跟随系统、显式选择持久化、`prefers-reduced-motion`。
- [x] 外壳重构：`web/src/main.js` 顶栏 / 导航 / 语言与主题切换器 / 页脚，`views/status.js` 状态视图、`views/docs.js` 文档视图。
- [x] `web/src/lib/api-content.js`：9 个 method+path 组合、JSON 样例、通用约定与状态码，严格镜像 `internal/handlers/http.go`。
- [x] `web/tests/` 零依赖 `node:test` 套件（语言、译文兜底、端点漂移、单色守卫、主题、DOM 冒烟；CSP 守卫见阶段 11）；`web/package.json` 的 `bun test` 与 CI web job 接入。
- [x] `README.md` / `README_cn.md` Web 章节同步。

## 阶段 10 · eMudhra（emSign）信任库响应

- [x] `scripts/check-emudhra.sh`：离线扫描 CA bundle 的 2 个根 + 8 个中间证书 SHA-256 指纹，退出码 `0` 干净 / `1` 命中 / `2` 无法读取，零网络调用（与 `mcpx` 同一指纹表）。
- [x] `make check-trust-store` 目标并入 `.PHONY` 与 CI；`SECURITY.md` 记录镜像 CA 导出后在宿主扫描的口径，不把 `openssl` 装进运行时镜像。
- [x] `Dockerfile` / `docker-compose.yml`：构建与运行阶段刷新 `ca-certificates`，运行时升到 `alpine:3.21` 非 root 用户。

## 阶段 11 · 全面安全加固

- [x] H1 `internal/auth` + `handlers/security.go`：Bearer → 摘要常量时间比较 → `Principal` 注入 `context`；9 条路由的权限矩阵集中在 `routePermissions`。
- [x] H2 主体只由中间件产生；`/v1/knowledge`、`/v1/query`、`/v1/computations` 移除请求体 `subject`，严格 JSON 解码拒绝该字段。
- [x] H3 `store.TrustedACL` / `AuthorizeUpdate` / `aclFromVisibility`：私有文档按 owner 强隔离，匿名写入拒绝，读无权限与不存在统一 `404`。
- [x] H4 错误脱敏：客户端只见分类文案，日志只记 `class` + `%T`；移除全部 `err.Error()` 回显（含 `/healthz` 与计算审计）。
- [x] H5 配置闭白名单覆盖进程环境 `AGENTMEM_*`；生产强制鉴权 + 令牌 + 拒绝 `sslmode=disable` + 出向端点必配白名单；删除死开关 `AGENTMEM_SYSTEMONE_FAIL_CLOSED`。
- [x] H6 `internal/netsafe`：装配期端点校验 + `RedirectPolicy` 逐跳复检 + 禁止 TLS 降级；System One 与 HTTP 桥接同时接入。
- [x] H7 `internal/safepath`：`okf` 全部读写删与 `vcs` 提交路径统一校验，符号链接逃逸（文件或父目录）拒绝；原子写改 `CreateTemp` + `0o600` + `fsync` + `rename`。
- [x] H8 计算面：危险函数黑名单扩充（文件/网络/会话/大对象），块注释内占位符不绑定，整轮共用超时 context，审计失败不回显。
- [x] H9 CLI 桥接：裸可执行程序名白名单、UTF-8 参数放行、stderr 不进错误；`engines.yaml` 改严格解析。
- [x] H10 服务超时与优雅退出（读头 5s / 读 15s / 写 30s / 空闲 60s / 头 1 MiB）；compose 端口改 `127.0.0.1` 回环，容器内仍 `0.0.0.0`。
- [x] H11 CI/release 最小 `permissions`、`persist-credentials: false`、`image` job 使用 `ARIACOMPUTE_TOKEN`（PAT，仅 `write:packages`）、`go mod verify`、dependabot。
- [x] M1 每客户端令牌桶限流（默认 20 rps / burst 40，桶表上限 10000）+ 认证失败日志按秒节流。
- [x] M2 `AGENTMEM_ALLOWED_ORIGINS` 精确匹配（同源直接放行，不返回 CORS 头）。
- [x] M3 安全响应头：`nosniff`、`DENY`、`no-referrer`、`no-store`、API 侧 CSP。
- [x] M4 严格 JSON（`Content-Type` 校验、4 MiB、`DisallowUnknownFields`、拒绝尾随数据）与参数边界（`top_k` ≤ 100、`limit` 1–1000 默认 20）。
- [x] M5 OKF 解析资源上限（文档 8 MiB、frontmatter 1 MiB、YAML 节点 10000/深度 32/别名 32、条目 100000、资源 1 MiB），不加 `KnownFields(true)`。
- [x] M6 规范化缓存键长度上限；`audit:read` 覆盖 `/v1/decisions` 与 `/v1/computations`。
- [x] M7 Web：`api-content.js` 同步 Bearer/scopes/限流行与 401/403/429 状态，13 语言补真实译文，移除请求样例的 `subject`，新增 CSP meta（inline 主题脚本 SHA-256 白名单）与 `web/tests/security.test.mjs`。
- [x] L1 `docs/security.md`、`SECURITY.md`、`AGENTS.md`、`README*`、`requirements.md`、`releasenotes*` 同步留痕。

## 阶段 12 · Web 渲染检查（impeccable）

- [x] `web/package.json`：新增 `audit`（源码级 `impeccable detect src index.html`）与 `audit:live`（运行态 URL `http://localhost:5173`）脚本。
- [x] `web/.impeccable/config.json`：共享配置（关闭遥测）；`.gitignore` 排除临时缓存、保留该配置。
- [x] `Makefile`：新增 `web-audit` 目标（`cd web && bun x impeccable@latest detect src index.html`）并并入 `.PHONY`。
- [x] `web/src/style.css`：移除 `.notice` 的 3px 侧边强调边框（impeccable 标记的「AI 痕迹」），改为细实线边框 + 极淡底色；复跑 `impeccable detect` 收敛至 0 反模式。
- [x] `web/src/style.css`：提升三级文字 `--text-3` 透明度（暗色 `0.44 → 0.55`、亮色 `0.52 → 0.6`），使三级文字在 `#050505` / `#f5f5f5` 上满足 WCAG AA 对比度。
- [x] `AGENTS.md` / `README.md` / `README_cn.md` / `requirements.md`：补充 impeccable 渲染检查工作流与 `make web-audit` 说明。

## 阶段 13 · 门禁闭环与计算面扩展

- [x] `ci.yml`：`go` job 末尾新增离线黑盒验收 `make e2e E2E_ARGS='--no-gates'`；`web` job 新增 `bun run audit`，`bun-version` 对齐 `1.4.4`。
- [x] `web/package.json` 精确固定 `impeccable: 4.9.1` 并刷新 `web/bun.lock`；`Makefile` 的 `web-audit` 改为 `bun run audit`，不再使用 `@latest`（阶段 12 的 `@latest` 由此取代）。
- [x] `SECURITY.md` 新增「CLI trust boundary」小节（自声明主体、本地可信运维面、存储层仍拒绝匿名写与 owner 不匹配、缓解建议）；`docs/security.md` 信任边界与威胁模型同步。
- [x] 计算面：`AGENTMEM_COMPUTE_SIDECARS` 声明 `bigquery` / `dbt` / `python` / `looker` 的 `http` 或 `cli` sidecar；`internal/compute/sidecar.go` 实现线协议 v1，`body_digest` 由 Go 侧重算，未配置 runtime 保持 `ErrUnsupported`。
- [x] 正文泛化：`body_kind`（`sql` / `script` / `model` / `query`）驱动围栏语言、资源后缀、`SafeBody` 与 `CanonicalBody`；SQL 仍保留只读 SELECT/WITH 与危险函数黑名单。
- [x] 出向复用：`internal/bridges/outbound.go` 的 `PostJSON`（白名单、逐跳复检、1 MiB 请求 / 4 MiB 响应、5xx 重试 1 次、错误仅留类型），装配期与调用前双重校验端点。
- [x] 测试：`internal/compute/sidecar*_test.go`（HTTP/CLI、digest 不符、非标量单元格、行截断、命令校验）、`internal/bridges/outbound_test.go`、`internal/config/sidecar_test.go`；`scripts/e2e.sh` 新增 C29–C32（CLI sidecar、HTTP sidecar、失败不泄漏正文、未配置仍 fail-closed）。
- [x] 文档：新增 `docs/compute-sidecar.md`；`requirements.md`、`releasenotes*`、`README*`、`docs/computations.md`、`docs/okf-conformance.md`、`docs/architecture.md`、`docs/e2e.md`、`.env.example`、`AGENTS.md` 同步。

## 阶段 14 · 控制台内嵌与 try-it

- [x] `internal/webui`：`//go:embed all:dist` 把 Vite 产物编入二进制；`serve` 在**同一 listener** 上应答 `GET /`（含 `/index.html`）与 `/assets/*`，首页 `no-cache`、带哈希资产 `immutable`，只服务已 clean 的路径（`..`、`//`、尾斜杠一律拒绝而非规范化），非 GET/HEAD 返回 405，未注册路径返回 JSON 404。
- [x] 启动期 CSP：从内嵌 `index.html` 现算唯一内联主题脚本的 SHA-256 并组装 `Content-Security-Policy` 响应头，Go 头与页面永不失配；`web/index.html` 的 meta 降级为纯静态托管兜底。
- [x] 控制台公开白名单：`handlers.Console.Public` 只放行 `/`、`/index.html`、`/assets/*`；`/v1/*` 仍需 Bearer 令牌，未注册 `/v1` 路径继续返回 JSON 404，控制台不会接管 API 前缀。
- [x] try-it 工作台：`web/src/lib/api-try.js` + `web/src/views/try-it.js` 提供同源真实请求、可编辑查询参数与 JSON 正文、`Ctrl/Cmd+Enter` 发送、状态码 / 耗时 / 响应头 / 美化正文、写入二次确认；令牌只存 `sessionStorage` 且只走 `Authorization` 头，响应一律以 `textContent` + `createElement` 渲染（`web/src/` 零 `innerHTML` / `outerHTML` / `insertAdjacentHTML` / `document.write`）。
- [x] 产物新鲜度门禁：产物目录随仓库入库，`go build` / `go test ./...` 无需 Bun；CI 用 `git diff --exit-code -- internal/webui/dist` 阻止陈旧产物，本地以 `make web-verify` 复现。
- [x] 黑盒验收：`scripts/e2e.sh` 新增 `H31`（二进制托管首页 200）、`H36`（哈希资产长缓存）、`H37` / `H38`（未注册 API 与静态路径仍 JSON 404）、`H39`（写方法 405）、`S21`（鉴权开启时控制台仍公开）与 `W06`（文档页提供 try-it）。
- [x] 文档：`AGENTS.md`、`README.md`、`README_cn.md`、`docs/security.md`、`docs/architecture.md`、`docs/e2e.md` 同步内嵌控制台、公开白名单与 try-it 边界。

## 阶段 15 · 规格一致性与持续覆盖补强

- [x] 规格同步：`requirements.md` 升为 v0.2.0；§7 补控制台静态路由，§8 首条改为二进制内嵌托管并新增控制台开关与 try-it 条目，§10 删除「非 `postgres` 计算执行器」与「交互式 Try it」两条已被实现打破的非目标，并把「完整管理台」收窄为写入 / RBAC 管理与多租户运维面板。`task.md` 补记阶段 14。
- [x] 控制台开关：新增 `AGENTMEM_CONSOLE_ENABLED`（默认 `true`，进闭白名单与 `.env.example`）；`cmdServe` 仅在该值为真时装配 `webui.New`，关闭时 `handlers.Options.Console` 保持真正的 nil（避免 typed-nil），`GET /`、`/assets/*` 与未知静态路径统一返回 JSON 404，`/healthz` 与 9 条 API 路由不变。
- [x] 真实 Postgres 持续覆盖：`postgres-integration` 由纯 `workflow_dispatch` 改为每日 `schedule` 定时触发并保留手动派发，让 GORM + 迁移 + `computation_runs` + 向量 `Scanner/Valuer` 这条唯一无持续验证的生产存储路径每天被真实 pgvector 验证一次。
- [x] root 环境测试稳定（该机制已由阶段 20 的整体接缝改造取代并删除）：`internal/okf`、`internal/vcs`、`internal/store`、`internal/meta`、`internal/adapter` 五个包内依赖 `os.Chmod` 制造拒绝场景的断言在 `os.Geteuid() == 0` 时跳过（root 持有 `CAP_DAC_OVERRIDE`，权限检查被绕过），非 root 覆盖不变。
- [x] sidecar 示例：`examples/compute-sidecars/sidecar.py` 单文件参考实现，`stdio` 对应 `bridge: cli`、`http` 对应 `bridge: http`，按 `runtime` 分派 `bigquery` / `dbt` / `looker` / `python`，`AGENTMEM_SIDECAR_OFFLINE=1` 返回确定性表，任何分支都只回 `columns` / `rows` / `body_digest`；`examples/compute-sidecars/README.md` 说明配置、凭据最小权限与上线检查清单。
- [x] sidecar 契约测试：`internal/compute/sidecar_contract_test.go` 表驱动覆盖四个出向 runtime 的 `runtime` / `body_kind` / 参数透传、digest 正确与不符、未知字段拒绝、`postgres` 不得声明为 sidecar；`scripts/e2e.sh` 新增 `C33`–`C35`（bigquery / dbt / looker 经示例 sidecar 真实执行）与 `H40`（控制台关闭后的对外表现）。
- [x] 文档同步：`.env.example`、`AGENTS.md`、`docs/security.md`、`docs/compute-sidecar.md`、`docs/e2e.md`、`README.md`、`README_cn.md` 记录开关、定时门禁与 sidecar 示例；`releasenotes*` 属历史发布记录，不改写。

## 阶段 16 · 知识图谱与本体（graph）

目标：概念既是文档也是节点，关系在 frontmatter 声明，服务端只保留可重建的邻接索引，并把图读写、类型化校验、融合检索与可回答性暴露到 HTTP / CLI / MCP / 控制台。

- [x] OKF 契约：`internal/okf/graph.go` 解析与写出 `graph`（节点 + 边）与 `graph_schema`，`Marshal` 保持键序与未知键 round-trip；预算（64 边 / 32 属性键 / 256 字节值 / 1024 字节证据 / 128 字节类型名）在 `SetGraph` 处拒绝；`okf` 侧不 import `meta`，声明类型以 `okf.GraphEdge` / `okf.GraphSchema` 自带。
- [x] 端口与投影：`internal/meta/graph.go` 定义 `GraphIndex`（Upsert/Delete/Get/Neighbors/ShortestPath/Search/Stats/Stale/Prune），签名不含 `*gorm.DB`；`004_graph.sql` 幂等建 `graph_nodes` / `graph_edges` 与索引；`postgres_graph.go` 用递归 CTE 做邻居与最短路径（深度、行数在 SQL 侧封顶），`fake_graph.go` 与之同语义同排序，`file_fake.go` 快照纳入图行，CLI 多进程可见。
- [x] 图核心：`internal/graph` 拆成 `graph.go`（视图与端口）、`decl.go`（派生边 + 本体校验：已声明关系类型连错节点类型 `422`，未知类型/未知节点/断链只告警）、`index.go`（`Sync` / `EnsureFresh` / `Rebuild` + `PruneMissing`，按 `content_hash` 跳过未变更文档）、`query.go`（节点/邻居/路径/检索，ACL 先过滤再计数）、`answer.go`（分词、覆盖率 0.6/0.15/0.15/0.1 加权、三档结论、七类缺口、上限 50）、`fusion.go`（RRF + id 兜底排序）、`writer.go`（写入后同步投影，失败只告警不回滚正文）、`remote.go`（HTTP 只读引擎：netsafe 主机白名单、令牌取自环境变量名、超时与 5xx 红化、禁止静默降级）。
- [x] 配置与权限：`AGENTMEM_GRAPH_ENABLED/BACKEND/REMOTE_URL/REMOTE_TOKEN_ENV/REMOTE_TIMEOUT_MS/MAX_DEPTH/MAX_NODES/MAX_EDGES/COVERAGE_MIN/RRF_K` 进入 `config.go`、`dotenv.go` 白名单与 `Default()`，非法值/枚举/联动（remote 缺 URL、缺令牌、主机未放行）启动即失败；`auth.PermGraphWrite` 与 `knownPermissions` 同步；`service.KnowledgeService` 装配 `Graph*` 用例方法，写后刷新 schema 缓存并同步索引。
- [x] HTTP 与 MCP：`/v1/graph`（`node` / `neighbors` / `path` / `search` / `schema` / `answerability` / `retrieve` / `index` / `edges`）与 `POST /mcp` 共 12 条新 method+path，全部进 `routePermissions`；`depth`/`limit` 双端夹紧，私有与不存在统一 `404`，`/mcp` 仅 5 个只读工具、通知 `202`、超限 `413`；`AGENTMEM_GRAPH_ENABLED=false` 时统一 JSON `404`。
- [x] CLI：`graph stats|node|neighbors|path|search|answerable|retrieve|put|edge|reindex`，`root.go` 分发与 usage 同步；写命令需要显式 `--subject`（与 `put` 一致），读命令沿用同一 ACL。
- [x] 控制台：`?view=graph` 第三视图（索引新鲜度徽标、检索与类型过滤、粘性详情、出/入边表格、深度与方向有界的邻域、原生 `<progress>` 覆盖率与缺口清单、需二次确认的节点写入）；`api-graph.js` 收敛请求构造（令牌只走 `Authorization`）；API 文档为 12 条图/MCP 端点各配独立描述（新增 8 个文案键 + 改写的节点描述，覆盖 13 语言），端点表扩到 21 条并补 `202`/`413` 状态说明，新增「图与 MCP 能力开关」约定区块（scope、`graph:write`、关闭即 404、深度上限、`/mcp` 工具清单），`/v1/graph/schema` 响应统一为 snake_case 并加测试钉住；表格改为查询容器（<560px 逐格注入列名并堆叠，表头粘住），行链接支持上下键移动焦点，动效在 `prefers-reduced-motion` 下禁用；`make web-audit` 0 命中。
- [x] 文档：新增 `docs/graph.md`（声明契约、校验语义、投影与陈旧判定、表结构、API/CLI/MCP、RRF 与覆盖率、外部引擎、控制台、与 omniGraph / auto-ontology 的差异与非目标），同步 `architecture.md`（分层与图数据流、21 条路由）、`storage.md`（两张新表与 fake 语义）、`security.md`（12 条路由权限、出向白名单、生产 fail-closed、两张威胁表）、`requirements.md`（第 10 节）、中英 README、发布说明与 `.env.example`。
- [x] 验收：`go test ./...`（离线）、`go vet`、`go build`、`make check-boundaries`、`make web-audit`、`cd web && bun test`（75 用例 / 9 文件）、`cd web && bun run build`、`make e2e`（159 用例，含 C36–C42 CLI 图用例与 H40–H56 HTTP/MCP 图用例）全绿。

## 阶段 17 · 黑盒验收补齐远程引擎、类型化本体与图开关

目标：把 `docs/graph.md` 的契约放进用户视角黑盒验收，而不是只靠包内测试；同时修掉验收中发现的一处端点示例错误。

- [x] 远程引擎（`E01`–`E09`）：本地 `python3` 回环桩实现 §10 的只读契约（node / schema / stats / search / neighbors / path / answerability）。读取确实被转发（stats 返回桩的 `7`，不是本地索引计数）；引擎日志只记方法、路径、id、`auth=ok|missing`、转发的 subject 与 `qsubject=yes|no`，从不记令牌值，因此“身份只走 `X-Agentmem-Subject`”是被观测到的。写节点与重建返回 `422 graph request rejected`，引擎日志既无 `PUT` 也无 `/v1/graph/index`，正文无 `content_hash`，本地 `GET /v1/knowledge` 仍 `404`。启动侧用 `timeout` 证明无令牌、主机未进白名单两种配置在监听前退出，stderr 保留 `graph backend` 类别。
- [x] 类型化本体（`T01`–`T06`）：种子 `ontology-schema` 后 `GET /v1/graph/schema` 返回 snake_case 的 `from`/`to` 且无告警；`computed_from` 允许的 metric→table 提交成功并可读回；table→metric 被 `422` 拒绝、不写正文、拒绝后 `out` 仍为 `[]`；`POST /v1/graph/edges` 的越界追加被拒绝且既有声明不变；CLI `graph edge` 报同一句 `not allowed from node type`。
- [x] 图开关与配置边界（`T06`、`F20`–`F26`）：`AGENTMEM_GRAPH_ENABLED=false` 时 `/v1/graph`、`/v1/graph/node`、`/mcp` 统一 JSON `404`，`/healthz`、`/v1/concepts` 不变；`validate` 覆盖 remote 缺 URL、令牌变量名非法、未知后端、深度/边预算越界，以及禁用图时不要求远程端点但仍校验边界。
- [x] MCP（`H57`–`H60`）：`tools/call` 的 `search_terms` / `get_node` 返回 `content` + `structuredContent`，未知工具返回 `-32602` 且无 `result`，超 4 MiB 请求体返回 `413`。
- [x] 文档修正：`docs/graph.md §10` 的 `AGENTMEM_GRAPH_REMOTE_URL` 示例去掉多余的 `/v1`（客户端自身补 `/v1/graph/*`），并写明端点只写基址；`docs/e2e.md` 同步依赖（`timeout`）、七个档位、用例矩阵与新计数；中英 README 的验收条目补上本体/远程引擎。
- [x] 验收：`make e2e` 185 条全绿（`PASS=185 FAIL=0 SKIP=0`，新增 26 条：`F20`–`F26`、`T01`–`T06`、`E01`–`E09`、`H57`–`H60`）；`make e2e E2E_ARGS='--no-gates'` 为 179 条并记一条 `SKIP G00`。

## 阶段 18 · MCP server（Streamable HTTP + stdio）

目标：把只读 `/mcp` 片段升级为完整 MCP server，一份协议内核同时经 HTTP 与 stdio 暴露，工具面覆盖全部读路径并在显式开关下提供写工具。

- [x] `internal/mcp` 协议内核：JSON-RPC 2.0（单条 + batch ≤ 32）、版本协商（`2025-06-18` / `2025-03-26` / `2024-11-05` 回退）、固定错误码表、会话表（TTL + 容量 + 惰性清扫）、工具注册表与 `Backend` 端口；不 import `service` / `handlers` / `cli`。
- [x] 工具面：13 个只读（图读 8 个 + `query`、`list_concepts`、`read_knowledge`、审计 2 个）常驻；5 个写工具（`put_knowledge`、`put_graph_node`、`append_graph_edge`、`run_computation`、`rebuild_graph_index`）仅在 `AGENTMEM_MCP_WRITE=true` 时登记，调用前逐工具校验 scope，隐藏时按 `-32602 unknown tool` 处理。
- [x] Streamable HTTP（`internal/handlers/mcp_http.go`）：`initialize` 下发 `Mcp-Session-Id`、`MCP-Protocol-Version` 校验、`Accept: text/event-stream` 的 SSE 响应、`GET /mcp` 事件流（15s 心跳、5 分钟上限、`ResponseController` 只解除单连接写超时）、`DELETE /mcp` 关会话；会话缺失/未知 `404` + `-32004`。
- [x] stdio（`internal/cli/mcp.go`）：`agentmem mcp` 逐行 JSON-RPC，`stdout` 只写协议帧、日志走 `stderr`、EOF 退出 0、单行超限回 `-32700` 后继续；身份优先 `--token` / `--token-env` / `AGENTMEM_MCP_TOKEN`，仅在鉴权关闭时回退 `--subject` + `--scopes`，否则拒绝启动。
- [x] 配置：`AGENTMEM_MCP_WRITE`（默认 `false`）、`AGENTMEM_MCP_SESSION_TTL_MS`（60s–24h）、`AGENTMEM_MCP_MAX_SESSIONS`（1–4096）进入封闭白名单与 `Validate()`；`.env.example` 同步；`routePermissions` 增 `GET`/`DELETE /mcp`（均 `knowledge:read`）。
- [x] 测试：新增 `internal/mcp`（协议/工具/会话）、`handlers`（会话、SSE、事件流、版本、写开关）、`cli`（身份解析、stdio 循环、超长行）、`config` 与 `auth` 用例；e2e 新增 `F27`/`F28`、`C43`/`C44`、`H61`–`H67`、`S22`–`S24`，`H52`/`H57`/`W03` 按新工具面与 23 条路由改写。
- [x] 文档：新增 `docs/mcp.md`；`AGENTS.md` 把「`/mcp` 无写工具」改为「默认关闭 + 逐工具 scope」并补 `internal/mcp` 层位；`requirements.md`、`docs/security.md`、`docs/architecture.md`、`docs/graph.md`、`docs/e2e.md`、中英 README、三份发布说明与控制台 API 文档（23 条组合 + 13 语言新增文案）同步。
- [x] 验收：`go test ./...`、`go vet ./...`、`go build ./...`、`make check-boundaries`、`make web-audit`、`bun test`、`make e2e` 全绿；`make e2e` 199 条（`PASS=199 FAIL=0 SKIP=0`）。

## 阶段 19 · 覆盖率门禁与补齐

目标：把「每包语句覆盖率 100%」变成可执行门禁，并补齐 9 个包共 268 条未覆盖语句。

- [x] 门禁：新增 `scripts/coverage`（profile 解析、按包聚合、缺包检测、阈值与退出码、可选排除清单）与自测（100% 覆盖自身）；`make cover` 串起 `go test -covermode=atomic` 与门禁；CI 的 `go` job 在 `go test` 之后执行。
- [x] 数据库层：`internal/meta` 用既有 `sqlmock` 骨架补齐 `postgres_graph.go` / `postgres_exec.go` 的全部错误分支、空集合分支、截断、过滤与 `GraphShortestPath` 委托；`sqlmock` 由 indirect 升为直接依赖，无新增下载。
- [x] 包内补强：handlers（图 handler 失败注入、计算 422 展示门、审计/列举错误、MCP 事件流心跳/寿命/关闭）、mcp（全部 18 个工具的错误与参数边界、batch、版本回退、熵源失败）、cli（10 个图子命令的解析/装配/服务错误、stdio 读写失败、超长行、`consoleMode`）、service（`MCPBackend` 逐方法等值）、okf（schema 预算与畸形条目、解析期属性错误）、graph/router/config 各剩余分支。
- [x] 接缝与死代码：新增 `randRead`、`scanRow`、`encodeNode`、`newRequest`、`parseURL`、`nodeFrom` 与 SSE 间隔变量，删除固定结构的 `json.Marshal` 分支、`encoder.Close` 分支与 `shortestPathByLevel` 的重复 parent 检查；全部登记在 `docs/testing.md`。
- [x] e2e：新增 `G09`（门禁对 50% profile 返回 1）与 `G10`（`make cover` 已接入 Makefile 与 CI），用例 199 → 201。
- [x] 文档：新增 `docs/testing.md`（口径、命令、排除策略、替身理由、接缝清单），同步 `docs/e2e.md`、`AGENTS.md`、`requirements.md`、中英 README 与三份发布说明。
- [x] 验收：`make cover` 全 29 个包 100%（7672/7672 语句）；`go build ./...`、`go vet ./...`、`go test ./...`、`make check-boundaries`、`make e2e`（201 条）全绿。

## 阶段 20 · 门禁自证与文档同步（v5 评估闭环）

目标：把 v5 评估报告里剩余的 4 项 P3 与 1 项 nit 收敛掉——门禁不再有「自身从不被执行」的路径，Web 资产计数不再靠魔数，中英发布说明与命令速查回到同一事实。

- [x] 覆盖率门禁与运行身份解耦：`internal/vcs/git.go`、`internal/okf/bundle.go`、`internal/store/okfstore.go`、`internal/adapter/okf.go`、`internal/meta/file_fake.go` 引入包级可注入接缝（`mkdirAll` / `writeFile` / `stageFile` / `readDir` / `walkDir` / `bundlePut` / `bundleGet` / `renameFile`），默认指向生产实现；「文件写失败」分支不再依赖 DAC，root 与非 root 下均为 28/28 包 100%（本轮终态 7684/7684 语句）。阶段 15 的 `os.Geteuid() == 0` 跳过断言已整体删除，`scripts/coverage` 在 root 下只补一条提示，`docs/testing.md` 登记接缝清单。
- [x] e2e 门禁自证：`scripts/e2e.sh` 的 `G09`/`G10` 移出 `NO_GATES` 的 `else` 分支（两者都是秒级检查），CI 的 `make e2e E2E_ARGS='--no-gates'` 从此也会执行它们——此前摘掉 `make cover` 不会有任何检查报红。
- [x] 去魔数：`W04` 的 Web 离线测试文件数由 `eq 10` 改为下限断言 `ge 10`（新增 `ge` 助手），新增测试文件不再需要同步改脚本；误删仍由 `W05` 的真实 `bun test` 兜住。
- [x] nit：`agentmem mcp` 在缺身份时，若 `.env` 声明了 `AGENTMEM_MCP_TOKEN`，两条报错都追加「该值被故意忽略，请改从进程环境导出」。实现为 `config.MCPConfig.TokenInEnvFile`（`json:"-"`，由 `Load` 从文件值置位，进程环境导出的令牌不置位），值本身仍不进 `Config`。
- [x] 文档同步：三份发布说明（英 / 中 / emoji）的「离线可测性」段落统一为「每包 100% + 接缝注入，root 与非 root 一致」；`docs/e2e.md` 的 `--no-gates` 口径与计数（225 / `--no-gates` 219 行 = `PASS=218` + `SKIP G00`）更新；`docs/testing.md`、中英 README 与 `ci.yml` 注释同步；`task.md` 验收块与 `AGENTS.md` 命令速查补 `make cover`。
- [x] 验收：`go test ./...`、`go vet ./...`、`go build ./...`、`make cover`（全包 100%）、`make e2e`（225 条）与 `make e2e E2E_ARGS='--no-gates'`（219 行）全绿。

## 阶段 21 · v6 评估闭环（F1–F4）

目标：收敛 `agentmem-completeness-assessment.md` 第 7 节的三条建议——唯一 P2 对外行为缺陷、三处文档漂移，以及一条静态防回归约束。

- [x] F1 错误脱敏：`internal/router/decisioner.go` 的 System One 兜底失败改用 `redactError`，`RouteDecision.Reason` 固定为 `fail-closed: fallback error: systemone failed`；客户端与 `/v1/decisions` 审计不再出现端点 URL 与传输错误原文。
- [x] F1 防回归：`internal/router` 新增 AST 静态守卫 `TestRawErrorTextStaysOutOfRouterSources`（含正控），禁止非测试源码用 `.Error()` 拼对外字符串；e2e 新增 `fallback` 档位与 `H83`，同时断言查询响应与决策审计不含 `127.0.0.1` / `v1/systemone`。
- [x] F2：`docs/api.md` §5.1 的 `compute_runtimes` 示例改为实际五 runtime 名单，语义改为「固定名单 + 未配置 sidecar 仍 fail-closed」。
- [x] F3：控制台关闭 + 鉴权开启的 `401 → 404` 顺序同步到 `AGENTS.md`、`requirements.md`、`docs/api.md`、`docs/security.md`、中英 README、三份发布说明与 `.env.example`；`handlers` 新增 `TestConsoleOffKeepsTheDocumentedAuthOrder` 锁定两条路径；`docs/security.md` 与 `.env.example` 过期的「9 条路由」改为 23。
- [x] F4：英文发布说明的「五权限 / 九路由」改为「七权限 / 23 路由」；三份发布说明的接口条补 `docs/api.md`。
- [x] 文档：`docs/e2e.md` 用例矩阵、档位数与计数更新为 226 / `--no-gates` 220 行；`docs/testing.md` 登记静态守卫的覆盖边界。
- [x] 验收：`go vet ./...`、`go test ./...`、`make cover`（全包 100%，7684/7684）、`make validate`、`make e2e`（`PASS=226 FAIL=0 SKIP=0`）与 `make e2e E2E_ARGS='--no-gates'`（`PASS=219 SKIP=1 TOTAL=220`）全绿。

## 阶段 22 · 数据备份与恢复（v0.3.0）

目标：给权威数据（OKF+Git 正文与历史 + 四张结构化元数据表）一套可校验、可迁移、可定时执行的
单文件归档与恢复链路，CLI / HTTP / 控制台三入口共享同一 `service` 用例。

- [x] `internal/meta`：`BackupState` / `BackupStore` 端口；`postgres_backup.go` 只读事务内按确定性顺序导出、写事务内批量 upsert（`Replace` 只清四张表，不碰审计）；`fake_backup.go` 合并/替换对应 map 并保留投影、图与审计，`FileFakeStore` 继续落盘。
- [x] `internal/backup`：固定 v1 格式（manifest 首成员 + `metadata.json` + `bundle.tar`，逐成员 `size`/`sha256`）、临时文件 + `fsync` + `rename` 创建、按 manifest 校验（拒绝重复/未知成员、穿越、链接、超限）、`PlanMerge` / `InstallExact`、保留裁剪与进程内单飞调度器；文件系统与时钟经包级接缝注入，包内 100% 覆盖。
- [x] `store.ApplyResource` 与 `service` 用例：`CreateBackup` / `ListBackups` / `ArchiveFile` / `ImportArchive` / `BackupStatus` / `RestoreBackup`；`create`/`upload`/`restore` 共享单飞；`exact` 换入后重新打开 `okf.Open` 与 `vcs.NewGit`（旧句柄缓存 `.git`），`merge` 走 `OKFStore.Put` 重写正文并只导入 ACL/指纹/游标；端口缺失时启用即 fail closed、关闭时手动备份返回稳定错误。
- [x] 配置与 CLI：`AGENTMEM_BACKUP_ENABLED|INTERVAL_MS|DIR|KEEP` 进闭白名单与边界校验（`dir` 不得位于 `git.root` 内）；`backup` / `backups` / `restore` / `verify-backup` 四条命令，`serve` 在启用时启动 `backup.Scheduler` 并 `defer Stop()`。
- [x] HTTP：五条路由（`GET|POST /v1/backup`、`GET|PUT /v1/backup/archive`、`POST /v1/backup/restore`），读 `audit:read`、写 `migrate:run`；下载/上传/创建/恢复解除该次请求超时；上传 `MaxBytesReader` 4 GiB、非 gzip `415`、超限 `413`、同名/忙 `409`、损坏 `400`、不存在 `404`；错误正文固定，日志只记类型。
- [x] 控制台：`api-backup.js` 五个请求构造 + `views/backup.js` 第 4 视图（状态卡、归档表与下载、立即备份、上传、恢复表单 + 二次确认、报告面板）；13 语文案、端点表 23 → 28、`raw` try-it 说明、`statusGroups` 409/415；下载经 `fetch → Blob` 不把令牌放进 URL；`internal/webui/dist` 重建。
- [x] 文档：新增 `docs/backup.md`；同步 `docs/api.md`、`docs/storage.md`（快照边界表）、`docs/security.md`（28 路由、上传/解压上限、归档路径校验、四条威胁）、`docs/architecture.md`（层位与备份/恢复数据流）、`docs/testing.md`（备份接缝）、`requirements.md` v0.3.0 与 §12、`README*`、三份发布说明与 `.env.example`。
- [x] e2e：`C47`–`C51`、`F29`、`H84`–`H88`、`S28` 全部接入，`docs/e2e.md` 用例矩阵与计数同步；全量 `PASS=238 FAIL=0 SKIP=0`，`--no-gates` 为 232 行（231 pass + `SKIP G00`）。
- [x] 验收：`go test ./...`、`make cover`（29 个包 100%，8916/8916 语句）、`go vet ./...`、`go build`、`make validate`、`make check-boundaries`、`make e2e`（238 条）、`cd web && bun test`（100 条 / 11 文件）、`bun run build`（产物哈希未变）、`bun run audit`（0 命中）全绿。

## 阶段 23 · 发布镜像三仓同步

目标：发布 GitHub Release 时，用仓库根 `Dockerfile` 构建同一镜像并推送到 DockerHub、Quay.io 与 GHCR，每个仓同时提供 release tag 与 `latest`。

- [x] `.github/workflows/release.yml`：触发改为 `release.published` 并加 `concurrency: release`（旧 run 不会晚到覆盖 `latest`）；`packages` / `macos` / `publish` 三个 job 保持不变。
- [x] `image` job 重写：按 `github.event.release.tag_name` 检出，校验 tag 是合法容器 tag；登录 DockerHub / Quay.io / GHCR，用 `docker/build-push-action@v7` 从 `./Dockerfile` 构建 `linux/amd64` 镜像，推送 `ariacompute/agentmem-server`、`quay.io/ariacompute/agentmem-server`、`ghcr.io/ariacompute/agentmem-server` 的 tag+latest，并写入 `org.opencontainers.image.*` 标签。
- [x] 凭证：新增 `DOCKERHUB_USERNAME` / `DOCKERHUB_TOKEN`、`QUAY_USERNAME` / `QUAY_TOKEN`，沿用 `ARIACOMPUTE_TOKEN`；全部只传给 `docker/login-action`，不回显。
- [x] 文档：`SECURITY.md` 与 `docs/security.md` 补三仓 token 与轮换口径；中英 README 补镜像发布位置；`requirements.md` §7 补镜像交付。
- [x] 验收：`python3` 解析 workflow YAML；`docker build -t agentmem:release-check .` 成功，容器 `/healthz` 返回 200；`git diff --check` 干净。三仓实际 push 需在测试 release 上确认（本地无 secrets）。

## 阶段 24 · Web 控制台覆盖率门禁

目标：把「每个包 100%」的同一把尺子用到内嵌控制台，让未测视图与壳层动作无法长期潜伏。

- [x] 门禁：新增 `web/bunfig.toml`（`coverage = true`、`coverageThreshold = 1.0`、`coveragePathIgnorePatterns = ["tests/**"]`），`bun test` 低于 100% 行或函数即退出码 1；CI 的 web job 与本地命令都不需要额外参数。
- [x] 可测性：新增 `web/tests/helpers/dom.mjs`（无依赖假 DOM：安装/还原 `document`/`window`/`fetch`，`FakeNode` 支持 classList、dataset、属性、事件与 `querySelectorAll`）；5 份 copy 表共用的构建逻辑抽成 `web/src/lib/copy/assemble.js`，长度守卫可直接单测。
- [x] 用例：状态 / 文档 / 图谱 / 备份四个视图的正常与异常分支；try-it 面板（token 同步、写确认、网络错误、截断、`performance` 回退）；i18n 无浏览器回退、theme 启动与 OS 媒体查询、状态快照的非鉴权失败；壳层用默认、`?view=graph`、`?view=backup` 三条引导路径覆盖 load / search / select / expand / answer / reindex / save 与备份创建 / 上传 / 下载 / 恢复及失败分支，共 21 个 spec / 157 条用例。
- [x] 删除不可达代码：`main.js` 的 `loadStatus` catch（`loadStatusSnapshot` 用 `allSettled`，不会 reject）与 `views/backup.js` 表格的标量单元格分支；登记在 `docs/testing.md` 第 5 节。
- [x] 文档：`docs/testing.md` 新增第 7 节（口径、用例形态、断言质量）；`requirements.md` 验收线与测试清单、中英 README、`AGENTS.md` 同步。
- [x] 验收：`cd web && bun test` 行/函数 100%（rc=0）；`bun run build` 重建 `internal/webui/dist`；`bun run audit` 0 命中；`make cover` 仍为 29 个包 8916/8916。

## 阶段 25 · e2e 备份面补全

目标：把备份功能里「只有 CLI 列表和调度开关没被黑盒触碰」的两块补齐，让 `backups` 命令、`--keep` 裁剪与
`AGENTMEM_BACKUP_ENABLED=true` 的 `serve` 档位都进验收矩阵。

- [x] CLI：`C52` 覆盖 `backups` 列表（`archives` 与 `status` 字段、`--dir` 覆盖、从未存在的目录返回空列表、未知 flag 退出码 1）；`C53` 用 `backup --out … --keep 2` 连做三次，断言只留最新两份、最旧被裁剪、列表保持新→旧。
- [x] 服务档位：新增第十个档位 `backup-scheduler`（`AGENTMEM_BACKUP_ENABLED=true`、间隔 `60000`、保留 `2`、独立归档目录）与 `H89`，断言状态按配置报告 `scheduled`/`interval_ms`/`keep`、首轮间隔未到 `last` 为 `null` 且无归档，手动创建后归档落在配置目录且 `status.last` 记录成功与字节数。
- [x] 文档：`docs/e2e.md` 用例矩阵（CLI `C01`–`C53`、HTTP `H01`–`H89`）、档位数、排错目录与计数同步为 241 / `--no-gates` 235 行。
- [x] 验收：`./scripts/e2e.sh --no-gates`（`PASS=234 FAIL=0 SKIP=1 TOTAL=235`）与全量 `make e2e`（241 条）全绿；`git diff --check` 干净。

## 阶段 26 · v7 评估收口

目标：关闭 `agentmem-completeness-assessment-v7.md` 的 6 项新发现与 4 条建议，不新增权限码，
不改变 CLI `restore --in` 的路径能力，也不放宽任何 HTTP 入口。

- [x] N1（P2）：`backup.List` 逐条读取归档 manifest，填充 `counts` 与 `git_head`——创建、上传、列表三个消费面对同一份归档给出同一组计数；manifest 不可读时该条按 0 列出、`git_head` 为空并记一条只含错误类型的告警，列表与 `--keep` 裁剪不失败。首成员解析抽成 `readManifestMember`，由 `Open`/`readManifest` 共用，因此「能列出的」与「能打开的」是同一批归档。
- [x] N2（P3）：HTTP `POST /v1/backup/restore` 的 `name` 先过 `backup.ValidName` + `filepath.Base`，在任何磁盘访问之前拒绝非规范名；存在与不存在的绝对路径同答 `400 name must be a canonical archive name`，文件存在性预言机消失。`service.resolveArchive` 的路径分支只留给 CLI `restore --in`（服务层用例与文档均保留该能力）。
- [x] N3（P3）：`.env.example` 的「23 API routes」改为 28（其余 15 处此前已同步）；`web/tests/api-content.test.mjs` 读仓库根 `.env.example` 断言与控制台端点表条数一致，下一轮加路由忘了改 `.env` 会直接红。
- [x] N4（P3）：控制台 `/healthz` 样例的 `compute_runtimes` 改为五 runtime，与 `internal/compute/runtime.go` 的 `RuntimeNames` 和 `docs/api.md` 一致。
- [x] N5（P3）：控制台 `POST /v1/knowledge` 请求样例删除写死的 `"owner": "system"`，服务端按认证主体缺省填充，try-it 首次写入不再吃 `write rejected`。
- [x] N6（nit）：`content_hash` / `contract_hash` / `params_digest` 的样例从 `sha256:placeholder` 改为裸 hex 占位（`docs/api.md` 与控制台各 8 处），与 `okf.Hash` / `meta.DigestBytes` 的真实输出一致。N4/N5/N6 三条均有样例 pin 断言。
- [x] 建议 4：`Create` 经 `freeArchiveName` 选择空闲毫秒（上限 1000 次），时间戳先截断到毫秒再命名，使文件名、manifest `created_at` 与返回的 `Record.CreatedAt` 三者相等；同毫秒创建不再覆盖已有归档。
- [x] 测试：`readManifest` 的打开/非 gzip/空归档/首成员不符/超长/坏 JSON/格式不符七条失败分支，列表读 manifest 与损坏归档回落，handler 非规范名同答，`freeArchiveName` 的 stat 错误与尝试上限，`Create` 同毫秒顺延，均有正反用例；`TestCreateOpenExtractRoundTrip`、`TestBackupCreateListAndStatus`、`TestBackupHealthRoutes` 追加 `counts`/`git_head` 一致断言。
- [x] e2e：`C52` 与 `H84` 断言列表的 `counts.bodies`/`git_head` 等于创建响应；`H88` 增加「存在/缺失绝对路径」两条 `400`。不新增 case ID，矩阵仍为 241 / `--no-gates` 235。
- [x] 文档：`docs/backup.md`（HTTP/CLI 路径分工、manifest 来源、同毫秒顺延）、`docs/api.md` §10.1/§10.5、`requirements.md` §12、`docs/testing.md` web 用例数、`docs/e2e.md` 用例矩阵同步。
- [x] 验收：`go vet ./...`、`make cover`（29 包 **8948/8948** 语句 100%）、`make e2e`（**241** 条全绿）、`cd web && bun test`（**159** 条 / 21 文件，行与函数 100%）、`bun run build` 重建 `internal/webui/dist` 且二次构建逐字节一致、`make validate`、`make check-boundaries`、`make check-trust-store`、`bun run audit`（0 命中）全绿。
- 遗留：路由数仍是「`internal/handlers/http.go` 注释 + 控制台端点表 + `.env.example`」三处人工副本，本轮用 pin 断言锁住后两者；生成式文档需要先给 `internal/handlers` 一张可枚举的路由表，不在本轮做。

## WSL2 Compose 构建代理

- [x] 构建：`Dockerfile` backend 阶段新增 `ARG GOPROXY` / `ENV GOPROXY`，`docker-compose.yml` 传入 `GOPROXY: ${GOPROXY:-https://goproxy.cn,direct}`，避免 WSL2/国内网络访问 `proxy.golang.org` 超时；仍可用环境变量覆盖为官方代理。
- [x] 文档：中英 README 的 `C 生产环境部署` 与 `requirements.md` §6 同步说明默认值与覆盖方式。
- [x] 验收：WSL2 `docker compose build agentmem` 成功（`go mod download` 6.3s），`docker compose up -d` 服务健康，`make e2e` **241/241** 全绿。

## WSL2 Compose PostgreSQL 全量 e2e

- [x] 运行模式：`scripts/e2e.sh` 新增 `--postgres-dsn` 与等价的 `E2E_PG_DSN`（先于 `AGENTMEM_*` 清理读取，读完即 `unset`），所有生成的 `.env` 在真实模式下写入该 DSN；默认仍为空 DSN + file-fake。
- [x] 库隔离：主档位用给定库；restore/merge 档位自动改连同服务器上的 `_restore` / `_merge` 库，避免 exact 恢复的四表 `Replace` 清掉主库里 X01–X03 要读的元数据。H01/H02 改为断言 `postgres=configured`，X04 改为断言无 fake 快照且 CLI 能从 PG 读回 CLI/HTTP 两侧写入的概念。
- [x] 前置条件：真实模式下三个库每次运行前重建，主库写入 `testdata/bundle/references/revenue.sql` 所需的 `orders` fixture（1250 / 2026 / booked）；用例 id 固定，残留 `content_hash` 会让下一轮读到 404。脚本不建库、不删库、不打印 DSN。
- [x] 文档：`docs/e2e.md`（参数、前置 SQL、模式差异）、中英 README、`requirements.md`、`docs/testing.md`、`AGENTS.md` 与 `Makefile` 注释同步；用例数仍为 241。
- [x] 验收：WSL2 先用 `GOPROXY=https://goproxy.cn,direct go mod download` 预填本机 module cache（e2e 自身仍 `GOPROXY=off`）；Compose PostgreSQL 上创建 `agentmem_e2e` / `_restore` / `_merge` 并给主库上述 fixture 后，`E2E_PG_DSN='postgres://…@127.0.0.1:5432/agentmem_e2e?sslmode=prefer' make e2e E2E_ARGS='--keep'` 得到 **PASS=241 FAIL=0 SKIP=0 TOTAL=241 / Result: PASS**。默认离线 `make e2e` 回归同样 **241/241** 全绿；Compose 默认 `agentmem` 库未改动。

## Web 页脚构建标记（tag@commit）

- [x] 构建期：`internal/config` 新增可被 `-X` 覆盖的 `Version` / `Commit`；`Makefile`、Linux/Windows/macOS release 构建、`Dockerfile` 与 compose build args 都传入 release tag 与 7 位 commit，无 git 元数据时回退 `dev@unknown`。
- [x] 运行期：`/healthz` 返回 `version` / `commit`，`status-loader` 截取前 7 位生成 `build`，页脚左下角在无标记时隐藏；API 文档样例与中英 README、`requirements.md` §8 同步。
- [x] 测试：新增 config 打戳守卫、service/handler 健康字段断言、loader 的正常 / 缺 commit / health 失败分支与 shell 页脚渲染断言；`go test ./...`、`make cover`（29 包 **8973/8973** 语句 100%）、`go vet ./...`、`cd web && bun test`（**162** 条，行与函数 100%）、`bun run build` 与 `make build`（戳出 `v1.5.0@cd9a8b9`）全绿。

## 阶段 27 · 备份排他发布与 manifest 缓存（v10 评估轮）

- [x] 发布：`internal/backup` 新增 `publishArchive`——先写临时文件，再用硬链接抢占最终名（原子、`EEXIST` 即冲突），同名归档绝不覆盖；不支持硬链接的文件系统回退到 stat 守卫的 rename，文档写明该回退无法闭合竞态。
- [x] 列表：`GET /v1/backup` 的每条归档按「名称 + 大小 + mtime」缓存 manifest，轮询不再反复打开 gzip；manifest 读不出来时该条 `manifest_unreadable=true`、计数为 0、`git_head` 为空，列表与 `--keep` 裁剪继续可用，控制台显示「不可读」而不是 0。
- [x] 契约：冲突仍是 `409 backup is busy or the archive already exists`；`uploads` 仍是 `application/gzip` + 4 GiB 上限并校验后发布。
- [x] 文档：中英 README、`docs/backup.md`、`docs/api.md` §10、控制台 API 参考（`web/src/lib/api-content.js`）与 `requirements.md` 同步。
- [x] 验收：`go vet ./...`、`make cover`（29 包 **9008/9008** 语句 100%）、`make e2e`（**241/241**）、`cd web && bun test`（**191** 条 / 23 文件，行与函数 100%）、`bun run build` 与 `make validate` / `make check-boundaries` / `make check-trust-store` 全绿。

## 阶段 28 · MCP 拒绝语义与 agenthub 连接器（v11 评估轮，发布 v1.6.0）

- [x] store 哨兵：`internal/store/acl.go` 新增 `store.ErrForbidden` 与 `forbiddenError` 包装器——`errors.Is` 可判定，同时用户可见文案（`store: anonymous write rejected` / `store: write denied for this concept`）、CLI 输出与 REST 契约一字未改。
- [x] MCP 映射：`put_knowledge` 把 ACL / owner 拒绝从参数错误里分出来（当时两者共用 `-32003`，文案分别为 `write denied` / `write rejected`），且拒绝不落盘、不回显 store/OKF 文本。
- [x] e2e：`S29` 覆盖拒绝语义，`S30`–`S33` 用「同 subject 双令牌」覆盖全部 18 个 MCP 工具（图写、图读、审计与计算）；脚本启动时清除继承的 `HTTP_PROXY` / `HTTPS_PROXY` / `ALL_PROXY`（含小写），避免代理把就绪探测与 API 调用带离本机。
- [x] 跨仓：`docs/mcp.md` §8 给出 agenthub 连接器的完整部署要点（`auth_scheme: "bearer"`、`credential_env`、`tool_allowlist`、`egress_allowlist`），字段逐一与 agenthub 的 `MCPConfig` 核对存在。
- [x] 文档：控制台 API 参考同步 MCP 写工具与 `/healthz`，前端 pin 断言三个错误码在 13 种语言的文案表里都存在；`releasenotes.md` / `_cn` / `_emoji` 三件套对齐当前基线。
- [x] 验收：`make cover`（29 包 **9012/9012**）、`make e2e`（**246/246**）、`./scripts/e2e.sh --no-gates`（**239/240**）、`cd web && bun test`（**192** 条 / 23 文件）与 `bun run build`（dist 逐字节一致）全绿。

## 阶段 29 · 拒绝码分离与不变量收口（v12 评估轮）

目标：关闭 `agentmem-completeness-assessment-v11.md` 的 v10 P1/P2 与 v11 P1–P4，不动 v9 N1（`.env.example` 认证姿态）与其余跨轮项。

- [x] v11 P4：ACL / owner 拒绝改用独立 JSON-RPC 码 `-32005 write denied`（`mcp.CodeWriteDenied`），`-32003` 只表示缺 scope。客户端按 `code` 分支即可，不必解析 `message`；`docs/mcp.md` §5/§7、`docs/api.md` §11、`docs/storage.md`、`requirements.md` 与三份发布说明同步，`S29` 与前端样例改断言 `-32005`。
- [x] v10 P1：控制台品牌标记改由 `createElementNS` 逐节点组装（`web/src/lib/dom.js` 的 `svgEl`，SVG 的 class 走 `setAttribute`），`web/src/` 真的不含 innerHTML 一类解析入口；`requirements.md` §8 的口径与实现一致，并新增 `web/tests/security.test.mjs` 对 `web/src/**` 的源码扫描守卫，shell 测试改为断言 SVG 树与属性。
- [x] v10 P2：`backup.ErrNameExhausted` 不再落到裸 `500 internal error`，而是固定文案 `500 no free archive name in the backup directory`；日志仍只记 class 与错误类型，正文不含路径与时间戳。`docs/api.md` §10.2、`docs/backup.md` 同步。
- [x] v11 P1：`.env.example` 的 agenthub 注释从「第二条条目是…」改为祈使句「若要接 agenthub 连接器，请向数组追加第二条…」，与模板里实际只有一条条目的事实对齐。
- [x] v11 P2：`docs/testing.md` 的 web 用例数从 191 改为实测值 **193**（23 个 spec 不变），并注明改动 `web/tests/**` 后要同步。
- [x] v11 P3：补回 v10 / v11 两轮的本文件阶段条目（阶段 27 / 28），并记录本轮（阶段 29）。
- [x] 验收：`go vet ./...`、`go test ./...`、`make cover`（29 包 100%）、`make e2e`（**246/246**）、`cd web && bun test`（**193** 条 / 23 文件，行与函数 100%）、`bun run build`（dist 与源码一致）、`make validate`、`make check-boundaries`、`make check-trust-store`、`bun run audit` 全绿。

## 阶段 30 · v13 未闭合项与本轮发现收口

目标：关闭 `agentmem-completeness-assessment-v13.md` 指定的四项——跨轮 v9 N4 / v12 P1，与本轮 P1 / P2；v9 N1/N2/N3 按既定边界不动。

- [x] v9 N4（P3）：`/healthz` 不再「始终公开精确 commit」。鉴权开启时匿名探针仍拿到健康状态与 `version`，但 `commit` 由 `internal/handlers/http.go` 的 `healthCommitAllowed` 从响应里剥掉；只有携带有效 Bearer 令牌的请求（或无认证的开发/离线部署）能看到该键。无效令牌按匿名处理。`internal/handlers/http_test.go` 新增匿名 / 有效令牌 / 无效令牌三分支，service 层 `Health` 仍返回完整快照。`docs/api.md`、`docs/security.md`、`requirements.md` §8、`AGENTS.md`、控制台 API 样例（`web/src/lib/api-content.js`）与 pin 断言同步。
- [x] v12 P1（P3）：`web/tests/security.test.mjs` 的 DOM sink 扫描从裸词正则改为「先剥离注释与字符串/模板文本（保留 `${…}` 表达式为代码），再匹配真正的属性赋值或方法调用」，每条发现带 `文件:行号`。新增四类 scanner 用例：注释提及、字符串提及不算命中，真实用法（含模板表达式内）按真实行号命中，裸标识符不算命中。
- [x] 本轮 P1（P3）：元素级渲染成果纳入门禁。`web/tests/style.test.mjs` 新增「element-level rendering invariants」：功能文字 ≥11px、失败详情 ≥12px、docs 正文 `max-width: 66ch`、`.table-scroll` 无 border 不套卡片、docs 章节 h2/h3 与页面唯一 h1 连续大纲。`make web-audit` 同时跑 `bun run audit` 与该测试文件；CI 的 `bun test` 也覆盖这组断言。浏览器级实时对比度/间距仍走 `bun run audit:live`，不进 CI。`requirements.md` §8 与 `AGENTS.md` 同步。
- [x] 本轮 P2（nit）：`.env.example` 与 `docs/mcp.md` §8 明确写出模板里只有一条控制台令牌、尚无 agenthub 条目，并给出可直接复制粘贴的第二条完整 JSON 片段（含占位摘要与 `sha256sum` 生成命令）；`make validate` 仍 `status: ok`。
- [x] Web 文档同步：13 语 `web/src/lib/copy/api-copy.js` 的 `epHealthz` 说明补上「鉴权开启时精确 commit 仅对 Bearer 令牌请求返回」，`docs/testing.md` 的 web 用例数 193 → 202 并补记两处新守卫；重建 `internal/webui/dist`（二次构建逐字节一致）。
- [x] 验收：`go vet ./...`、`make cover`、`make e2e`、`cd web && bun test`、`bun run build`、`make validate`、`make check-boundaries`、`make check-trust-store`、`make web-audit` 全绿；`git diff --check` 干净。

## 阶段 31 · 控制台 PC / 移动端双场景自适应

目标：同一套自适应布局同时服务桌面与手机浏览器，修复窄屏顶栏溢出、触控命中区、表格双层滚动与重渲染丢焦点；并把「最近决策需要 Bearer 令牌」提示的本地化固定为门禁。

- [x] 顶栏窄屏两行化：`web/src/style.css` 在 `@media (max-width: 650px)` 覆盖 `--topbar-h: 104px`，`.topbar-inner` 改两行网格，`.tabs` 改四列 grid 平分整行、长标签省略号兜底；`.topbar-actions` 归位第一行；`docs.js` 的 `READING_LINE = 160` 仍落在新顶栏高度之下，锚点滚动改用 `scroll-margin-block-start` 避开 sticky 顶栏。PC 与 651–900px 外观不变。
- [x] 触控与目标排版：≤650px 与 `(pointer: coarse)` 下 `.tab` / `.icon-btn` 达到 `var(--touch-min)` 44px；`web/index.html` 的 viewport 增加 `viewport-fit=cover`，顶栏用 `env(safe-area-inset-*)` 适配刘海屏；`.main` / `.table-wrap` / 粘性详情面板增加 `dvh` 回退，保留 `vh` 声明。
- [x] 消除表格双层滚动：窄屏卡片表格取消内部限高与滚动。容器无法被自身 `@container` 查询样式化，故该重置放在 `@media (max-width: 650px)` 的 `.table-wrap`（`max-block-size: none; overflow: visible`），而非计划初稿写的 `@container` 分支；`@container` 的表格重排与 `data-label` 保持不动。
- [x] 重渲染焦点恢复：`web/src/main.js` 的 `render()` 在 `root.replaceChildren()` 前记录 `document.activeElement?.getAttribute('data-focus-key')`，重建后按 key 找回同一控件并 `focus({ preventScroll: true })`；tab 与 graph 的方向 / 关系类型控件带稳定 key。`web/tests/helpers/dom.mjs` 的假 DOM 补 `[attr]` 选择器与 `activeElement`，`console-shell-actions.test.mjs` 新增切换 tab 后焦点回归的断言。
- [x] i18n 本地化：`decisionsAuth`（状态页 401/403 提示）在 `web/src/lib/copy/shell-copy.js` 的 13 语均有真实译文，渲染路径为 `status-loader.js` 的 `t('shell','decisionsAuth')`，无硬编码中文；`copy-fallback.test.mjs` 新增守卫，禁止非中文语言回退到中文原文或英文。浏览器实测 `?lang=de` / `?lang=ja` 显示对应译文。
- [x] 门禁：`style.test.mjs` 新增三条不变量（44px 命中区、两行顶栏与表格无嵌套滚动、viewport-fit）；覆盖计数 204 → 209 条用例，行与函数仍 100%。
- [x] 文档与产物：中英 README、三份 release notes、`docs/graph.md` 与 `AGENTS.md`、`requirements.md` 同步；重建 `internal/webui/dist`（二次构建逐字节一致）。
- [x] 验收：`cd web && bun test`（209 通过 / 0 失败，100% 覆盖）、`bun run audit`、`bun run build`、`go build ./...` 全绿；Playwright 在 320/375/1280px 实测无横向溢出、tab 高度 44px、桌面顶栏仍 62px，无控制台错误。

## 阶段 32 · v15 / v16 评估项收口

目标：关闭 `agentmem-completeness-assessment-v16.md` 的新发现 v16 N1 / N2 与跨轮未闭合项 v15 N1 / N2，让修复落地到级联、断言、内嵌产物与文档，保持 web 覆盖率 100%、`bun test` 全绿。

- [x] v16 N1（P3）：`web/src/style.css` 把手机 `.table-wrap` 重置（`max-block-size: none; overflow: visible`）移到基线 `.table-wrap` 规则之后的新 `@media (max-width: 650px)` 块，特指度相同但源序更晚，真浏览器与 `finalStyles()` 都判它胜出；`web/tests/style.test.mjs` 的手机断言从文本正则改为 `finalStyles()` 级联解析，元素级渲染断言一律走级联、正则只用于「媒体块存在」这类结构事实。
- [x] v16 N2（P3）：手机断点从 620px 上移到 650px，两行顶栏覆盖 621–650px 空档；`style.test.mjs` 增加断点 ≥650px 的回归断言，防止横向溢出（旧版 621–639px 实测 `scrollWidth=650`）复发。
- [x] v15 N1（P3）：`parseDeclarations()` 把 `font` 简写展开为 `font-size` 长属性（就地追加，保留源序），`finalStyles()` / `entriesFor()` 接受可选 CSS 源；新增合成用例证明后置 `font: 9px/1.4` 会覆盖 `font-size: 11px`，字号下限不再被简写绕过。
- [x] v15 N2（nit）：`web/tests/security.test.mjs` 的 `maskNonCode()` 在反引号分支保留计算键 `` node[`innerHTML`] `` 的键文本，`SINK_USE` 三处计算键定界符纳入反引号；补正例（innerHTML / write / insertAdjacentHTML 的模板字面量计算键）与负例（纯模板文本、`[...]` 数组字面量），仍 0 误报。
- [x] 文档：阶段 31 断点是 650px 同步；`AGENTS.md`、`requirements.md`、中英 `README.md`、`docs/graph.md`、`docs/testing.md` 同步 620→650、表格重置级联、`font` 简写、模板字面量计算键与用例数。
- [x] 产物与验收：`cd web && bun run build` 重建 `internal/webui/dist`；`cd web && bun test` 210 通过 / 0 失败（209 → 210，行与函数仍 100%）；验收命令见文末「验收」小节，追加 `bun test tests/style.test.mjs` / `bun test tests/security.test.mjs` 定向回归。

## 阶段 33 · 状态页提示跟随语言动态切换

目标：修复「最近决策需要 Bearer 令牌」提示只有在刷新页面后才变为正确语言的问题，让状态页两条探针提示在切换语言时随整页重渲染即时更新，且不产生额外抓取。

- [x] 根因：`loadStatusSnapshot()` 在抓取时用 `t()` 把 `decisionsAuth` / `apiError` / `badStatus` 烘成字符串写进 `statusState`；语言切换只触发 `onLangChange(() => render())`，状态里的旧译文未变，只有刷新重新抓取才会更新。
- [x] 状态改机器可读：`status-loader.js` 的 `healthError` / `decisionsError` 改为描述符（`auth` / `badStatus` / `api` + 原文 detail）或 `null`；`readJson()` 抛机器码 `badStatus` 而非译文；服务端原文逐字保留，不在状态中冻结任何文案。`main.js` 的 `statusState` 两个字段改 `null` 初值。
- [x] 渲染时本地化：`status.js` 新增 `noticeText()`，每次 `renderStatus()` 都按当前语言经 `t()` 解析描述符；沿用 `api-errors.js` + `failure-notice.js` 既有的「存码、边缘本地化」模式。
- [x] 回归用例：`views-status.test.mjs` 用同一份描述符分别在 en / de 下渲染并断言两条提示文案变化；新增 `status-lang-switch.test.mjs` 走真实壳层（`?lang=en` + 401 决策探针），断言 `setLang('de')` 后提示即时变德语且抓取次数不变；`status-loader.test.mjs` 断言描述符形状并补网络异常原文用例。全量 213 通过 / 0 失败、行与函数仍 100%。
- [x] 文档与产物：`AGENTS.md`、`requirements.md`、三份 release notes 同步；`make web` 重建 `internal/webui/dist`（二次构建逐字节一致）。

## 验收

```bash
go test ./... -count=1
make cover
go vet ./...
go build -o bin/agentmem ./cmd/agentmem
go run ./cmd/agentmem validate --env .env.example
go run ./cmd/agentmem eval --dataset testdata/eval.jsonl --k 5
make check-boundaries
make check-trust-store
make web-audit
make e2e
cd web && bun test
cd web && bun run build
```

验收条件：以上命令全部成功；不启动 Postgres、不访问网络、不需要密钥；四个插件在离线 mock 下可装配、可写、可查、可启停；`postgres` 计算链路离线可执行且 attestation 失败拒绝展示，四个出向 runtime 经 sidecar 可执行且 `body_digest` 不符时拒绝展示；鉴权矩阵、越权、伪造主体、错误脱敏与限流均有离线用例；系统/镜像 CA bundle 不含 eMudhra 弱证书指纹；13 语言文案完整、端点表与 `http.go` 一致（含 401/403/429）、CSP 哈希自洽、单色守卫通过，web 仍可用任意静态服务器直接托管；`AGENTMEM_CONSOLE_ENABLED=false` 时控制台消失而 API 与 `/healthz` 不变。

真实 Postgres 不在离线验收线内：`postgres-integration` 作业每日定时在临时 `pgvector/pgvector:pg16` service container 上跑 `TestPostgresIntegration`（也可手动 `workflow_dispatch` 触发），覆盖 GORM、版本化迁移、`computation_runs` 与向量 `Scanner/Valuer` 这些 fake 无法证明的路径。
