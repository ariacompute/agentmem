# 安全模型

本文描述 agentmem 的身份、授权、出向管控、错误脱敏与生产 fail-closed 口径。配置项的完整清单见 `.env.example`，漏洞披露流程见仓库根目录的 `SECURITY.md`。

## 1. 信任边界

身份只在 Handler 边界建立一次：

```
请求 → handlers.security（panic 恢复 / 安全响应头 / 限流 / Origin / Bearer）
     → auth.Authenticator（SHA-256 摘要 + 常量时间比较）
     → context 注入 Principal
     → Handler 权限判定 → 可信主体字符串 → service / router / meta / store
```

- 请求体和查询串里的 `subject` **一律被忽略**；`/v1/knowledge`、`/v1/query`、`/v1/computations` 的请求体不再接受该字段（未知字段会被严格 JSON 解码拒绝）。
- 下层沿用既有的 `subject string` 签名，不把 `Principal` 穿透到端口定义；权限判定集中在 `internal/handlers`。
- 因此只有**经 Handler 的流量**被视为可信。CLI 是本地可信操作：`AGENTMEM_AUTH_ENABLED=false` 时本地主体取 `AGENTMEM_ACL_DEFAULT_OWNER`，并携带全部权限。

### CLI 信任边界

CLI 的普通子命令**没有** Bearer 通道，主体由 `--subject` 自声明；唯一的例外是 MCP 的 stdio 传输（`agentmem mcp`），它可以用 `--token` / `--token-env` 把 bearer 令牌换成与 HTTP 完全相同的 `Principal`，未给令牌时才回退到 `--subject` + `--scopes`，而且这个回退在 `AGENTMEM_AUTH_ENABLED=true` 时被禁用（缺令牌直接拒绝启动）。令牌、权限矩阵、限流与 Origin 校验仍只覆盖 HTTP Handler 边界：

- 存储层仍强制执行匿名写入拒绝（`router: anonymous write rejected`）、owner 匹配与 ACL 过滤，所以 CLI 不能绕过「能写什么 / 能读什么」的授权语义，只能「声称自己是谁」；`agentmem mcp` 用令牌时连「声称」都不需要，scope 由令牌摘要表决定。
- 能读 `.env`（含令牌摘要、DSN、bundle 根）与能写 bundle 的本地进程，本就具备等效或更高权限；真正的边界是文件系统与操作系统账户权限。
- 部署建议：CLI 只在本机或受控跳板运行，不把 shell 交给不受信调用方；多租户或远程访问一律走 HTTP + 令牌；审计以 `internal/meta` 落库的主体为准。详见 `SECURITY.md` 的 “CLI trust boundary” 小节。

## 2. 权限矩阵

| 路由 | 所需权限 |
|---|---|
| `GET /healthz` | 公开（无需令牌，仅返回脱敏状态） |
| `GET /v1/knowledge` | `knowledge:read` |
| `POST /v1/query` | `knowledge:read` |
| `GET /v1/concepts` | `knowledge:read` |
| `POST /v1/knowledge` | `knowledge:write` |
| `POST /v1/migrate` | `migrate:run` |
| `GET /v1/decisions` | `audit:read` |
| `GET /v1/computations` | `audit:read` |
| `POST /v1/computations` | `compute:run` |
| `GET /v1/graph`、`GET /v1/graph/node`、`GET /v1/graph/neighbors`、`GET /v1/graph/path`、`GET /v1/graph/search`、`GET /v1/graph/schema` | `knowledge:read` |
| `POST /v1/graph/answerability`、`POST /v1/graph/retrieve` | `knowledge:read` |
| `POST /mcp`、`GET /mcp`、`DELETE /mcp` | `knowledge:read`（工具级再按 scope 校验） |
| `PUT /v1/graph/node`、`POST /v1/graph/edges` | `graph:write` |
| `POST /v1/graph/index` | `migrate:run`（重建投影，不改知识） |
| `GET /v1/backup`、`GET /v1/backup/archive` | `audit:read`（读取归档等同读取全量知识） |
| `POST /v1/backup`、`PUT /v1/backup/archive`、`POST /v1/backup/restore` | `migrate:run`（创建、写入或覆盖权威数据） |

