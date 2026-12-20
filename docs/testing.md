# 测试与覆盖率

本仓库把「每个包的语句覆盖率 100%」当作可执行门禁，而不是一次性报告。

```bash
make cover           # go test ./... -covermode=atomic + 门禁
make test            # 只跑测试，不产出 profile
```

## 1. 口径

- **按包统计的语句覆盖率**：`go test ./... -count=1 -covermode=atomic -coverprofile=coverage.out`。
  每个测试二进制只插桩自己的包，因此「包 100%」等价于「这个包有充分的包内测试」。
- **不使用 `-coverpkg=./...`**：那会把「被别的包的测试顺带跑到」也算作覆盖，
  掩盖包内测试缺失。典型例子是 `internal/service/mcp_backend.go`：它只在
  `handlers` / `cli` 的测试里被调用，按包统计时必须由 `service` 自己的测试触碰。
- **包集合完整性**：门禁同时对照 `go list ./...`，任何包在 profile 中缺席
  （没有测试文件）即失败，新增包无法静默绕过。
- 覆盖率是**语句**覆盖率（`go tool cover` 的定义），不是分支覆盖率；分支质量靠
  用例本身的行为断言保证，见第 4 节。

## 2. 门禁脚本

`scripts/coverage` 解析 profile 并按包聚合，输出明细与总计：

```bash
go run ./scripts/coverage -profile coverage.out
go run ./scripts/coverage -profile coverage.out -min 99
go run ./scripts/coverage -profile coverage.out -exclude exceptions.txt
```

| 退出码 | 含义 |
|---|---|
| `0` | 所有（未被排除的）包达到阈值 |
| `1` | 有包低于阈值，或有包没有覆盖数据 |
| `2` | 参数、profile 或排除文件不可用 |

排除文件每行形如 `<package-prefix>:<reason>`，空行与 `#` 注释被忽略；条目必须带
理由，且必须命中真实包（过期的排除项同样失败）。**当前仓库不需要任何排除项**，
这是刻意维持的约束：新增排除项必须在同一个提交里说明「为何离线不可测」以及
「由哪条作业覆盖」。

`make cover` 会先跑全量测试再执行门禁；CI 的 `go` job 在 `go test` 之后调用它。

### 运行前提

- **不要求非 root**：root 容器持有 `CAP_DAC_OVERRIDE`，`chmod` 制造的拒绝场景不会生效；
  原先依赖 DAC 的断言已全部改为包内可注入接缝（见第 5 节），root 与非 root 下门禁口径一致。
- `scripts/coverage` 检测到 `geteuid() == 0` 时会在 stderr 打印一条 root 提示，说明结果不受
  权限跳过影响；若仍有包低于阈值，应先按 profile 中 `count == 0` 的条目核对未覆盖语句
  （`go tool cover -func` 亦可），不要直接归因于「缺少测试」。退出码仍为 0/1/2。
- 非 root 沙箱若 `.git` 属主为 root，`go list` 的 VCS stamping 会失败；此时用
  `GOFLAGS=-buildvcs=false make cover` 绕开这一沙箱工件，它不是仓库缺陷。

## 3. 数据库层用替身

`internal/meta` 的生产存储是 PostgreSQL + GORM，但离线测试不启动数据库：

- `internal/meta/postgres_mock_test.go` 的 `newMockStore` 用 `sqlmock` +
  `gorm.Open(postgres.New(postgres.Config{Conn: db}))` 构造真实的 GORM 句柄，
  再脚本化 SQL 期望。副作用是 SQL 拼装、事务边界、空集合分支与错误映射全部可测。
- 每个用例结束都断言 `mock.ExpectationsWereMet()`，避免「脚本化但没执行」的假覆盖。
- `TestPostgresIntegration` 由 `AGENTMEM_TEST_PG_DSN` 门控，仍只属于每日
  `postgres-integration` 作业：替身证明代码路径，真实数据库证明 SQL 语义，两者互补。
- 黑盒套件也可选连真实 PG：`E2E_PG_DSN` / `--postgres-dsn` 把同一套 CLI/HTTP 用例
  切到预置库（每次重建；主库带 `orders` fixture，restore/merge 用 `_restore` /
  `_merge` 库），验证启动与健康状态、跨进程元数据和恢复隔离；它不代替
  `postgres-integration` 的 SQL 语义细查。
- `sqlmock` 已是直接依赖（`go.mod`），不引入新的下载或网络需求。

## 4. 用例质量

