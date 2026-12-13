# 用户视角黑盒验收（e2e）

`scripts/e2e.sh` 以**最终用户**的方式验证 agentmem：编译出真实的 `cmd/agentmem` 二进制，
用子进程调用 CLI，用 `curl` 访问真实 HTTP 服务。它不 import 任何 `internal/` 包，
不改动生产代码，断言只基于退出码、stdout、HTTP 状态码、响应头与响应体。

```bash
make e2e                                  # 全量（含现有质量门禁），默认离线 fake
make e2e E2E_ARGS='--no-gates'            # 跳过 G02–G08 慢门禁（G09/G10 照常执行）
./scripts/e2e.sh --filter '^H' --keep     # 只报告 HTTP 组并保留临时目录
./scripts/e2e.sh --postgres-dsn 'postgres://user:pass@127.0.0.1:5432/agentmem_e2e?sslmode=prefer'
E2E_PG_DSN='postgres://user:pass@127.0.0.1:5432/agentmem_e2e?sslmode=prefer' make e2e
./scripts/e2e.sh --help
```

## 依赖与离线保证

- 必需：`go`、`curl`、`python3`（含标准库 `json`）、`sed`/`grep`/`awk`/`sha256sum`、
  `timeout`（启动故障关闭用例用它证明进程没有进入监听）。
  不依赖 `jq`、不新增 Go/前端依赖。
- 可选：`bun`（`web/tests` 的离线 `node:test` 套件）、`openssl`（`make check-trust-store`）。
  缺失时对应项记 `SKIP` 并给出原因，**不静默通过**；必需工具缺失则退出码 2。
- 脚本设 `GOPROXY=off`，只用本地 module cache；默认 `AGENTMEM_PG_DSN` 留空启用离线
  file-fake 存储，System One 与 adapter 走确定性 mock。默认全程无 Postgres、无网络、
  无凭据，也不产生真实密钥：bearer 令牌运行时随机生成，配置里只写 SHA-256 摘要。
- 传入 `--postgres-dsn`（或通过 `make` 传 `E2E_PG_DSN`）时，同一套用例改连真实
  PostgreSQL：主档位使用给定数据库，restore/merge 档位使用同服务器上带 `_restore` /
  `_merge` 后缀的独立空库，避免 exact 恢复清掉主库里后续跨进程断言要读的元数据。
  该模式不创建/删除数据库，调用方需先备好三个空库；DSN 不写入日志，用例计数不变。
- 启动前清空继承的 `AGENTMEM_*` 进程环境变量，避免封闭白名单误判；`E2E_PG_DSN`
  专门留在脚本层，读完即 `unset`，不会随子进程环境继续传播。所有配置写入
  `mktemp -d` 下的 `.env` 并通过 `--env` 显式传入。二进制、`testdata/bundle` 副本、
  `meta.fake.json`、响应体与日志都在该临时目录，`trap` 回收后台服务与目录。

### 真实 PostgreSQL 前置条件

用例 id 固定，上一轮残留的 `content_hash` 会让下一轮读到 404，因此**每次运行前**
都要重建主库、`<db>_restore`、`<db>_merge` 三个空库。主库还要有 sanctioned SQL
（`testdata/bundle/references/revenue.sql`）查询的最小 `orders` fixture：

```sql
CREATE TABLE orders (
  order_id bigserial PRIMARY KEY,
  amount numeric NOT NULL,
  placed_at timestamptz NOT NULL,
  status text NOT NULL
);
INSERT INTO orders (amount, placed_at, status)
VALUES (1250, '2026-01-15T00:00:00Z', 'booked');
```

离线 fake 自带确定结果，不需要这张表；真实 PG 下缺表会让 `C17` / `H09` / `S08`
的 `postgres` runtime 返回 502。脚本只连接这三个库，不创建、清空或删除它们。

## 参数与退出码

| 参数 | 作用 |
|---|---|
| `--no-gates` | 跳过第 8 组的 G02–G08（`go vet` / `go test` / `make` 门禁，二进制构建始终执行）；`G09`/`G10` 证明覆盖率门禁自身，**不受此开关影响** |
| `--keep` | 保留临时工作目录，便于查看 `serve-*.log`、`gate-*.log` |
| `--filter REGEX` | 只报告编号匹配用例的结果（底层请求照常执行，便于保持服务状态一致），如 `'^H'`、`'^(C\|S)'` |
| `--postgres-dsn DSN` | 用真实 PostgreSQL 跑完整套件；DSN 必须是带库名的 `postgres://` URL。restore/merge 档位自动改连 `<db>_restore` / `<db>_merge`，三者需预先创建且为空。`E2E_PG_DSN` 等价，适合 `make e2e` |
| `--help` | 显示帮助 |