`health:read` 作为权限常量保留，供只读探针令牌使用；`/healthz` 本身始终公开，以便负载均衡器在鉴权配置错误时仍能判定进程存活。响应一律脱敏：匿名探针只拿到 `status` / `version` / 各依赖状态，**精确构建 revision（`commit`）不公开**——开启鉴权时只有携带有效 Bearer 令牌的调用才能拿到该键，避免把构建指纹交给任意匿名请求；认证关闭的开发/离线部署无此边界，仍返回完整标记供本地排障。

图读取复用 `knowledge:read`：能读正文就能读正文声明的边。写入口单列 `graph:write`，因此「只读的检索 Agent」无法通过图接口改写知识。图重建归 `migrate:run`，因为它只重建投影、不产生新知识。

备份复用现有权限码，不新增：`GET /v1/backup` 只暴露状态与归档元数据，`GET /v1/backup/archive` 却能下载整份知识，因此两者都要求 `audit:read`；创建、上传与恢复会写入或整体替换权威数据，归 `migrate:run`。上传使用 `application/gzip` 原始请求体、`MaxBytesReader` 4 GiB，并在落盘前按 manifest 校验成员名、大小与 sha256（解压总量上限 16 GiB）；归档名必须匹配固定形状且 `filepath.Base(name) == name`，客户端不能借 `name` 指定目录或恢复目标。

`/mcp` 的读写分离在**工具级**：三个传输方法的 `routePermissions` 都只要 `knowledge:read`，每个工具再声明自己的 scope（`read_knowledge` → `knowledge:read`、`list_decisions` / `list_computations` → `audit:read`、`put_knowledge` → `knowledge:write`、`put_graph_node` / `append_graph_edge` → `graph:write`、`run_computation` → `compute:run`、`rebuild_graph_index` → `migrate:run`）。写工具默认不登记：`AGENTMEM_MCP_WRITE=false`（默认）时 `tools/list` 不出现写工具，调用按 `-32602 unknown tool` 处理；开启后缺 scope 返回 `-32003 forbidden`，并在进入 `service` 之前拒绝，不产生 Git 提交。stdio 传输（`agentmem mcp`）在进程启动时一次性换出 `Principal`，鉴权开启时缺令牌直接拒绝启动。

`AGENTMEM_GRAPH_ENABLED=false` 时 `/v1/graph*` 与 `/mcp` 一律 JSON `404`，且该判断发生在鉴权之后，不改变未授权请求先得到 `401` 的顺序。

MCP 会话表是进程内内存：TTL 默认 30 分钟、容量默认 128（`AGENTMEM_MCP_SESSION_TTL_MS` / `AGENTMEM_MCP_MAX_SESSIONS`），超容量拒绝新会话而不是无界分配；`GET /mcp` 的事件流只对该连接解除写超时，5 分钟上限后关闭。

失败口径：

| 状态 | 触发条件 |
|---|---|
| `401` | 缺少 `Authorization` 头、不是 `Bearer <token>` 形式、令牌未知。响应带 `WWW-Authenticate: Bearer realm="agentmem"` |
| `403` | 令牌有效但缺少所需权限；`Origin` 不在允许列表内 |
| `429` | 超出单进程每客户端令牌桶 |

`GET /v1/knowledge` 对「无权限」和「不存在」返回同一个 `404 document not found or access denied`，避免探测私有文档是否存在。

## 3. 令牌：摘要配置与轮换

配置里只出现令牌的 SHA-256 十六进制摘要，原始令牌不进入文件、日志或错误：

```bash
# 生成摘要
printf %s 'your-token' | sha256sum

# .env
AGENTMEM_AUTH_ENABLED=true
AGENTMEM_AUTH_TOKENS='[
  {"token_sha256":"<64 hex>","subject":"console","scopes":["knowledge:read","knowledge:write"]},
  {"token_sha256":"<64 hex>","subject":"nightly","scopes":["migrate:run","audit:read"]}
]'
```

- JSON 严格解析：未知字段、非 64 位十六进制摘要、重复摘要、空 subject、空 scopes、未知权限都会让 `config.Load` 失败。
- 唯一例外是校验规范模板 `.env.example`（`make validate` 与配置测试走这条路径）：文档占位符 `<64 hex sha256>` 会在校验前被剥离；若模板里没有真实摘要，鉴权开关随之关闭，占位符永远不会成为可登录的 bearer。真实 `.env` 与进程环境仍按上述规则 fail-closed，复制模板后必须替换占位符才能启动服务。
- 比较是常量时间（`crypto/subtle.ConstantTimeCompare`），逐个比完所有摘要，耗时与命中位置无关。
- **轮换**：向 `AGENTMEM_AUTH_TOKENS` 追加新摘要 → 重启进程 → 客户端切流 → 删除旧摘要 → 再次重启。轮换窗口内新旧令牌并存。当前实现不支持热加载与集中吊销，见第 9 节。