- 新增用例必须断言**行为**：状态码、固定错误文案、错误码、不落盘、不泄露、
  `mock.ExpectationsWereMet()`。只调用函数凑覆盖率的用例不接受。
- MCP 与 HTTP 的错误路径优先断言「固定分类文案」，因为对外契约就是那几句话。
- 脱敏约束由源码守卫测试强制：`internal/router` 的 `TestRawErrorTextStaysOutOfRouterSources`
  用 AST 扫描非测试源码，禁止 `.Error()` 直接拼进对外字符串（对外只允许 `redactError`
  的固定分类）；同文件的正控用例证明守卫本身能命中泄漏片段。该守卫只覆盖
  `internal/router` 的字面 `.Error()`，不覆盖 `fmt.Sprint(err)` 等隐式格式化。
- 并发与超时用例不依赖固定 `sleep`：用通道、注册状态轮询或可缩短的间隔变量。

## 5. 接缝与死代码

为了覆盖「在当前 API 下不可达」的防御性语句，允许两种手段，且都必须在此登记：

**包级接缝（默认为生产实现）**

| 接缝 | 位置 | 用途 |
|---|---|---|
| `randRead` | `internal/mcp/session.go` | 会话 id 的熵源失败分支 |
| `mcpSSEPingPeriod` / `mcpSSEMaxLifetime` | `internal/handlers/mcp.go` | 事件流心跳与寿命分支（默认 15s / 5min） |
| `scanRow` | `internal/meta/postgres_exec.go` | `(*sql.Rows).Scan` 失败分支 |
| `encodeNode` | `internal/okf/frontmatter.go` | YAML 节点编码失败分支 |
| `newRequest` | `internal/router/systemone.go` | 请求构造失败分支 |
| `parseURL` | `internal/graph/remote.go` | 已被 `netsafe` 校验后的解析失败分支 |
| `nodeFrom` | `internal/graph/writer.go` | 已通过 `SetGraph` 后的转换失败分支 |
| `mkdirAll` / `writeFile` / `stageFile` | `internal/vcs/git.go` | `Commit` 的目录创建、写入与 staging 失败分支 |
| `readDir` / `walkDir` | `internal/okf/bundle.go` | 索引重建的目录读取与 `List` 的遍历失败分支 |
| `bundlePut` | `internal/store/okfstore.go` | 正文写入失败分支 |
| `bundleGet` | `internal/adapter/okf.go` | 不可读概念被跳过的容错分支 |
| `writeFile` / `renameFile` | `internal/meta/file_fake.go` | 快照写入与改名失败分支 |
| `makeResourceDir` / `createResourceTemp` / `renameResource` | `internal/store/resource.go` | 资源文件原子写的目录、临时文件、改名失败分支 |
| `absPath` | `internal/config/config.go` | 备份目录不得位于 `git.root` 内：工作目录消失时的 `filepath.Abs` 失败分支 |
| `now` / `createTemp` / `mkdirTemp` / `renamePath` / `linkPath` / `removePath` / `removeAll` / `mkdirAll` / `walkPath` / `relPath` / `openPath` / `openCreate` / `readPath` / `writePath` / `statPath` / `readDirPath` / `chmodPath` / `writeTo` / `closeFile` / `syncFile` / `marshalJSON` / `marshalIndent` / `newTarWriter` / `newGzipWriter` | `internal/backup/fs.go` | 归档创建的写入/同步/排他发布（硬链接与无硬链接回退）失败、bundle 遍历与解包错误、manifest 编码与 tar/gzip 构造失败分支 |
| `MaxUploadBytes` / `maxManifestBytes` / `maxMetadataBytes` / `maxExtractBytes` / `maxArchiveMembers` | `internal/backup/fs.go` | 上传、成员与解压总量上限（测试下调，避免分配 GiB 级内存） |
| `openBundle` / `newGitRepo` / `absPath` / `tempDir` | `internal/service/backup.go` | exact 恢复后重新打开 OKF/Git、路径解析与临时目录失败分支 |
| `startBackupScheduler` / `backupRun` | `internal/cli/root.go` | `serve` 仅在启用时启动调度器，以及每次 tick 的归档 + 保留裁剪 |
| `geteuid` | `scripts/coverage/main.go` | root 提示的开关（默认取真实进程身份） |

既有接缝（`assemble`、`assembleService`、`buildAuth`、`mcpStdin`、`osExit`、`okf.createTemp` 等）保持原样。

**删除的死代码**

