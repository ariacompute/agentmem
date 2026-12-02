# 架构设计

## 分层

```mermaid
flowchart TB
  CLI["CLI 与 HTTP API"] --> MW["handlers.security 鉴权 权限 限流 Origin"]
  MW --> AUTH["auth 摘要映射与 Principal"]
  AUTH --> SVC["KnowledgeService 用例编排"]
  SVC --> W["写入分流 WriteRouter"]
  SVC --> Q["查询路由 ReadRouter"]
  SVC --> M["迁移对账 Migrator"]
  SVC --> PG["PostgreSQL + GORM 服务端结构化数据"]
  W --> D{"Composite 决策器"}
  Q --> D
  D -->|规则命中| RULE["R1-R7 有序规则表 确定性短路"]
  D -->|模糊| SO["System One HTTP 兜底 / 离线 stub"]
  RULE --> DEC["RouteDecision 理由 置信度 目标"]
  SO --> DEC
  DEC --> EV["决策审计 slog + PG"]
  W -. "GORM 事务" .-> PG
  M -. "迁移游标" .-> PG
  EV --> PG
  W --> OKF["OKF v0.2 Bundle 权威正文"]
  W --> ADP["Adapter 注册表"]
  Q --> OKF
  Q --> ADP
  M --> OKF
  M --> ADP
  OKF --> GIT["go-git 提交 差异 回放 content_hash"]
  GIT -. "commit_sha + content_hash" .-> PG
  ADP --> B1["okf / memory / pgvector"]
  ADP --> B2["四引擎 Go 插件 + 泛型 HTTP/CLI 桥接"]
  OKF --> CMP["compute 契约加载 / 绑定 / attester"]
  CMP --> PG
```

包依赖单向：`auth` / `safepath` / `netsafe` / `webui` 与 `okf` / `meta` / `config`（L0，零内部依赖）→ `vcs` / `adapter` / `bridges` → `plugins`（清单 + 引擎包）→ `router` / `eval` / `compute` / `graph` / `backup` → `mcp` → `service` → `handlers` / `cli` → `cmd/agentmem`。端口定义在消费方，实现注入。`gorm` 只在 `internal/meta` 内出现；`compute.SQLExecutor` 与 `meta.GraphIndex` 都定义在 `meta`（消费方分别是 `compute` 与 `graph`），其 GORM 实现留在 `internal/meta`，避免下层反向 import。`internal/graph` 只依赖 `okf` / `meta` / `netsafe` 三个叶子与半叶子包，不 import `router`（RRF 融合在包内自带，避免同级耦合）。

`internal/backup` 位于 `meta` / `okf` / `safepath` 之上、`service` 之下，只 import 这三者与标准库，不 import `store` / `service` / `handlers`：归档格式与 manifest、创建（临时文件 + `fsync` + `rename`）、校验（成员名/大小/sha256/解压上限）、恢复计划（`PlanMerge` / `InstallExact`）、保留份数裁剪与调度器都在包内，文件系统与时钟经包级接缝注入以便离线测试。`meta.BackupStore` 端口定义在 `meta`，Postgres 与 fake 各自实现；`service` 只负责导出元数据、调用 `backup.Create`、`Replace` 导入与重新打开 OKF/Git 句柄。

`internal/mcp` 是 MCP 的协议内核：JSON-RPC 2.0 编解码与 batch、版本协商、会话表、工具注册表与 `Backend` 端口。它只 import `auth` 与 `graph` / `router` / `compute` / `okf` / `meta` 的类型，不 import `service` / `handlers` / `cli`；`Backend` 端口由 `internal/service/mcp_backend.go` 直接转发现有 service 用例，两个传输（HTTP 在 `handlers`、stdio 在 `cli`）各自只做 I/O，协议与鉴权只有一份实现。

四个叶子包只依赖标准库，因此不产生向上的依赖：

| 包 | 消费方 | 职责 |
|---|---|---|
| `internal/auth` | `handlers` / `cli` | 权限常量、`Principal`、令牌 SHA-256 摘要映射、context 注入与读取 |
| `internal/safepath` | `okf` / `vcs` | 相对路径校验、`Clean` + `EvalSymlinks` + root 包含性判定 |
| `internal/netsafe` | `bridges` / `router` | 出向端点 scheme/host 白名单校验与逐跳重定向复检 |
| `internal/webui` | `handlers` / `cli` | `//go:embed` 内嵌的控制台产物、只读静态服务、页面级 CSP（启动时对首页内联脚本现算摘要） |