退出码：`0` 全部通过；`1` 有用例失败；`2` 用法/环境/构建错误。
每条用例打印编号与 `PASS`/`FAIL`/`SKIP`，末尾给出汇总计数。失败信息只含期望与实际
状态码、截断的诊断文本，不回显令牌、正文、DSN 或 SQL。

## 用例矩阵

| 组 | 编号 | 覆盖范围 |
|---|---|---|
| 构建 | `G01` | 离线编译真实二进制 |
| 配置 | `F01`–`F29` | `validate` 正向（基准配置、`.env.example`、缺失文件回退、完整 production、egress 白名单、禁用图不需要远程端点）；故障关闭（未知文件键、未知进程环境键、非法 mode/数值/布尔/ADAPTERS/scope、重复键、畸形行、production 缺 DSN/缺鉴权/`sslmode=disable`、出向端点缺白名单、未实现冲突策略、`graph` 后端缺 URL、令牌变量名非法、未知后端、深度/边预算越界；禁用图仍校验边界；`F27`/`F28` MCP 会话 TTL 与容量越界；`F29` 备份间隔/保留越界与备份目录落在 bundle 内） |
| CLI | `C01`–`C53` | `help`/无参数/未知命令；`put` `query` `migrate`（含 `--dry-run`）`decisions` `concepts` `compute`（含重复 `--param`）`computations` `validate` `eval` 的正常链路；缺参、匿名写入、owner 不匹配、非法 visibility、非法参数、不支持 runtime、坏 JSONL、缺失数据集、`eval --env` 与未知 flag 等异常路径；计算面 sidecar（`C29`–`C32`）：CLI 通道、本地 HTTP 回环通道、sidecar 失败不展示数值且不回显正文、未配置 sidecar 仍 fail-closed；`C33`–`C35` 用 `examples/compute-sidecars` 的参考实现（`SIDECAR_OFFLINE=1`）端到端跑通 `bigquery` / `dbt` / `looker` 三个 runtime；`C36`–`C42` 图写入、边追加、读回、重建与检索/路径；`C43`/`C44` `mcp` stdio 逐行应答与缺身份拒绝启动；`C45`/`C46` stdio 通知不产生输出、未知方法 `-32601`、批处理单行应答；`C47`–`C51` 备份产物与 manifest、`verify-backup` 拒绝篡改、空目标 exact 恢复（含 `.git` 历史）、merge 默认归档赢与 `--dry-run` 不落盘、缺失归档/非法模式/非空 exact 目标；`C52`/`C53` `backups` 列表（状态字段、`--dir` 覆盖、从未存在的目录为空列表、未知 flag、列表 `counts`/`git_head` 与创建响应一致）与 `backup --keep` 裁剪最旧归档、列表保持新→旧 |
| HTTP | `H01`–`H89` | 28 条 method+path 全部端到端（写→读→查询→迁移→决策审计→计算→计算审计→概念列表→健康检查）；405、Content-Type、未知字段、trailing data、畸形 JSON、4 MiB 上限、`top_k`/`limit`/必填字段边界；计算 400/422 且不展示 `display_value`；错误脱敏、安全响应头、JSON 404；二进制托管控制台（`H31` 首页 200 + 页面 CSP、`H36` 哈希资源可长期缓存、`H37`/`H38` 未注册 API 与静态路径仍是 JSON 404、`H39` 写方法 405）；`H68` 关闭 `AGENTMEM_CONSOLE_ENABLED` 后首页与资产为 JSON 404、`/healthz` 与 API 不变；`H40`–`H56` 图写入/读回与 MCP 读路径；`H57`–`H59` MCP `tools/call`（检索、单节点、未知工具）；`H60` MCP 超限请求体 413；`H61`–`H64` Streamable HTTP（版本头缺会话 404、会话签发/使用/DELETE、SSE 响应与事件流）；`H65`/`H66` `read_knowledge` 与 concepts/query/schema 只读工具；`H67` 关闭写开关时写工具按未知工具处理且不落盘；`H69`–`H77` MCP 协议错误面（畸形 JSON `-32700`、未知方法 `-32601`、非法请求 `-32600`、版本头拒绝、批处理顺序与 32 条上限、HTTP 方法 405、无会话 GET/DELETE、工具参数 `-32602`）；`H78`/`H79` 审计的 `concept_id` 过滤与空结果；`H80`/`H81` 图读取必填/越界参数、未知子路径/错误方法/非法方向；`H82` 会话容量上限（`AGENTMEM_MCP_MAX_SESSIONS=1`）拒绝新会话、保留活动会话、DELETE 后释放；`H83` System One 兜底传输错误脱敏（`decision.reason` 与 `/v1/decisions` 审计都不含端点 URL）；`H84`–`H88` 备份状态（列表 `counts`/`git_head` 与创建响应一致）/创建/下载与穿越拒绝/上传媒体类型、校验与同名冲突/恢复 dry-run、输入边界与非规范名拒绝（存在与缺失的路径同答 `400`）；`H89` 启用 `AGENTMEM_BACKUP_ENABLED=true` 的档位按配置报告调度策略（`scheduled`/`interval_ms`/`keep`）、首轮间隔未到不产生归档，手动创建后 `status.last` 记录成功与字节数 |
| 本体 | `T01`–`T06` | 种子 `ontology-schema` 文档被读成类型化 schema（含 snake_case 边定义、无告警）；允许的关系被提交；`computed_from` 反向连接被 422 拒绝且不写正文、拒绝后 `out` 仍为空；`POST /v1/graph/edges` 的越界关系被拒绝且已有声明不变；CLI `graph edge` 报同一句类型错误；`AGENTMEM_GRAPH_ENABLED=false` 时 `/v1/graph`、`/v1/graph/node`、`/mcp` 统一 JSON 404 而 `/healthz`、`/v1/concepts` 正常 |
| 远程引擎 | `E01`–`E14` | `AGENTMEM_GRAPH_BACKEND=remote` 指向本地回环桩：节点/schema/统计/邻域/最短路/检索/可回答性读取经真实 HTTP 被转发（读到的不是本地索引）；引擎侧只收到 bearer 与令牌派生的 `X-Agentmem-Subject`，主体不进查询串；引擎 500 响应中的 DSN 等细节被边界脱敏为固定错误体；写节点与重建被 422 拒绝且既不触达引擎也不落正文；无令牌、端点主机未进白名单时进程在监听前退出；`validate` 侧缺 URL / 令牌变量名非法的故障关闭 |
| 安全 | `S01`–`S33` | 7 个 scope 的权限矩阵（正反向）、公开 `/healthz`、401 + `WWW-Authenticate`、未知令牌、`health:read` 不足、全 scope 令牌；请求体与查询串 `subject` 伪造；私有文档 ACL（owner 可读 / 他人统一 404）；`Origin: null`、跨站未授权/白名单放行；405 在鉴权之后；错误体不回显凭据；`S21` 开启鉴权时控制台仍公开可读；`S22`–`S24` MCP 写开关 + 工具级 scope（写入成功、只读令牌被拒且不落盘、缺 `graph:write` 被拒）；`S25` `/mcp` 在分发前先鉴权；`S26`/`S27` REST 图写需要 `graph:write`、reindex 需要 `migrate:run`；`S28` 备份读取需要 `audit:read`、创建与恢复需要 `migrate:run`；`S29` MCP `put_knowledge` 把 ACL/owner 拒绝与其他请求失败分开（`-32005 write denied` vs `-32602 write rejected`，均不落盘、不回显 store/OKF 文本）；`S30`–`S33` 覆盖 agenthub 连接器式双令牌（同一 subject 共享 private 正文）与全部 18 个 MCP 工具：图写（节点、追加边、重建）、图读（stats、邻域、路径、融合检索、可回答性）及审计/计算（`run_computation`、`list_computations`、`list_decisions`） |
| 限流 | `R01` | 独立低限额档位，突发请求触发 429 及固定错误体 |
| 跨进程 | `X01`–`X05` | 服务停止后 CLI 仍能看到 HTTP 写入的概念、路由审计、计算留痕；离线模式快照合法，真实 PG 模式无 fake 快照且 CLI 能从 PG 读回 CLI/HTTP 写入的概念；OKF 正文落盘 |
| Web | `W01`–`W06` | 自带 CSP、无外链 CDN、API 文档镜像 28 条 method+path、13 语言与 ≥10 个离线测试文件（下限断言，新增测试文件不需改门禁）、`bun test`、`W06` 试调用元数据与 `sessionStorage` 令牌约定 |
| 门禁 | `G02`–`G10` | `go vet`、`go test ./... -count=1`、`go build ./...`、`make validate`、`make check-boundaries`、`make eval`、`make check-trust-store`；`G09` 用一份故意 50% 的 profile 证明覆盖率门禁会失败，`G10` 证明 `make cover` 同时接在 `Makefile` 与 CI。`G09`/`G10` 在 `--no-gates` 下同样执行（否则摘掉 `make cover` 时 CI 仍会全绿） |