## 4. 出向管控（SSRF）

`internal/netsafe` 在**装配期**一次性校验，运行期只做逐跳复检：

- 仅允许 `http` / `https`；端点不得内嵌凭据（`user:pass@`）或 fragment。
- 主机必须命中 `AGENTMEM_EGRESS_ALLOWED_HOSTS`：裸主机名只匹配自身，`*.example.com` 只匹配子域（不包含 `example.com` 本身）。
- IP 字面量若为回环、链路本地（含 `169.254.169.254` 元数据地址）、私网、未指定或组播地址，**只有在该地址被逐字点名**时才允许——通配条目不能给它授权，本地 sidecar 场景除外。
- 校验期不做 DNS 解析，保证判定确定且离线；域名解析出的私网地址不在这一层拦截（见第 9 节剩余风险）。
- `RedirectPolicy` 限制跳数（默认 3）并对每一跳重新校验目标，禁止 `https → http` 降级；`HTTPBridge`、System One 与计算面 sidecar 的 `http.Client` 都设置该策略。
- 非空出向端点（System One、非 `cli` 适配器或 `bridge: http` 的计算 sidecar）而未配置任何主机时，`config.Load` 直接失败；装配期用 `netsafe.ValidateEndpoint` 再校验一次，运行期每次调用前复核。
- 计算 sidecar 的出向调用统一走 `bridges.PostJSON`：请求体 1 MiB、响应体 4 MiB、仅传输错误与 `5xx` 重试 1 次，错误只保留类型，不带 URL 或主机。协议见 `docs/compute-sidecar.md`。
- `cli` 适配器的 `endpoint` 是可执行程序名，不是 URL，因此不参与主机白名单；它受第 6 节的命令规则约束。
- 可选外部图引擎（`AGENTMEM_GRAPH_BACKEND=remote`）复用同一套出向约束：`AGENTMEM_GRAPH_REMOTE_URL` 的主机必须命中白名单，凭据只以环境变量名（`AGENTMEM_GRAPH_REMOTE_TOKEN_ENV`）引用并在启动时读取，超时后返回固定错误类别；缺 URL、缺令牌或主机未放行时**启动失败**，不静默退回内建实现。

## 5. 限流、超时与来源校验

- 单进程令牌桶：`AGENTMEM_RATE_RPS`（默认 20）/ `AGENTMEM_RATE_BURST`（默认 40），按 `RemoteAddr` 主机计。桶表上限 10000 个键并有定期清理，避免伪造源地址撑爆内存。
- HTTP 服务端超时（`internal/cli/root.go` 常量）：读头 5s、读 15s、写 30s、空闲 60s、`MaxHeaderBytes` 1 MiB；收到 `SIGINT`/`SIGTERM` 后最多 10s 优雅退出。
- 备份的下载、上传、创建与恢复通过 `http.ResponseController` 解除**该次请求**的写超时（上传同时解除读超时）：归档按设计是 GiB 级，全局 15s/30s 会在传输中途截断；其余路由仍受全局超时约束。
- 跨站来源：同源请求直接放行；跨源必须命中 `AGENTMEM_ALLOWED_ORIGINS`（精确匹配 scheme+host+port，不接受带路径的条目）。**不返回 CORS 响应头**——跨源控制台需要自行经同源反向代理转发。
- 安全响应头：`X-Content-Type-Options: nosniff`、`X-Frame-Options: DENY`、`Referrer-Policy: no-referrer`；JSON 响应额外带 `Cache-Control: no-store` 与 `Content-Security-Policy: default-src 'none'; frame-ancestors 'none'; base-uri 'none'`。控制台页面的两处例外见下。

### 内嵌控制台