控制台与 API 共用同一个监听端口：`handlers.NewHandler` 注册 28 条 API 路由（9 条知识/路由/计算 + 11 条 `/v1/graph*` + 5 条 `/v1/backup*` + `POST` / `GET` / `DELETE /mcp`）与 `/v1/` 的 JSON 404 兜底后，把 `/` 交给 `webui.Handler`（`GET`/`HEAD` 只读，其余方法 405）。`handlers.Console` 端口定义在消费方，`webui` 因此不需要认识 `handlers`。页面与资源是匿名可读的公开前缀，其余路径仍走鉴权与权限矩阵。

`config` 包不引入第三方 dotenv 依赖：`.env` 由标准库解析。加载顺序为 `Default()` → `.env`（`--env` / `AGENTMEM_ENV_FILE` 指定路径）→ 进程环境变量 → `Validate()`。封闭的 `AGENTMEM_*` 键白名单（同时覆盖进程环境中出现的未知 `AGENTMEM_*` 键）让未知键、非法数值、非法 `AGENTMEM_ADAPTERS` JSON 全部 fail closed；`POSTGRES_*` 等非前缀键留给 Docker Compose。`.env` 不进镜像，Compose 用 `env_file` 与 `${...}` 插值读取同一文件。

## 信任边界

身份只在 Handler 边界建立一次。`handlers.security` 中间件依次做 panic 恢复、安全响应头、单进程限流与 Origin 校验，然后解析 `Authorization: Bearer`，由 `auth.Authenticator` 以 SHA-256 摘要 + `crypto/subtle` 常量时间比较得到 `Principal` 并注入 `context`。Handler 从 context 取主体、按权限矩阵判定后，才把**主体字符串**交给 `service` / `router` / `meta` / `store`；底层沿用既有的 `subject string` 签名，但已没有任何请求自报身份的入口（请求体与查询串里的 `subject` 一律忽略）。

因此：仅经 Handler 的流量被视为可信；CLI 属于本地可信操作，`AGENTMEM_AUTH_ENABLED=false` 时使用 `AGENTMEM_ACL_DEFAULT_OWNER` 作为本地主体。`agentmem mcp` 是 CLI 中唯一有 Bearer 通道的子命令：它可以用 `--token` 换出与 HTTP 相同的 `Principal`，或在鉴权关闭时用 `--subject` + `--scopes` 显式声明，两者都没有就拒绝启动。对外错误只保留固定分类文案与稳定状态码，内部 `slog` 仅记录错误类型（`%T`），不记录正文、DSN、SQL 参数或外部进程 stderr。权限矩阵、令牌轮换与威胁模型见 [security.md](security.md)。

## 计算数据流

1. `POST /v1/computations` / CLI `compute` 进入 `compute.Service.Run`。
2. `LoadContract` 从 OKF+Git 读取受批准计算体（`.sql` 资源或正文内联块），计算 `contract_hash`。
3. `Bind` 只接受声明参数值，`:name` 转为 `$N` 并生成 `params_digest`；任何计算体改写被拒。
4. `RuntimeRegistry` 选择 runtime；`postgres` 通过 `meta.SQLExecutor` 只读参数化执行，其余四个通过 `AGENTMEM_COMPUTE_SIDECARS` 声明的出向 sidecar（`http` / `cli`）执行，未配置时返回 `Unsupported`。
5. executor 产出 `Receipt`；确定性 Go `Attester` 校验 SQL provenance 与展示值 fidelity。
6. 成功才返回 `display_value`；失败一律 `display_allowed=false`，并把 verdict 写入 `computation_runs`。详见 [computations.md](computations.md)。

## 写入数据流

1. `WriteRouter.Put` 补齐 ACL 扩展字段，抽取特征（类型、体量、结构化度、权威/敏感、是否已有权威概念）。
2. `Composite` 先裁剪 eligible 集合，再按 `R1`–`R7` 顺序短路；仅模糊样本走 System One。
3. 审计决策（`slog` + PostgreSQL `decisions` 表）。
4. 若目标含 `okf`：`OKFStore.Put` 先写正文（原子写 + 增量 `index.md` + `log.md`），`go-git` 单次提交，再以 GORM 事务/upsert 记录 `content_hash` + `commit_sha` + ACL。
5. 对每个 RAG 目标执行幂等投影并记录 `projections` 状态与 embedding 指纹。
6. 投影失败**不回滚**正文，记为 `failed`，由迁移补偿。
7. 若目标不含 `okf`（projection-only）：只写 RAG 与元数据（`status=projection-only`），Git 不产生正文。

## 读取数据流

1. `ReadRouter.Query` 按查询形态分类（definition / exploratory / aggregate / general）并路由。
2. 选中的通道在 `context.WithTimeout` 下**并发**执行，总延迟取 max 而非 sum；错误按通道记录，不静默吞掉。
3. `mergeHits` 按 ConceptID 去重，canonical 通道优先；同一概念在外部通道出现不同摘要时记录 `Conflict`，不覆盖。
4. 结果经 `MetaStore.CheckACL` 过滤后返回，保留 `Source` 与 `Citation`。