不含真实浏览器 UI 自动化。`make web-audit` 不在脚本内执行（impeccable 在 CI 的 `web` job 中按 lockfile 固定版本运行），但 `W02` 之类静态检查仍在离线套件内。

## 实现要点

- 十个服务档位顺序启停：`base`（鉴权关闭、高限额）、`console-off`
  （`AGENTMEM_CONSOLE_ENABLED=false`，纯 API 姿态）、`fallback`（System One 端点指向
  故意不监听的回环端口，验证兜底错误脱敏）、`mcp-cap`
  （`AGENTMEM_MCP_MAX_SESSIONS=1`，验证会话容量上限与释放）、`ontology`（种子本体文档）、
  `graph-off`（`AGENTMEM_GRAPH_ENABLED=false`）、`remote`（远程只读引擎 + 本地回环桩，
  多 scoped 令牌）、`backup-scheduler`（`AGENTMEM_BACKUP_ENABLED=true`，验证调度策略的
  对外状态与手动备份）、`auth`（多 scoped 令牌）、`rate`（低限额）。CLI 写入放在服务启动前，
  因为离线快照在进程启动时加载一次、退出时写回，运行中并发写入会被覆盖；`T05` 例外，
  它只读已存在的声明并在校验阶段失败，因此放在本体档位停止之后。