- `GET /` 与 `/assets/*` 由 `internal/webui` 从二进制内嵌的 Vite 产物提供，与 `GET /healthz` 同属匿名可读白名单（`handlers.Console.Public` 是封闭清单）。其余路径仍先鉴权：未知路径在开启鉴权时先返回 `401`，通过鉴权后才落到 JSON `404`。
- 控制台可用 `AGENTMEM_CONSOLE_ENABLED=false` 关闭（默认 `true`）。关闭后 `internal/cli` 不装配控制台，`GET /`、`/assets/*` 与未知静态路径在通过鉴权后统一返回 JSON `404`（鉴权开启时未带令牌仍先得到 `401`），28 条 API 路由、权限矩阵、限流与 `/healthz` 全部不变；这是纯 API 部署的推荐姿态，也是对"公开文档面"这一暴露面的显式开关。控制台不在 `routePermissions` 内：它不是需要权限映射的路由，公开与否只由 `Console.Public` 与这个开关决定。
- 页面级 CSP 在 `serve` 启动时用内嵌 `index.html` 里唯一的内联脚本现算 SHA-256（`webui.Handler.CSP`），因此响应头不会与页面漂移；`web/index.html` 里的 meta 保留为纯静态托管时的兜底。两条 CSP 同时下发时按交集生效，所以"按路径选择策略"是页面能渲染的前提。
- 缓存策略是唯一的头部例外：`index.html` 为 `no-cache`，带内容哈希的 `/assets/*` 为 `public, max-age=31536000, immutable`；所有 JSON 响应仍是 `no-store`。
- 静态资源同样计入单进程限流（一次首屏加载数个请求），因此把 `AGENTMEM_RATE_RPS` 调得过低会连带拖慢页面。
- 文档页的试调用面板把 Bearer 令牌只放在 `sessionStorage`（键 `agentmem.token`，关闭标签页即失效），仅作为 `Authorization` 头发送，绝不进入 URL、草稿、`localStorage` 或日志；401/403/429 只呈现固定分类文案，网络错误不携带请求详情。写端点（`POST /v1/knowledge`、`POST /v1/migrate`、`POST /v1/computations`）必须先显式确认才能发送。

## 6. 文件与执行面

| 面 | 措施 |
|---|---|
| OKF 路径 | `internal/safepath` 拒绝 NUL、反斜杠、绝对路径、`..` 段、Windows 保留名、冒号、控制字符、尾部空格/点与超长 id；`Resolve` 做 `Clean` + `EvalSymlinks` + root 包含性校验，符号链接逃逸（文件本身或任一父目录）都会失败 |
| 原子写 | `os.CreateTemp`（`0o600`）+ `fsync` + `rename`，写完再提交 Git 路径 |
| 解析资源上限 | frontmatter 文档大小、YAML 节点数/深度、别名展开、目录条目数与总字节数都有上限；**不加 `KnownFields(true)`**，未知键与未知类型仍被接受（OKF 宽松兼容是硬约束） |
| 计算体（`sql`） | 只允许单条 `SELECT` / `WITH`；分号即拒绝；`pg_read_file`、`pg_ls_dir`、`dblink`、`lo_export`、`pg_sleep`、`set_config` 等副作用函数在词法层被拒；执行走只读事务与参数化绑定，行数上限来自 `AGENTMEM_COMPUTE_MAX_ROWS`（默认 100），整轮耗时由 `AGENTMEM_COMPUTE_TIMEOUT_MS` 的 context 兜住 |
| 计算体（`script` / `model` / `query`） | 正文只作为数据经 stdin 或 JSON 字段交给 sidecar，绝不进入命令行或 shell；限制为 1 MiB、拒绝 NUL，YAML 正文拒绝多文档；`body_digest` 不符则拒绝展示数值。**sidecar 即执行沙箱边界**：以最小权限运行、凭据最小化，正文不会在本进程执行 |
| 备份归档 | 固定命名 `agentmem-backup-YYYYMMDDTHHMMSSmmmZ.tar.gz`，并断言 `filepath.Base(name) == name`；解包拒绝绝对路径、`..`、反斜杠、NUL、硬链接/符号链接与未知/重复成员，逐成员核对 `size` 与 `sha256`；解压总量上限 16 GiB；归档目录 `0700`、文件 `0600`，不加密、不签名（跨信任域传输由运维自行加密） |
| 备份上传 | 仅 `application/gzip`（否则 `415`）；`MaxBytesReader` 4 GiB（超限 `413`）；临时文件建在 `AGENTMEM_BACKUP_DIR` 内、校验通过才 `rename`，失败即删除；同名归档不可覆盖（`409`）；创建的归档不含 `.env`、DSN、令牌与审计流水 |
| CLI 桥接 | 命令必须是裸可执行程序名（`^[A-Za-z0-9_][A-Za-z0-9_.-]*$`），永不经过 shell；参数拒绝控制字符与 shell 元字符但允许 UTF-8；外部进程 stderr 不进入错误、日志或响应 |
| 请求体 | `Content-Type: application/json` 必需，`MaxBytesReader` 4 MiB，`DisallowUnknownFields`，拒绝尾随数据；`top_k` 上限 100，`limit` 1–1000（默认 20） |