| 位置 | 原因 |
|---|---|
| `handlers.writeMCPFailure`、`cli.mcpFailurePayload`、`mcp` 协议编解码 | 固定结构体/字符串的 `json.Marshal` 不可能失败 |
| `okf.Marshal` 的 `encoder.Close` 分支 | 写入 `bytes.Buffer` 的 Close 不会失败 |
| `meta.PostgresStore.GraphNeighbors` / `PruneGraphNodes` 的 `json.Marshal([]string)` 分支 | 编码 `[]string` 不可能失败 |
| `meta.shortestPathByLevel` 的重复 parent 检查 | 与 `visited` 同时置位，重复边已由 default 分支处理 |
| `web/src/main.js` 的 `loadStatus` catch | `loadStatusSnapshot` 用 `Promise.allSettled`，两个探针失败都进快照，不会 reject |
| `web/src/views/backup.js` 表格的标量单元格分支 | 所有调用方都传节点，标量分支从未执行（表格改为直接接收节点） |

删除后均由 `go vet`、`go test ./...`、`make e2e`、`cd web && bun test` 验证语义未变。

## 6. 分层

| 层次 | 位置 | 关注点 |
|---|---|---|
| 包内单元测试 | 各 `internal/*` | 边界、错误映射、不变量 |
| 数据库替身 | `internal/meta` | SQL 拼装、事务、行扫描 |
| 黑盒验收 | `scripts/e2e.sh` | 真实二进制、真实 HTTP、CLI 与 MCP 传输 |
| 覆盖率门禁 | `scripts/coverage` | 包级 100%、缺包检测、排除策略 |
| Web 控制台 | `web/tests` | 视图渲染、壳层动作、请求构造、覆盖率门禁 |

`make e2e` 的 `G09` 用一份故意不达标的 profile 证明门禁会失败，`G10` 证明
`make cover` 同时接在 `Makefile` 与 CI 上。两者在 `--no-gates` 下同样执行——它们证明的
正是「门禁仍在」，若随慢门禁一起跳过，摘掉 `make cover` 后 CI 会保持全绿。

## 7. Web 控制台覆盖率

`web/bunfig.toml` 把覆盖率直接变成 `bun test` 的门禁：

```toml
[test]
coverage = true
coverageThreshold = 1.0
coveragePathIgnorePatterns = ["tests/**"]
```

- **口径**：Bun 的 V8 覆盖统计 `web/src/**` 的行与函数，`tests/**` 是脚手架不计入。
  任一源文件低于 100% 行或 100% 函数，`bun test` 以退出码 1 结束；CI 的 web job 与本地
  `cd web && bun test` 都是这条门禁，不需要额外的 `--coverage` 参数。
- **用例形态**：`node:test`（零新增依赖）。`tests/helpers/dom.mjs` 提供 `installDom()`：安装
  并还原 `document` / `window` / 可选 `fetch`，`FakeNode` 覆盖 classList、dataset、属性、
  事件派发与 `querySelectorAll`。视图测试直接调用导出的 `render*`；壳层测试用带查询串的
  动态 `import('../src/main.js?case=…')` 为每个场景取一份新模块实例。
- **断言质量**：错误路径断言固定文案且不泄露请求 URL；归一化后的调用记录不把点击事件算作
  动作参数（`isEvent` 过滤），否则 `deepEqual` 只会比较事件对象。
- **当前**：23 个 spec / 210 条用例，行与函数均为 100%。新增分支必须同时覆盖正常与异常路径。
  用例数在改动 `web/tests/**` 后要在这里同步；`web/tests/security.test.mjs` 除 CSP 断言外还对
  `web/src/**` 做源码扫描，先剥离注释、字符串/模板文本与正则字面量再匹配真正的 DOM sink 使用
  （含 `writeln`、引号与模板字面量两种形式的计算属性键、裸 `insertAdjacentHTML`，纯模板文本与
  数组字面量仍不误报）并带行号，把「控制台只经 DOM 节点渲染、不解析标记字符串」钉成机检不变量；
  `web/tests/style.test.mjs` 的「element-level rendering invariants」把元素级渲染修复（字号下限、
  docs 行宽、无边框滚动容器、h1→h2→h3 大纲）也钉成可机检断言：按级联（`!important`、特指度、
  源序）解析全部匹配规则（含 `@media` / `@container`）的最终值，字号门禁把 `font` 简写展开为
  `font-size` 长属性，手机顶栏/表格的值断言走级联解析而非文本正则（正则只用于「媒体块存在」这类
  结构事实），断点钉在 ≥650px 覆盖 621–650px 溢出空档；随 `bun test` 与 `make web-audit` 一起运行。
