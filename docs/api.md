# AgentMem HTTP API 参考

本文是 AgentMem 的 HTTP 接口契约：同一个监听端口上提供 28 条方法+路径组合、内嵌控制台与
`/mcp` 传输。源码位置与权威顺序如下：

| 内容 | 权威位置 |
|---|---|
| 路由注册与方法分派 | `internal/handlers/http.go` |
| 权限矩阵 | `internal/handlers/security.go` 的 `routePermissions` |
| 请求/响应结构 | `internal/handlers`、`internal/service`、`internal/router`、`internal/graph`、`internal/meta` |
| 控制台端点表 | `web/src/lib/api-content.js`（与本文同一批组合） |

`web/tests/api-content.test.mjs` 把 28 条方法+路径逐条钉住，服务端新增或改名路由而控制台没跟上
会直接失败。MCP 协议细节见 [mcp.md](./mcp.md)，身份与威胁模型见 [security.md](./security.md)，
计算契约见 [computations.md](./computations.md)，图语义见 [graph.md](./graph.md)，
备份与恢复见 [backup.md](./backup.md)。

**目录**

- [1. 端点总表](#1-端点总表)
- [2. 约定](#2-约定)
- [3. 身份与授权](#3-身份与授权)
- [4. 错误模型](#4-错误模型)
- [5. 系统端点](#5-系统端点)
- [6. 知识读写](#6-知识读写)
- [7. 查询、对账与审计](#7-查询对账与审计)
- [8. 受批准计算](#8-受批准计算)
- [9. 知识图谱](#9-知识图谱)
- [10. 备份与恢复](#10-备份与恢复)
- [11. MCP 传输](#11-mcp-传输)
- [12. 环境变量（影响 HTTP 面）](#12-环境变量影响-http-面)
- [13. 快速上手](#13-快速上手)
- [14. 兼容性与变更规则](#14-兼容性与变更规则)

## 1. 端点总表

| 方法 | 路径 | 权限 | 用途 |
|---|---|---|---|
| `GET` | `/healthz` | 公开 | 各适配器、插件、存储与图的健康状态 |
| `POST` | `/v1/knowledge` | `knowledge:write` | 路由写入（创建或覆盖一个概念） |
| `GET` | `/v1/knowledge?id=` | `knowledge:read` | 带 ACL 的权威正文读取 |
| `POST` | `/v1/query` | `knowledge:read` | 路由查询与双路合并 |
| `POST` | `/v1/migrate` | `migrate:run` | 权威正文与 RAG 投影的增量对账 |
| `GET` | `/v1/decisions` | `audit:read` | 路由决策审计（最新在前） |
| `GET` | `/v1/concepts` | `knowledge:read` | 权威概念 ID 列表 |
| `POST` | `/v1/computations` | `compute:run` | 执行并验证受批准计算 |
| `GET` | `/v1/computations` | `audit:read` | 计算 verdict 审计（最新在前） |
| `GET` | `/v1/graph` | `knowledge:read` | 图规模、按类型计数与陈旧数量 |
| `GET` | `/v1/graph/node?id=` | `knowledge:read` | 节点详情：血缘、属性、双向关系与告警 |
| `PUT` | `/v1/graph/node` | `graph:write` | 新建或更新节点声明 |
| `GET` | `/v1/graph/neighbors` | `knowledge:read` | 有界邻域展开 |
| `GET` | `/v1/graph/path` | `knowledge:read` | 最短可读路径 |
| `GET` | `/v1/graph/search` | `knowledge:read` | 按关键词检索节点 |
| `GET` | `/v1/graph/schema` | `knowledge:read` | 合并后的类型化本体与告警 |
| `POST` | `/v1/graph/answerability` | `knowledge:read` | 覆盖率、结论与具体缺口 |
| `POST` | `/v1/graph/retrieve` | `knowledge:read` | 文本与图邻域的 RRF 融合检索 |
| `POST` | `/v1/graph/index` | `migrate:run` | 从 Git 重建图投影 |
| `POST` | `/v1/graph/edges` | `graph:write` | 追加声明关系 |
| `POST` | `/mcp` | `knowledge:read` | MCP JSON-RPC 传输（Streamable HTTP） |
| `GET` | `/mcp` | `knowledge:read` | 为会话打开事件流 |
| `DELETE` | `/mcp` | `knowledge:read` | 关闭会话与事件流（`204`） |
| `GET` | `/v1/backup` | `audit:read` | 备份调度状态、最近一次结果与归档列表 |
| `POST` | `/v1/backup` | `migrate:run` | 立即生成一个归档（`201`） |
| `GET` | `/v1/backup/archive?name=` | `audit:read` | 按规范名称下载归档 |
| `PUT` | `/v1/backup/archive?name=` | `migrate:run` | 原始 `application/gzip` 上传 |
| `POST` | `/v1/backup/restore` | `migrate:run` | 按模式/冲突策略恢复归档 |

另有两条匿名可读的控制台路径（不在 28 条之内）：`GET /` 与 `GET /assets/*`，见第 5 节。

`health:read` 是保留的权限名，当前没有任何路由要求它；`GET /healthz` 始终公开。

## 2. 约定

### 2.1 基址与端口

- 默认监听 `127.0.0.1:8080`，由 `AGENTMEM_ADDR` 覆盖；容器内通常是 `0.0.0.0:8080`。
- API、`/healthz`、`/mcp` 与控制台共用**同一个监听器**，没有独立的版本前缀或子域名。
- 路径大小写敏感；除 `/healthz` 外全部带 `/v1` 前缀，`/mcp` 是协议入口而非 `/v1` 资源。
- 没有 API 版本协商头。`/v1` 前缀本身就是契约边界，见第 14 节。

### 2.2 请求体

| 约定 | 行为 |
|---|---|
| `Content-Type` | 需要解码 JSON 的端点要求 `application/json`（允许 `charset` 等参数），否则 `400 Content-Type must be application/json` |
| 大小上限 | 4 MiB（4 194 304 字节）。解码端点超限表现为 `400 invalid JSON`；`/mcp` 单独返回 `413 request body is too large`；备份上传是原始字节流，上限 4 GiB 且超限为 `413`（见第 10 节） |
| 未知字段 | **拒绝**：`DisallowUnknownFields`，多余字段一律 `400 invalid JSON` |
| 尾随数据 | 第一个 JSON 值之后还有内容时 `400 unexpected trailing data` |
| 数值 | 以 `json.Number` 解码，不经过 `float64`，大整数不会被静默取整 |
| 身份字段 | 从不采信：请求体里的 `subject` 是未知字段（`400 invalid JSON`），查询串里的 `subject` 被忽略；主体只来自 `Authorization` |

无请求体的端点（全部 `GET`/`DELETE`，以及 `POST /v1/graph/index`）不检查 `Content-Type`，
`POST /v1/graph/index` 即使带 body 也完全忽略；`POST /mcp` 直接读原始字节交给 JSON-RPC 解析，
同样不检查 `Content-Type`。

### 2.3 响应

- 一律 `application/json; charset=utf-8`，除 `GET /mcp` 与协商了 SSE 的 `POST /mcp`
  （`text/event-stream`）、`GET /v1/backup/archive`（`application/gzip`）。
- 每个 JSON 响应都带：

```
Cache-Control: no-store
Content-Security-Policy: default-src 'none'; frame-ancestors 'none'; base-uri 'none'
X-Content-Type-Options: nosniff
X-Frame-Options: DENY
Referrer-Policy: no-referrer
```

- **不返回 CORS 响应头**。跨源浏览器访问需要同源反向代理。
- 没有统一分页信封：列表端点直接返回 JSON 数组，用 `limit` 截断（默认 20，范围 1–1000；
  图检索类端点的上限是 200，见第 9 节）。

### 2.4 中间件顺序

每个请求依次经过：panic 恢复 → 安全响应头 → 限流 → `Origin` 校验 → 身份认证 →
路由级权限 → 业务处理。

因此：

- 未带令牌的未知路径在开启鉴权时先得到 `401`，通过鉴权后才落到 `404`；
- 对已知路径用错方法，未带令牌同样是 `401`，不是 `405`；
- 限流与 `Origin` 拒绝发生在认证之前，`/healthz` 也受这两条约束。

限流是单进程内存令牌桶，按 `RemoteAddr` 的主机计：`AGENTMEM_RATE_RPS`（默认 20）与
`AGENTMEM_RATE_BURST`（默认 40）。超限返回 `429 {"error":"rate limit exceeded"}`，
**不带 `Retry-After`**。多实例部署需要网关统一限流，见 [security.md](./security.md)。

`Origin` 为空时放行；与请求 `Host` 同源时放行；其余必须精确命中 `AGENTMEM_ALLOWED_ORIGINS`
（scheme+host+port，不接受带路径的条目），否则 `403 {"error":"origin not allowed"}`。
`Origin: null` 一律拒绝。

## 3. 身份与授权

开启 `AGENTMEM_AUTH_ENABLED=true` 后，除公开路径外的每条路由都需要：

```
Authorization: Bearer <token>
```

- 令牌在配置里只以 SHA-256 十六进制摘要出现（`AGENTMEM_AUTH_TOKENS`），比较为常量时间。
- 缺少头、不是 `Bearer <token>` 形式、令牌未知：`401 authentication required`，
  并带 `WWW-Authenticate: Bearer realm="agentmem"`。
- 令牌有效但缺所需权限：`403 permission denied`。
- 关闭鉴权时，本地主体取 `AGENTMEM_ACL_DEFAULT_OWNER`（默认 `system`）并持有全部权限。
- 令牌是静态的：轮换需改 `.env` 并重启，没有热加载与吊销接口。

### 3.1 权限矩阵

| 作用域 | 路由 |
|---|---|
| 公开 | `GET /healthz`、`GET /`、`GET /assets/*` |
| `knowledge:read` | `GET /v1/knowledge`、`POST /v1/query`、`GET /v1/concepts`、全部 `GET /v1/graph*`、`POST /v1/graph/answerability`、`POST /v1/graph/retrieve`、`POST`/`GET`/`DELETE /mcp` |
| `knowledge:write` | `POST /v1/knowledge` |
| `migrate:run` | `POST /v1/migrate`、`POST /v1/graph/index`、`POST /v1/backup`、`PUT /v1/backup/archive`、`POST /v1/backup/restore` |
| `audit:read` | `GET /v1/decisions`、`GET /v1/computations`、`GET /v1/backup`、`GET /v1/backup/archive` |
| `compute:run` | `POST /v1/computations` |
| `graph:write` | `PUT /v1/graph/node`、`POST /v1/graph/edges` |

图读取复用 `knowledge:read`：能读正文就能读正文声明的边；写入口单列 `graph:write`，
只读检索 Agent 无法经图接口改写知识。图重建归 `migrate:run`，因为它只重建投影、不产生新知识。
备份读端点复用 `audit:read`（归档列表不读正文），创建/上传/恢复归 `migrate:run`；
不新增权限码。
`/mcp` 的读写分离发生在**工具级**：三个传输方法只要 `knowledge:read`，每个工具再校验自己的
scope，见 [mcp.md](./mcp.md)。

### 3.2 文档级 ACL

`POST /v1/knowledge` 的两个可选字段决定行级访问：

| 字段 | 取值 | 缺省 |
|---|---|---|
| `document.visibility` | `private` / `team` / `public` | `AGENTMEM_ACL_DEFAULT_VISIBILITY`（默认 `private`） |
| `document.owner` | 主体字符串 | 当前认证主体 |

- 请求**不能**铸造归属他人的文档：`owner` 非空且与认证主体不一致时写入被拒（`400 write rejected`）。
- 覆盖已有文档要求主体是它的 owner（`owner` 为空的旧文档仍可写），否则同样 `400 write rejected`。
- 读取被拒与文档不存在返回**同一个** `404 document not found or access denied`，无法探测私有
  文档是否存在；`acl` 表中的显式授权优先于默认可见性。
- 审计端点（`/v1/decisions`、`/v1/computations`）不做文档级 ACL，由 `audit:read` 整体授权。

## 4. 错误模型

失败响应统一为一个对象，`error` 是固定分类字符串，不含底层 SQL、DSN、驱动信息或外部 stderr：

```json
{"error": "document not found or access denied"}
```

| 状态 | 触发条件 | `error` 文案 |
|---|---|---|
| `400` | `Content-Type` 不是 JSON | `Content-Type must be application/json` |
| `400` | JSON 语法错误、未知字段、超过 4 MiB | `invalid JSON` |
| `400` | 第一个值之后还有数据 | `unexpected trailing data` |
| `400` | 必填字段缺失 | `id is required` / `query is empty` / `concept_id is required` / `concept_id and document.type are required` / `concept_id and edges are required` / `from is required` / `from and to are required` / `question is required` / `name is required` |
| `400` | 数值越界 | `top_k is out of range` / `limit is out of range` / `numeric parameter is out of range` |
| `400` | 方向取值非法 | `direction must be out, in or both` |
| `400` | 写入被 ACL / 校验拒绝 | `write rejected` |
| `400` | 迁移参数或目标非法 | `migration rejected` |
| `400` | 备份名不是规范形状（下载/上传/恢复） | `name must be a canonical archive name` |
| `400` | 计算契约或参数非法 | `computation rejected`（附 `envelope`） |
| `401` | 缺少或未知令牌 | `authentication required` |
| `403` | 缺少权限；`Origin` 不被允许 | `permission denied` / `origin not allowed` |
| `404` | 文档不存在或无权读取 | `document not found or access denied` |
| `404` | 图节点不可见、图已禁用、未知路径 | `node not found or access denied` / `not found` |
| `404` | 备份归档不存在 | `archive not found` |
| `405` | 已知路径使用了不支持的方法 | `method not allowed` |
| `409` | 备份单飞被占用、同名归档已存在或目标毫秒被并发占用 | `backup is busy or the archive already exists` |
| `413` | `/mcp` 请求体超过 4 MiB | `request body is too large` |
| `413` | 备份上传或解压超过上限 | `archive exceeds the upload or extraction limit` |
| `415` | 备份上传不是 `application/gzip` | `Content-Type must be application/gzip` |
| `422` | 图声明非法（类型不匹配、空 `node_type` 等） | `graph request rejected` |
| `422` | 计算未验证通过或 runtime 未配置 | 计算 envelope（无 `display_value`） |
| `429` | 超出每客户端令牌桶 | `rate limit exceeded` |
| `500` | 未预期的内部故障、panic | `internal error` |
| `500` | 归档名搜索窗口内没有空闲毫秒 | `no free archive name in the backup directory` |
| `502` | 计算执行器故障 | `computation rejected`（附 `envelope`） |

`405` 默认**不带** `Allow` 头，唯一例外是 `/mcp`（`Allow: GET, POST, DELETE`）。
`GET /v1/graph*` 与 `/mcp` 在 `AGENTMEM_GRAPH_ENABLED=false` 时一律 JSON `404 not found`，
该判断在鉴权之后，不改变 `401` 先于 `404` 的顺序。

## 5. 系统端点

### 5.1 `GET /healthz`

公开，不要求令牌；仍受限流与 `Origin` 校验。响应是键值对象，值全部为字符串。精确构建 revision 属于构建指纹，匿名探针**看不到 `commit`**；只有携带有效 Bearer 令牌时该键才出现（无认证的开发/离线部署除外）：

```json
{
  "status": "ok",
  "version": "v1.6.0",
  "postgres": "fake (offline)",
  "compute_runtimes": "bigquery,dbt,looker,postgres,python",
  "graph": "builtin",
  "adapter:okf": "ok",
  "adapter:memory": "ok"
}
```

| 键 | 取值 |
|---|---|
| `status` | `ok`；任一适配器不健康时为 `degraded` |
| `version` | 构建期注入的 release tag（保留 `v` 前缀）；未打戳为 `dev` |
| `commit` | 构建期注入的 7 位 revision；仅在携带有效 Bearer 令牌（或认证关闭时）出现，未打戳为 `unknown`，页面读取时再截前 7 位 |
| `postgres` | `configured`（配置了 DSN）或 `fake (offline)` |
| `compute_runtimes` | 五个受支持 runtime 的固定名单（按名称排序），逗号分隔；未配置 sidecar 的出向 runtime 仍在列，执行时 fail-closed（`Unsupported`） |
| `graph` | `builtin` / `remote`；未启用为 `disabled`，装配失败为 `unavailable` |
| `adapter:<name>` | 每个已启用适配器的 `ok` / `unhealthy` |

适配器错误只进服务端日志（只记错误类型），响应不包含 URL、DSN 或子进程输出。
方法不是 `GET`（包括 `HEAD`）时 `405`。

### 5.2 内嵌控制台

| 路径 | 方法 | 说明 |
|---|---|---|
| `/` | `GET`、`HEAD` | 控制台页面，`Cache-Control: no-cache` |
| `/assets/*` | `GET`、`HEAD` | 带内容哈希的静态资源，`Cache-Control: public, max-age=31536000, immutable` |

两条都是匿名可读白名单（`handlers.Console.Public` 的封闭清单）；页面用更宽的 CSP，其余安全头相同。
`AGENTMEM_CONSOLE_ENABLED=false` 时这两条与未知路径一样返回 JSON `404 not found`；
鉴权开启时，未带令牌的请求按 §2.4 的中间件顺序先得到 `401`，通过鉴权后才落到 `404`。
其余 API 路由、权限矩阵与 `/healthz` 完全不变，即纯 API 部署。

## 6. 知识读写

### 6.1 `POST /v1/knowledge`

需要 `knowledge:write`。请求体：

| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| `concept_id` | string | 是 | 概念 ID，须通过 OKF ID 校验（如 `concepts/example`） |
| `document.type` | string | 是 | OKF 类型；只有 `type` 是解析期的硬性要求 |
| `document.title` | string | 否 | 标题 |
| `document.description` | string | 否 | 摘要 |
| `document.body` | string | 否 | 正文（Markdown） |
| `document.tags` | string[] | 否 | 标签 |
| `document.visibility` | string | 否 | `private` / `team` / `public`，缺省取配置 |
| `document.owner` | string | 否 | 缺省为认证主体；不得指向他人 |

```json
{
  "concept_id": "concepts/example",
  "document": {
    "type": "Concept",
    "title": "Example",
    "description": "placeholder",
    "body": "placeholder text",
    "tags": ["example"],
    "visibility": "private"
  }
}
```

成功 `200`：

```json
{
  "concept_id": "concepts/example",
  "content_hash": "0123456789abcdef",
  "commit_sha": "0abcdef",
  "decision": {
    "targets": ["okf"],
    "reason": "authoritative",
    "rule_id": "R1",
    "confidence": 1,
    "source": "rule"
  },
  "projections": [{ "target": "memory", "status": "synced" }],
  "unchanged": false
}
```

- `decision` 是写路由的决定（目标、规则、置信度、来源）；规则永远先于 System One。
- `projections` 逐目标报告 `synced` / `failed` 等状态；投影失败**不回滚**正文，只在
  `error` 字段说明，正文在 Git 中仍然成功落地。
- 内容哈希未变且文档未 `deprecated` 时返回 `unchanged: true` 且不产生新提交。
- 正文先写 Git，再写元数据，最后做幂等投影；`content_hash` + `commit_sha` 是两层的关联键。

`400 write rejected` 覆盖：ID 非法、`visibility` 非法、owner 与主体不一致、覆盖他人文档、
文档编解码失败。响应不回显底层错误。

### 6.2 `GET /v1/knowledge?id=`

需要 `knowledge:read`。`id` 缺失为 `400 id is required`；不存在或不可读统一
`404 document not found or access denied`。

```json
{
  "concept_id": "concepts/example",
  "type": "Concept",
  "title": "Example",
  "description": "placeholder",
  "body": "placeholder text",
  "status": "stable",
  "trust_tier": "unverified",
  "visibility": "private",
  "owner": "system"
}
```

| 字段 | 取值 |
|---|---|
| `status` | `draft` / `stable` / `deprecated`；未声明时为 `stable` |
| `trust_tier` | `unverified` / `machine-confirmed` / `human-reviewed`（由 `verified` 记录推导） |
| `visibility`、`owner` | frontmatter 中的 ACL 扩展键；旧文档可能为空字符串 |

## 7. 查询、对账与审计

### 7.1 `POST /v1/query`

需要 `knowledge:read`。请求体：

| 字段 | 类型 | 必填 | 默认 | 边界 |
|---|---|---|---|---|
| `query` | string | 是 | — | 空串为 `400 query is empty` |
| `top_k` | int | 否 | 5 | 0–100；负数或大于 100 为 `400 top_k is out of range` |

```json
{ "query": "definition of an example", "top_k": 5 }
```

成功 `200`：

```json
{
  "query": "definition of an example",
  "decision": {
    "targets": ["okf"],
    "reason": "definition query",
    "rule_id": "R2",
    "confidence": 1,
    "source": "rule"
  },
  "hits": [
    {
      "concept_id": "concepts/example",
      "score": 0.91,
      "snippet": "placeholder text",
      "source": "okf",
      "citation": "concepts/example@0abcdef"
    }
  ],
  "conflicts": []
}
```

- `conflicts` 非空表示正文与外部引擎给出不同答案；冲突按 **OKF 优先**合并并显式暴露，从不隐藏。
- 读路由并发查询各目标；某个通道失败时该条目出现在可选的 `errors` 对象里，整体仍为 `200`，
  并按失败关闭规则回落到主干正文。
- 顺序是路由决策 → 并行检索 → 规范化合并 → 截断到 `top_k`。

### 7.2 `POST /v1/migrate`

需要 `migrate:run`。请求体全部可选：

| 字段 | 类型 | 默认 | 说明 |
|---|---|---|---|
| `job` | string | `"<direction>:<target>"` | 断点游标名；≤128 字节，禁止 NUL/CR/LF |
| `direction` | string | 无默认，未知值报错 | `canonical_to_rag` 或 `rag_to_canonical` |
| `target` | string | 无默认 | 必须是已启用的 RAG 适配器名；`okf`（权威正文）不是合法目标 |
| `dry_run` | bool | `false` | 只报告不落地，也不推进游标 |
| `limit` | int | 100 | 本轮处理条数，上限 1000（超出按 1000 处理） |

```json
{
  "job": "nightly",
  "direction": "canonical_to_rag",
  "target": "memory",
  "dry_run": true,
  "limit": 100
}
```

成功 `200`：

```json
{
  "job": "nightly",
  "direction": "canonical_to_rag",
  "target": "memory",
  "dry_run": true,
  "scanned": 12,
  "planned": 12,
  "synced": 0,
  "skipped": 0,
  "failed": 0,
  "invalidated": 0,
  "last_concept_id": "concepts/example",
  "done": false
}
```

- 游标存在 PostgreSQL（离线为 `meta.fake.json`），按 `concept_id` 字典序续跑，`done` 表示本轮已到末尾。
- 投影已同步且内容哈希与引擎指纹都未变时计入 `skipped`；单条失败计入 `failed` 并写入可选的
  `errors` 数组（形如 `"<concept_id>: read failed"`），整体仍是 `200`。
- 目标不是 RAG 适配器、方向未知、游标名非法等参数问题返回 `400 migration rejected`。

### 7.3 `GET /v1/decisions?concept_id=&limit=`

需要 `audit:read`。`limit` 缺省 20，允许 1–1000；越界为 `400 limit is out of range`。
按最新在前返回数组：

```json
[
  {
    "id": 1,
    "concept_id": "concepts/example",
    "rule_id": "R1",
    "reason": "authoritative",
    "source": "rule",
    "confidence": 1,
    "targets": ["okf"],
    "created_at": "2026-01-01T00:00:00Z"
  }
]
```

`concept_id` 为空表示不按概念过滤。

### 7.4 `GET /v1/concepts`

需要 `knowledge:read`，返回权威概念 ID 的数组：

```json
["concepts/example"]
```

列表来自 Git 中的 OKF bundle（按 ID 排序），不是投影或元数据表的反推。

## 8. 受批准计算

### 8.1 `POST /v1/computations`

需要 `compute:run`。请求体：

| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| `concept_id` | string | 是 | 计算概念的 ID，契约与正文都从 OKF+Git 载入 |
| `parameters` | object | 否 | 只能提供契约声明的参数名，类型须与声明一致（`integer` / `number` / `string` / `boolean` / `date`） |

```json
{
  "concept_id": "computations/example",
  "parameters": { "year": 2026 }
}
```

成功 `200`（仅当 attester 通过）：

```json
{
  "concept_id": "computations/example",
  "runtime": "postgres",
  "contract_hash": "0123456789abcdef",
  "params_digest": "0123456789abcdef",
  "job_id": "job-placeholder",
  "display_allowed": true,
  "display_value": "0",
  "verified": true,
  "stale": false,
  "verdict": {
    "passed": true,
    "provenance": true,
    "fidelity": true,
    "stale": false,
    "reasons": [],
    "contract_hash": "0123456789abcdef",
    "job_id": "job-placeholder"
  }
}
```

失败口径：

| 状态 | 条件 | 响应体 |
|---|---|---|
| `400` | 契约/参数非法、未声明参数、试图改写计算体 | `{"error":"computation rejected","envelope":{…}}` |
| `422` | attestation 未通过（stale、provenance 或 fidelity 失败） | 同一 envelope，`display_allowed=false`，无 `display_value` |
| `422` | runtime 未配置执行器（`Unsupported`） | 同上 |
| `502` | 执行器故障 | `{"error":"computation rejected","envelope":{…}}` |

- 失败 envelope 永不携带 `display_value`，响应体也不回显 SQL、DSN 或驱动信息。
- 成功、拒绝、错误三种结局都写入 `computation_runs` 审计；审计不存 SQL、参数值、结果值或正文。
- 每次运行都会重新在 Go 里推导 job id、结果与展示值，sidecar 回执不能自行声称。

协议与 attester 链路见 [computations.md](./computations.md) 与 [compute-sidecar.md](./compute-sidecar.md)。

### 8.2 `GET /v1/computations?concept_id=&limit=`

需要 `audit:read`；`limit` 缺省 20，允许 1–1000。按最新在前返回：

```json
[
  {
    "id": 1,
    "concept_id": "computations/example",
    "subject": "alice",
    "runtime": "postgres",
    "contract_hash": "0123456789abcdef",
    "params_digest": "0123456789abcdef",
    "job_id": "job-placeholder",
    "verdict": "passed",
    "display_allowed": true,
    "provenance": true,
    "fidelity": true,
    "stale": false,
    "reasons": [],
    "error_class": "",
    "created_at": "2026-01-01T00:00:00Z"
  }
]
```

## 9. 知识图谱

图是**可丢弃的投影**：节点与类型化边声明在 OKF frontmatter（`graph` / `graph_schema`），
`graph_nodes` / `graph_edges` 随时可从 Git 重建。所有读路径先过 `CheckACL` 再计数与返回，
不可读节点与不存在同样 `404`；写路径落在权威正文上，然后修复投影，投影失败只作为 warning。

公共约定：

- `AGENTMEM_GRAPH_ENABLED=false`：本节全部端点与 `/mcp` 返回 JSON `404 not found`。
- 声明非法（已声明边的端点类型不匹配、空 `node_type`、ID 非法等）→ `422 graph request rejected`；
  未知节点类型与断链**只告警**，不拒绝。
- 未声明的 ID 或不可见节点 → `404 node not found or access denied`。
- `direction` 只接受 `out` / `in` / `both`，缺省 `both`。
- `edge_types`、`node_types` 是逗号分隔的过滤串，空值表示不过滤。
- `depth` / `max_depth` 上限为 `AGENTMEM_GRAPH_MAX_DEPTH`（默认 3，配置校验 1–8），
  请求越界为 `400 numeric parameter is out of range`。

### 9.1 `GET /v1/graph`

```json
{
  "nodes": 12,
  "edges": 18,
  "node_types": { "metric": 4, "table": 3, "concept": 5 },
  "edge_types": { "derived_from": 6, "computed_from": 12 },
  "stale": 0
}
```

计数按调用者可读的子图统计，不含被 ACL 过滤的节点；`stale` 是已过 `stale_after` 的节点数。

### 9.2 `GET /v1/graph/node?id=`

```json
{
  "concept_id": "metrics/example",
  "node_type": "metric",
  "label": "Example",
  "trust": "unverified",
  "stale": false,
  "visibility": "private",
  "sources": [],
  "out": [],
  "in": [],
  "warnings": []
}
```

- `out` / `in` 是双向边，字段为 `from_id`、`to_id`、`edge_type`、`origin`、可选 `evidence` 与 `properties`。
- 另一端不可读的边会被**丢弃**，不会渲染成脱敏占位行。
- 可选的 `description`、`status`、`properties`、`resource`、`computation`、`content_hash`、
  `commit_sha` 在存在时出现。
- 读取时会按需修复该节点的投影（`EnsureFresh`），因此 `stale` 反映当前事实。

### 9.3 `PUT /v1/graph/node`

需要 `graph:write`。请求体：

| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| `concept_id` | string | 是 | 目标概念 |
| `node_type` | string | 否 | 非空时覆盖 `type`；显式空串为 `422` |
| `label` | string | 否 | 覆盖标题 |
| `description` | string | 否 | 覆盖摘要 |
| `properties` | object<string,string> | 否 | 非空时整体替换节点属性 |
| `edges` | array | 否 | 元素为 `{to, type, evidence?}` |
| `replace_edges` | bool | 否 | **为 `true` 时 `edges` 才整体替换现有边**；缺省时 `edges` 被忽略 |

```json
{
  "concept_id": "metrics/example",
  "node_type": "metric",
  "label": "Example",
  "edges": [{ "to": "tables/example", "type": "computed_from" }],
  "replace_edges": true
}
```

响应：

```json
{
  "concept_id": "metrics/example",
  "content_hash": "0123456789abcdef",
  "commit_sha": "0abcdef",
  "unchanged": false,
  "warnings": ["dangling_edge: computed_from -> tables/example"]
}
```

写入沿用正文的 ACL 与 Git 权威路径：不可见节点回答 `404`，声明校验失败回答 `422`。
外部图引擎（`AGENTMEM_GRAPH_BACKEND=remote`）只读，写入返回 `422`。

### 9.4 `GET /v1/graph/neighbors`

| 参数 | 必填 | 默认 | 边界 |
|---|---|---|---|
| `from` | 是 | — | 起点概念；缺失为 `400 from is required` |
| `depth` | 否 | 1 | 1–`AGENTMEM_GRAPH_MAX_DEPTH` |
| `direction` | 否 | `both` | `out` / `in` / `both` |
| `limit` | 否 | 200 | 1–200（截断时 `truncated: true`） |
| `edge_types`、`node_types` | 否 | — | 逗号分隔过滤 |

```json
{
  "root": "metrics/example",
  "nodes": [],
  "edges": [],
  "depths": {},
  "truncated": false
}
```

`depths` 是 `concept_id → 距起点跳数`；`nodes` 的元素为
`{concept_id, node_type, label, description?, trust, status?, stale}`。

### 9.5 `GET /v1/graph/path`

| 参数 | 必填 | 默认 | 边界 |
|---|---|---|---|
| `from`、`to` | 是 | — | 缺失为 `400 from and to are required` |
| `max_depth` | 否 | 3 | 1–`AGENTMEM_GRAPH_MAX_DEPTH` |
| `direction` | 否 | `both` | `out` / `in` / `both` |
| `edge_types` | 否 | — | 逗号分隔过滤 |

```json
{
  "from": "metrics/example",
  "to": "tables/example",
  "found": false,
  "hops": 0,
  "nodes": [],
  "edges": []
}
```

只有**每一步都可读**才返回路径；中途有不可读的跳点时整体回答 `found: false`，
不暴露隐藏节点的存在。`hops` 等于边数。

### 9.6 `GET /v1/graph/search`

| 参数 | 必填 | 默认 | 边界 |
|---|---|---|---|
| `q` | 否 | 空（不过滤关键词） | — |
| `node_types` | 否 | — | 逗号分隔 |
| `limit` | 否 | 20 | 1–200 |

```json
[
  {
    "concept_id": "metrics/example",
    "node_type": "metric",
    "label": "Example",
    "trust": "unverified",
    "stale": false
  }
]
```

确定性关键词检索，无模型参与；先按 ACL 过滤再截断，因此不会因隐藏行出现「短页」。

### 9.7 `GET /v1/graph/schema`

```json
{
  "node_types": { "metric": { "description": "" } },
  "edge_types": { "derived_from": { "from": ["metric"], "to": ["metric"] } },
  "warnings": []
}
```

本体来自 bundle 的 `graph_schema` frontmatter，多个文件的声明合并；`warnings` 记录未知类型、
端点不匹配等可容忍问题。该响应不按 ACL 裁剪（本体是类型级信息），但仍需 `knowledge:read`。

### 9.8 `POST /v1/graph/answerability`

请求体只有 `question`（必填，trim 后为空为 `400 question is required`）：

```json
{ "question": "what is the example metric" }
```

```json
{
  "question": "what is the example metric",
  "verdict": "partial",
  "coverage": 0.7,
  "minimum": 0.6,
  "matched": [],
  "gaps": [
    { "kind": "unverified", "concept_id": "metrics/example", "detail": "placeholder" }
  ],
  "terms": ["example", "metric"]
}
```

`verdict` 为 `answerable` / `partial` / `insufficient`；`minimum` 来自
`AGENTMEM_GRAPH_COVERAGE_MIN`（默认 0.6）。即使覆盖率达到阈值，没有任何已核实来源时也降级为
`partial`。`matched` 元素为 `{term, concept_id, label, node_type, score}`，`gaps` 元素为
`{kind, concept_id?, detail}`。

### 9.9 `POST /v1/graph/retrieve`

| 字段 | 类型 | 必填 | 默认 | 边界 |
|---|---|---|---|---|
| `query` | string | 是 | — | 空串为 `400 query is empty` |
| `top_k` | int | 否 | 10 | 0–100；越界为 `400 top_k is out of range` |

```json
{ "query": "example metric", "top_k": 5 }
```

```json
{
  "query": "example metric",
  "hits": [
    { "id": "metrics/example", "score": 0.032, "rank": 1, "sources": ["text", "graph"] }
  ],
  "nodes": [],
  "warnings": []
}
```

- 文本排序与图邻域两路结果用 RRF 融合，`k` 取 `AGENTMEM_GRAPH_RRF_K`（默认 60）。
- 前 3 个图命中的一跳邻居作为上下文进入融合，但排序更低。
- 任一路不可用时整体仍 `200`，`warnings` 出现 `text_ranker_unavailable` 或 `graph_search_unavailable`。
- `nodes` 只保留通过融合截断的节点，顺序与 `hits` 一致。

### 9.10 `POST /v1/graph/index`

需要 `migrate:run`。重建整个图投影，body 被忽略（`{}` 即可，不检查 `Content-Type`）：

```json
{
  "nodes": 12,
  "edges": 18,
  "pruned": 0,
  "warnings": []
}
```

`pruned` 是 Git 中已不存在、本次从投影移除的旧节点数。重建不修改任何正文；外部图引擎后端返回 `422`。

### 9.11 `POST /v1/graph/edges`

需要 `graph:write`。向已有节点追加声明关系，按 `(type, to)` 去重：

```json
{
  "concept_id": "metrics/example",
  "edges": [{ "to": "tables/example", "type": "computed_from" }]
}
```

```json
{
  "concept_id": "metrics/example",
  "content_hash": "0123456789abcdef",
  "commit_sha": "0abcdef",
  "unchanged": false,
  "warnings": []
}
```

`concept_id` 为空或 `edges` 为空为 `400 concept_id and edges are required`；
节点不可见为 `404`；类型不匹配等声明问题为 `422`。

## 10. 备份与恢复

备份把权威数据（OKF+Git bundle 与四张元数据表）打成可校验的 `.tar.gz`；归档格式、CLI 与运行手册见
[backup.md](./backup.md)。五个端点共用 `AGENTMEM_BACKUP_DIR`，归档名固定为
`agentmem-backup-YYYYMMDDTHHMMSSmmmZ.tar.gz`（UTC，毫秒），按名称即可稳定倒序。

### 10.1 `GET /v1/backup`

需要 `audit:read`。返回调度状态、最近一次结果与归档列表（最多 100 条）：

```json
{
  "status": {
    "scheduled": true,
    "interval_ms": 21600000,
    "keep": 7,
    "running": false,
    "last": { "at": "2026-12-02T10:15:00Z", "status": "ok", "bytes": 1234567 },
    "max_upload_bytes": 4294967296
  },
  "archives": [
    {
      "name": "agentmem-backup-20261202T101500123Z.tar.gz",
      "created_at": "2026-12-02T10:15:00.123Z",
      "size_bytes": 1234567,
      "git_head": "0abcdef",
      "counts": { "concepts": 12, "acl": 12, "fingerprints": 2, "cursors": 1, "bodies": 12 }
    },
    {
      "name": "agentmem-backup-20261201T090000000Z.tar.gz",
      "created_at": "2026-12-01T09:00:00.000Z",
      "size_bytes": 4096,
      "counts": { "concepts": 0, "acl": 0, "fingerprints": 0, "cursors": 0, "bodies": 0 },
      "manifest_unreadable": true
    }
  ]
}
```

- `scheduled` / `interval_ms` / `keep` 是配置值；`running` 表示单飞槽被占用（创建、上传、恢复共用）；
  `last` 在本次进程内尚未跑过备份时为 `null`，否则是 `{at, status, bytes}`，`status` 为 `ok` 或 `failed`。
- 失败只记类型：响应与日志都不含路径、归档内容或存储错误原文。
- `git_head` 与 `counts` 来自归档 manifest；manifest 不可读时该条按 0 列出、省略 `git_head`
  并置 `manifest_unreadable: true`（控制台据此显示「不可读」而不是空归档），列表本身不报错，
  `--keep` 裁剪也不受影响。同一进程内 manifest 按名称 + 大小 + mtime 缓存，轮询不会重复解压。
- 归档目录不存在时 `archives` 为空数组，而不是错误；`archives` 只含规范名称的文件。

### 10.2 `POST /v1/backup`

需要 `migrate:run`。立即生成一个归档，body 被忽略：

```json
{}
```

成功 `201` + 与 `archives` 元素同形的 `Record`：

```json
{
  "name": "agentmem-backup-20261202T101500123Z.tar.gz",
  "created_at": "2026-12-02T10:15:00.123Z",
  "size_bytes": 1234567,
  "git_head": "0abcdef",
  "counts": { "concepts": 12, "acl": 12, "fingerprints": 2, "cursors": 1, "bodies": 12 }
}
```

单飞槽被占用、同名归档已存在（创建与上传都会以硬链接排他发布，绝不覆盖）或目标毫秒
已被另一进程占用为 `409 backup is busy or the archive already exists`；
元数据存储不支持备份（未实现 `meta.BackupStore`）为 `400 backup request rejected`；
1000 个连续毫秒都被占用属内部/环境异常，返回
`500 no free archive name in the backup directory`（仍是固定文案，不含路径与时间戳）。
该请求解除服务端写超时，归档再大也不会被 30s 截断。

### 10.3 `GET /v1/backup/archive?name=`

需要 `audit:read`。按规范名称流式下载：

```
Content-Type: application/gzip
Content-Disposition: attachment; filename="<name>"
```

名称不是规范形状（`..`、路径分隔符、绝对路径）为 `400 name must be a canonical archive name`；
文件不存在为 `404 archive not found`。下载同样解除写超时。

### 10.4 `PUT /v1/backup/archive?name=`

需要 `migrate:run`。请求体是原始 `application/gzip` 字节，先按 manifest 逐成员校验再以同一名称落盘：

| 结果 | 条件 |
|---|---|
| `201` + `Record` | 校验通过并发布，名称不可覆盖 |
| `400 backup request rejected` | 归档损坏、成员重复/未知、摘要或大小不符、路径穿越等 |
| `409 backup is busy or the archive already exists` | 同名已存在，或已有写操作在跑 |
| `413 archive exceeds the upload or extraction limit` | 超过 4 GiB 上传上限或 16 GiB 解压上限 |
| `415 Content-Type must be application/gzip` | 媒体类型不符 |

成功 `201` 的 `Record` 样例：

```json
{
  "name": "agentmem-backup-20261202T101500123Z.tar.gz",
  "created_at": "2026-12-02T10:15:00.123Z",
  "size_bytes": 1234567,
  "git_head": "0abcdef",
  "counts": { "concepts": 12, "acl": 12, "fingerprints": 2, "cursors": 1, "bodies": 12 }
}
```

### 10.5 `POST /v1/backup/restore`

需要 `migrate:run`。请求体：

| 字段 | 类型 | 必填 | 默认 | 说明 |
|---|---|---|---|---|
| `name` | string | 是 | — | `AGENTMEM_BACKUP_DIR` 内的规范归档名；HTTP 不接受路径（含分隔符一律 `400 name must be a canonical archive name`），路径能力只留给 CLI `restore --in` |
| `mode` | string | 否 | `auto` | `auto` / `exact` / `merge` |
| `conflict` | string | 否 | `archive` | merge 下 `archive` / `skip` / `fail` |
| `dry_run` | bool | 否 | `false` | 只计算报告，不写正文、元数据或 Git |
| `force` | bool | 否 | `false` | exact 模式下允许替换非空目标 |

```json
{
  "name": "agentmem-backup-20261202T101500123Z.tar.gz",
  "mode": "merge",
  "conflict": "archive",
  "dry_run": true,
  "force": false
}
```

成功 `200`：

```json
{
  "mode": "merge",
  "dry_run": true,
  "source": {
    "created_at": "2026-12-02T10:15:00.123Z",
    "git_head": "0abcdef",
    "counts": { "concepts": 12, "acl": 12, "fingerprints": 2, "cursors": 1, "bodies": 12 }
  },
  "applied": 12,
  "skipped": 0,
  "conflicts": 1,
  "mismatched": 0,
  "metadata": { "concepts": 0, "acl": 12, "fingerprints": 2, "cursors": 1 },
  "actions": [{ "concept_id": "concepts/example", "action": "apply" }],
  "reindex_required": true
}
```

`name` 缺失为 `400 name is required`；名称不是规范形状（`..`、路径分隔符、绝对路径）为
`400 name must be a canonical archive name`，该判断先于任何磁盘访问；模式或冲突策略非法为
`400 mode must be auto, exact or merge` / `400 conflict must be archive, skip or fail`；
归档不存在为 `404 archive not found`；归档损坏、非空 exact 目标未带 `force` 或元数据存储不支持
备份为 `400 backup request rejected`；单飞槽被占用为 `409 backup is busy or the archive already exists`。
恢复后服务会尝试重建图投影；重建失败时 `reindex_required` 为 `true`，需要再调用
`POST /v1/graph/index` 补齐。

## 11. MCP 传输

`/mcp` 是 Streamable HTTP 上的 JSON-RPC 2.0，和 `agentmem mcp`（stdio）共用同一个协议内核、
同一份工具表与同一套 service 调用。三个方法的权限都是 `knowledge:read`，工具级 scope 另行校验。

```
POST   /mcp   initialize / tools/*  -> 200（可协商 SSE）+ Mcp-Session-Id
GET    /mcp                        -> 200 text/event-stream（需会话）
DELETE /mcp                        -> 204（关闭会话与事件流）
```

- `2025-03-26` / `2025-06-18` 为有状态会话；`2024-11-05` 无状态、不下发会话。
- 未声明版本且未带会话按 `2024-11-05` 处理。
- 请求头 `MCP-Protocol-Version` 声明了不支持的版本：`400` + `-32600`；
  需要会话却没有或会话过期：`404` + `-32004`。
- `Accept` 含 `text/event-stream` 时，响应以单个 SSE 事件返回，否则为 `application/json`。
- 无 `id` 的 `notifications/*` 返回 `202` 且无响应体；batch 超过 32 条或为空数组为 `400`。
- 请求体上限 4 MiB，超限 `413 request body is too large`。
- `GET /mcp` 每 15 秒写一个 `: ping` 注释帧，最长 5 分钟，`DELETE` 或断开会取消。
- `AGENTMEM_MCP_WRITE=false`（默认）时写工具不出现在 `tools/list`，调用按
  `-32602 unknown tool` 处理；开启后仍逐个校验 scope，缺 scope 为 `-32003 forbidden`，
  写入被 ACL / owner 规则拒绝为 `-32005`（`write denied`），两者按 `code` 即可区分。
- 会话表是进程内内存：`AGENTMEM_MCP_SESSION_TTL_MS`（默认 30 分钟）、
  `AGENTMEM_MCP_MAX_SESSIONS`（默认 128）；超容量拒绝新会话，不无界分配。

完整工具清单、JSON-RPC 错误码表与客户端配置见 [mcp.md](./mcp.md)。

## 12. 环境变量（影响 HTTP 面）

| 变量 | 默认 | 作用 |
|---|---|---|
| `AGENTMEM_ADDR` | `127.0.0.1:8080` | 监听地址 |
| `AGENTMEM_CONSOLE_ENABLED` | `true` | 是否在同一端口托管 `GET /` 与 `/assets/*` |
| `AGENTMEM_AUTH_ENABLED` | `false` | 除公开路径外要求 Bearer |
| `AGENTMEM_AUTH_TOKENS` | 空 | `{token_sha256, subject, scopes}` 数组，只存摘要 |
| `AGENTMEM_ALLOWED_ORIGINS` | 空 | 允许的跨源来源（精确 scheme+host+port） |
| `AGENTMEM_RATE_RPS` / `AGENTMEM_RATE_BURST` | `20` / `40` | 每客户端令牌桶 |
| `AGENTMEM_ACL_DEFAULT_VISIBILITY` / `AGENTMEM_ACL_DEFAULT_OWNER` | `private` / `system` | 写入缺省 ACL |
| `AGENTMEM_GRAPH_ENABLED` | `true` | 关闭后 `/v1/graph*` 与 `/mcp` 一律 `404` |
| `AGENTMEM_GRAPH_MAX_DEPTH` | `3` | `depth` / `max_depth` 上限（校验 1–8） |
| `AGENTMEM_GRAPH_COVERAGE_MIN` | `0.6` | `answerability.minimum` |
| `AGENTMEM_GRAPH_RRF_K` | `60` | 融合常数 |
| `AGENTMEM_COMPUTE_TIMEOUT_MS` / `AGENTMEM_COMPUTE_MAX_ROWS` | `5000` / `100` | 计算执行边界 |
| `AGENTMEM_MCP_WRITE` / `_SESSION_TTL_MS` / `_MAX_SESSIONS` | `false` / `1800000` / `128` | MCP 写工具与会话表 |
| `AGENTMEM_BACKUP_ENABLED` / `_INTERVAL_MS` / `_KEEP` | `false` / `21600000` / `7` | `serve` 的定时备份、间隔（60 000–604 800 000 ms）与保留份数（1–365） |
| `AGENTMEM_BACKUP_DIR` | `./data/backups` | 归档目录，不得位于 `git.root` 内；首次写入创建为 `0700` |

`AGENTMEM_MODE=production` 时，缺鉴权、无令牌、DSN 带 `sslmode=disable`，或配置了出向端点却没有
`AGENTMEM_EGRESS_ALLOWED_HOSTS`，进程拒绝启动。完整清单见 `.env.example` 与
[security.md](./security.md)。

## 13. 快速上手

```bash
# 健康检查（公开）
curl -s http://127.0.0.1:8080/healthz

# 写入（需要 knowledge:write）
curl -s -X POST http://127.0.0.1:8080/v1/knowledge \
  -H 'Authorization: Bearer <token>' \
  -H 'Content-Type: application/json' \
  -d '{"concept_id":"concepts/example","document":{"type":"Concept","title":"Example","body":"placeholder"}}'

# 读取（需要 knowledge:read）
curl -s 'http://127.0.0.1:8080/v1/knowledge?id=concepts/example' \
  -H 'Authorization: Bearer <token>'

# 查询
curl -s -X POST http://127.0.0.1:8080/v1/query \
  -H 'Authorization: Bearer <token>' \
  -H 'Content-Type: application/json' \
  -d '{"query":"example","top_k":5}'

# 图统计
curl -s http://127.0.0.1:8080/v1/graph -H 'Authorization: Bearer <token>'

# 备份状态与立即备份
curl -s http://127.0.0.1:8080/v1/backup -H 'Authorization: Bearer <token>'
curl -s -X POST http://127.0.0.1:8080/v1/backup -H 'Authorization: Bearer <token>'

# MCP tools/list
curl -s -X POST http://127.0.0.1:8080/mcp \
  -H 'Authorization: Bearer <token>' \
  -H 'Content-Type: application/json' \
  -H 'Accept: application/json' \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/list"}'
```

## 14. 兼容性与变更规则

- **`/v1` 是硬边界**：新增能力进 `/v2` 或新路径，不改变既有路径的语义。
- **未知字段一律拒绝**：客户端多发字段会 `400`，因此服务端新增请求字段属于**向后不兼容**变更，
  需要按新端点或新前缀发布。
- **响应字段只增不改**：新增可选字段对旧客户端安全；删除或改变既有字段语义属于破坏性变更。
- **错误文案是机器码**：`error` 字符串是稳定分类，客户端据状态码与文案分支；新增分类不改变旧值。
- **控制台与服务端同源校验**：28 条方法+路径组合由 `web/tests/api-content.test.mjs` 钉住，
  权限矩阵由 `internal/handlers/security.go` 的 `routePermissions` 单点维护，新增路由两处都要改。
- **验收路径**：`make e2e` 离线驱动真实二进制，覆盖 28 条路由、图读写、备份与恢复、鉴权与
  scope 矩阵、MCP 两条传输与控制台，见 [e2e.md](./e2e.md)。