## 7. 错误脱敏

对外只暴露固定分类文案与稳定状态码：

```json
{"error": "internal error"}
{"error": "write rejected"}
{"error": "computation rejected", "envelope": { "...": "..." }}
```

- 不再有 `err.Error()` 回显；`pgx`/GORM 错误可能携带完整 DSN 与 SQL 参数。
- 内部 `slog`（JSON 到 stderr）只记录 `class` 与错误类型 `%T`，不记录正文、PII、凭据或 SQL 参数。
- 认证/权限失败日志按秒节流并汇总 `suppressed` 计数，避免刷屏式拒绝变成日志 DoS。
- 计算失败时 `envelope` 永不携带 `display_value`，`verdict` 的 `reasons` 只给类别。

## 8. 生产 fail-closed 清单

`AGENTMEM_MODE=production` 时 `config.Load` 强制：

1. `AGENTMEM_AUTH_ENABLED=true` 且至少一枚令牌；
2. `AGENTMEM_PG_DSN` / `AGENTMEM_VECTOR_DSN` 不得包含 `sslmode=disable`；
3. 非空出向端点必须配置 `AGENTMEM_EGRESS_ALLOWED_HOSTS`；`AGENTMEM_GRAPH_BACKEND=remote` 时 `AGENTMEM_GRAPH_REMOTE_TOKEN_ENV` 指向的环境变量在进程环境中必须已设置（只存变量名，不存令牌）；
4. 其余校验（adapter kind 白名单、ACL 可见性枚举、限流取值范围、frontmatter 上限）与模式无关，始终生效。

容器与交付面：镜像以非 root 用户运行且仅 `/app/data` 可写，运行时镜像随 Alpine 版本刷新 CA bundle；`docker-compose.yml` 把 `8080` 与 `5432` 绑定在 `127.0.0.1`，容器内仍监听 `0.0.0.0`（容器网络所需）。CI 默认仅 `contents: read`，`persist-credentials: false`；GitHub Release 资产上传用 `github.token`，镜像推送用 `DOCKERHUB_TOKEN` / `QUAY_TOKEN` / `ARIACOMPUTE_TOKEN` 三个仓库 secret，分别只授 DockerHub、Quay.io 与 GHCR 的写权限（需定期轮换；见 `SECURITY.md` 的剩余风险）。

信任库：Go 1.27.3 内置 `crypto/x509` 的 eMudhra（emSign）弱中间 CA 屏蔽列表。`make check-trust-store` 在离线环境按 2 个根 + 8 个中间证书的 SHA-256 指纹扫描系统/镜像 CA bundle，退出码 `0` 干净、`1` 命中、`2` 无法读取；不做网络探测（正向/拦截代理会产生误判）。

## 9. 威胁模型与剩余风险