## 图数据流

写入：`PUT /v1/graph/node`（或 CLI `graph put`）→ `okf.Document.SetGraph`（预算校验）→ `graph.ValidateDecl` 按本体判定（已声明类型连错 → `422`，其余只记告警）→ `store.PutAs`（Git 提交 + `concepts_meta`）→ `graph.Sync` 写邻接索引。索引同步失败只记告警，不回滚正文，由重建或读路径惰性修复。

读取：`meta.GraphIndex` 取行 → 比对 `graph_nodes.content_hash` 与 `concepts_meta.content_hash`，不一致就按单文档重建该节点 → `CheckACL` 过滤 → 视图。邻居与最短路径走 PG 递归 CTE，一次查询完成、无 N+1，深度与行数在 SQL 侧封顶。详见 [graph.md](graph.md)。

## 迁移数据流

- `canonical_to_rag`：按 `content_hash` 与 `Fingerprint` 对账，缺失/漂移的投影重建。
- `rag_to_canonical`：从投影侧审计，孤儿（无正文）删除并标记 `stale`，漂移标记待重建。
- 游标写入 `migration_cursors`，支持 `dry-run`、`limit` 分批与断点续跑；`dry-run` 不写投影也不推进游标。

## 备份与恢复数据流

备份：`POST /v1/backup` / CLI `backup` → `KnowledgeService.CreateBackup`（进程内单飞）→
`meta.BackupStore.ExportBackup` 在只读事务内导出四张表 → `backup.Create` 在 `AGENTMEM_BACKUP_DIR`
内建临时文件，写入 `metadata.json` 与 `bundle.tar`（含 `.git`），按内容算 `size`/`sha256`，
再写外层 `tar.gz` 的 manifest 并 `fsync` + 同目录 `rename` 发布 → `backup.Prune` 按名称倒序保留
`keep` 份 → 更新内存中的 `last.at/status/bytes`。定时备份由 `serve` 启动的 `backup.Scheduler`
驱动同一条用例；它只注入 `after` 与 `run`，单飞冲突记 info、失败记 warn，不触碰 HTTP 服务。

恢复：`POST /v1/backup/restore` / CLI `restore` → `backup.Open` 校验 manifest 与成员 →
`auto` 依据目标正文/元数据是否为空选择模式：

- `exact`：`ExtractBundle` 解到目标同级临时目录 → `InstallExact` 原子换入（失败回滚旧目录）→
  重新 `okf.Open` 与 `vcs.NewGit` 替换缓存了旧 `.git` 的句柄 → `ImportBackup(Replace:true)` →
  逐概念比对 `content_hash`（不一致计入 `mismatched`）→ 若图已装配则 `GraphProjector.Rebuild`。
- `merge`：`PlanMerge` 按 `content_hash` 产出 apply/skip/fail → 正文经 `OKFStore.Put` 重写
  （重新序列化、单次提交、重建索引/日志）→ 资源经 `ApplyResource` → 只导入 ACL/指纹/游标。

投影与审计不在归档内：恢复后 `migrate` / `graph reindex` 补齐 RAG 与图索引；`decisions` 与
`computation_runs` 保留目标实例自身流水。详见 [backup.md](backup.md)。

## 评测口径（重要）

参考项目口径不一致，本实现显式区分：

| 指标 | 定义 | 对齐 |
|---|---|---|
| `Recall@k` | 覆盖率 \\(\|top-k \cap relevant\| / \|relevant\|\\) | DeepTutor `kb eval`、track_a 报表 |
| `HitRate@k` | 二值：top-k 是否出现任一相关文档 | `memo/benches` |

另外提供 `Precision@k`、`nDCG@k`（二值增益）、`MRR`、`MAP`，全部为纯函数，无 LLM 裁判。路由侧提供 `EvaluateRouting`（目标集合精确匹配 / precision / recall）。

## 性能与边界

- OKF Put/Get 按 Concept ID 直接定位文件，O(1)；`index.md` 只重生成受影响目录。
- 元数据查询走 `content_hash` / `concept_id` / `projection_status` 索引；批量写入使用 GORM 事务 + `clause.OnConflict`。
- 规则判定 O(规则数)，System One 缓存命中 O(1)。
- 内存适配器检索 O(N·d)，仅为小规模基线；大数据量引导到 pgvector HNSW。
- 双写窗口由「主干先提交 + 投影幂等 + 迁移对账」收敛，不引入分布式事务。