- 脚本启动时清除继承的 `HTTP_PROXY` / `HTTPS_PROXY` / `ALL_PROXY`（含小写）：所有请求只发往
  `127.0.0.1`，继承代理会让就绪探测和每条 API 调用离开本机甚至超时。
- `GET /healthz` 同样经过限流器，就绪探测会消耗 token；`rate` 档位用 `burst=5`
  并在就绪后立即连发请求，保证 429 可稳定复现。
- 断言基准取自实现本身（`internal/handlers`、`internal/config`、`internal/cli`），
  例如 401 为 `authentication required`、405 为 `method not allowed`、超 4 MiB 返回
  `400 invalid JSON`（不是 413）、类型化关系越界返回 `422 graph request rejected`。
  契约变更时需同步更新本脚本与 `web/src/lib/api-content.js`。
- 出站 sidecar 的 `/put`、`/query`、`/delete` 不是服务端路由，脚本不会误测它们。
- 远程引擎桩（`engine_stub.py`）每次请求只往日志写方法、路径、id、是否带 bearer
  （不写令牌值）、转发的 subject，以及 subject 是否出现在查询串；因此“身份只走头部”、
  “写请求没有触达引擎”这两条不变量是被观测到的，而不是被假设的。
- 真实 PG 模式只替换元数据后端，不改请求顺序与用例编号：`H01` 断言启动日志
  `postgres=configured`、`H02` 断言 `/healthz` 的 `postgres=configured`，`X04` 断言
  不产生 `meta.fake.json` 且 CLI 能读回 CLI/HTTP 两侧写入的概念；其余断言原样执行。
- 用例编号是 `--filter` 与本文矩阵的公开句柄，启动时先扫描脚本自身的 `begin_case`
  字面量；出现重复编号直接以退出码 2 拒绝运行，避免一个编号静默代表两组用例。
- 全量（含门禁）为 246 条：`PASS=246 FAIL=0 SKIP=0`；`--no-gates` 时为 240 行
  （`PASS=239` + 一条 `SKIP G00`；`G09`/`G10` 仍执行；未安装 `bun` 时另有 `SKIP W05`）。

## 排错

```bash
./scripts/e2e.sh --filter '^S' --keep --no-gates
# 输出末尾给出临时目录，其中：
#   serve-*.log      各档位服务启动日志
#   body / headers   最后一次 HTTP 响应
#   cli.out / cli.err 最后一次 CLI 输出
#   base.env / auth.env / rate.env / scheduler.env / restore.env / merge.env / bad-*.env
#   backups/         CLI 备份产物（C47–C53 与 H84–H88 复用同一目录）
#   keep-backups/    C53 的裁剪目标，只保留最新两份
#   scheduler-backups/ H89 启用调度档位按配置写出的归档
#   gate-*.log       门禁输出
```

排查完成后手动 `rm -rf` 该目录即可。