| 威胁 | 现状 | 处理 |
|---|---|---|
| 未授权读写 | 网络可达即可访问 | 已修复：Bearer + 权限矩阵；生产强制开启 |
| 请求自报身份（越权读私有文档） | `subject` 来自请求体/查询串 | 已修复：主体仅由中间件注入 |
| 私有文档存在性泄露 | 404 与 403 可区分 | 已修复：统一 404 文案 |
| 图接口绕过 ACL | 邻居/路径/检索可能返回未授权节点 | 已修复：读路径先 `CheckACL` 过滤再计数与返回；私有节点与不存在统一 404 |
| 外部 Agent 经 MCP 改知识 | 工具清单可扩展 | 已修复：写工具默认不登记（`AGENTMEM_MCP_WRITE=false`），开启后逐工具校验 `knowledge:write` / `graph:write` / `compute:run` / `migrate:run`，且与 REST/CLI 共用同一 `service` 与 ACL |
| 令牌泄露 | 摘要写在版本化 `.env` | 缓解：只存摘要；`.env` 被 gitignore；建议按环境注入 `AGENTMEM_AUTH_TOKENS` |
| 内部错误/DSN 泄露 | 直接回显 `err.Error()` | 已修复：分类文案 + 类型日志 |
| SSRF（System One / HTTP 桥接） | 任意 URL | 已修复：装配期白名单 + 逐跳复检 + 私网字面量默认拒绝 |
| DNS 重绑定 / 白名单域名解析到私网 | 校验期不解析 DNS | **部分覆盖**：白名单本身即信任边界，运维只能登记可信域名 |
| 路径穿越 / 符号链接逃逸 | 直接 `filepath.Join` | 已修复：`safepath` 双侧解析 |
| 归档下载即全量知识外泄 | 归档含全部正文与 Git 历史 | 缓解：下载要求 `audit:read`；归档不加密、不签名，安全边界是备份目录权限（`0700` / `0600`），跨信任域传输由运维加密 |
| 恶意归档（篡改 / 解压炸弹 / 成员穿越） | 客户端可上传任意 `.tar.gz` | 已修复：仅 `migrate:run`；逐成员核对 `size` + `sha256`、成员名白名单、拒绝链接与非常规文件、解压总量 16 GiB、上传 4 GiB，校验通过才落盘 |
| 上传覆盖既有归档 | 同名文件可被替换 | 已修复：归档名固定形状且同名返回 `409`，临时文件 `rename` 不覆盖已发布归档 |
| 备份与在线写入并发 | 没有跨进程锁 | **设计取舍**：进程内单飞；CLI 与 `serve` 同时操作同一 bundle 需先停写（见 `docs/backup.md` 运行手册） |
| 资源耗尽（解析、行数、连接） | 无上限 | 已修复：大小/节点/深度/行数/超时上限 |
| 计算体内危险函数 | 仅关键字黑名单 | 已修复：补充文件、网络、会话与导出类函数 |
| 计算 sidecar 越权执行 | 非 SQL 正文由外部进程解释 | **部分覆盖**：出向主机白名单、逐跳复检、`body_digest` 回执校验；sidecar 自身权限与沙箱由部署方保证 |
| 计算回执伪造 | sidecar 可编造数值 | 缓解：job id / result / display value 全由 Go 侧重算，`body_digest` 不符即拒绝展示 |
| 单点暴力破解 | 无限制 | 缓解：每客户端令牌桶 + 日志节流 |
| 多实例限流绕过 | 单进程内存桶 | **未覆盖**：需前置网关或服务网格限流 |
| 令牌热轮换/集中吊销 | `AGENTMEM_AUTH_TOKENS` 静态 | **未覆盖**：改配置后重启；多租户建议前置 IdP |
| CLI 自声明主体 | `--subject` 不经令牌校验 | **设计取舍**：CLI 属本地可信运维面；存储层仍拒绝匿名写并校验 owner；不要把 CLI 暴露给不受信调用方 |
| 供应链钉版本 | actions 仍为浮动 tag | 部分覆盖：最小权限 + dependabot；完整 commit SHA 需先核验 |
| 基础镜像漂移 | 浮动 tag | 部分覆盖：固定 Alpine 主版本并每次构建刷新 CA；digest 钉住待补 |

## 10. 验收

```bash
go test ./... -count=1                 # 全离线，含 auth/safepath/netsafe 与鉴权矩阵
go vet ./...
go build -o bin/agentmem ./cmd/agentmem
go run ./cmd/agentmem validate --env .env.example
make check-boundaries
make check-trust-store
make e2e                                # 真实二进制驱动 CLI + HTTP，全离线
cd web && bun test && bun run build     # 端点表镜像、13 语言译文、CSP 与单色守卫
make web-audit                          # impeccable 源码级检查，版本由 lockfile 固定
```

`internal/handlers/http_test.go` 覆盖匿名写、越权、伪造 `subject`、401/403、错误脱敏、限流、Origin、严格 JSON 与参数边界；`internal/okf`、`internal/vcs`、`internal/bridges`、`internal/compute`、`internal/meta` 各自带有对应的离线回归用例。
