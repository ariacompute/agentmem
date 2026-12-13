# 数据备份与恢复

备份把**权威数据**打成一个可校验的 `.tar.gz`：OKF+Git bundle（正文、frontmatter、
`index.md` / `log.md`、资源文件与完整 `.git` 历史）加四张结构化元数据表。RAG 投影、
图邻接索引、向量与审计流水**不进入归档**，恢复后由迁移/重建补齐。

```
agentmem-backup-20261202T101500123Z.tar.gz
├── manifest.json   格式、版本、创建时间、git_head、计数、两个成员的 size/sha256
├── metadata.json   concepts_meta · acl · engine_fingerprints · migration_cursors
└── bundle.tar      OKF+Git 根目录（含 .git、index.md、log.md、资源文件）
```

- 归档名固定为 `agentmem-backup-YYYYMMDDTHHMMSSmmmZ.tar.gz`（UTC，毫秒），按名称即可稳定倒序；
  HTTP 入口一律只接受这一形状，`..`、路径分隔符与绝对路径一律拒绝；唯一的例外是 CLI 的
  `restore --in`：含路径分隔符时按文件路径处理（见第 2 节）。
- 每个成员在 `manifest.json` 中登记 `size` 与 `sha256`。`verify-backup` / 上传 /
  恢复都会按 manifest 逐成员校验：重复成员、未知成员、大小或摘要不符、超解压上限、
  路径穿越、绝对路径、反斜杠、NUL、硬链接/符号链接都会让归档被拒绝。
- 归档**不加密**：目录 `0700`、文件 `0600`，安全边界依赖文件系统权限；归档内不含 `.env`、
  DSN、令牌、审计流水或任何结果值。

## 1. 配置

| 键 | 默认 | 说明 |
|---|---|---|
| `AGENTMEM_BACKUP_ENABLED` | `false` | `serve` 是否启动定时备份；关闭时手动备份仍可用 |
| `AGENTMEM_BACKUP_INTERVAL_MS` | `21600000` | 定时间隔，60 000–604 800 000 ms（1 分钟–7 天） |
| `AGENTMEM_BACKUP_DIR` | `./data/backups` | 归档目录；不能位于 `git.root` 内 |
| `AGENTMEM_BACKUP_KEEP` | `7` | 保留份数，1–365；新建归档后按名称倒序裁剪 |

`enabled=false` 时仍校验边界值（与 graph 一致）。目录在首次写入时创建为 `0700`。
CLI 的 `--out` / `--dir` 只覆盖本次调用的目录，不改变 `.env`。
同一毫秒内的第二次创建会把时间顺延到下一个空闲毫秒（最多 1000 次），不覆盖已有归档。

`serve` 在启用时启动一个进程内单飞调度器：同一时刻只允许一个备份或恢复；
`Ctrl-C` 退出时 `Stop()` 不再触发。失败只记 `slog.Warn`，不会拖垮 HTTP 服务。
**没有跨进程锁**：CLI 与 `serve` 同时写入时由运维先停写（见第 7 节）。

## 2. CLI

```bash
agentmem backup        --env .env [--out DIR] [--keep N]
agentmem backups       --env .env [--dir DIR]
agentmem restore       --env .env --in NAME|PATH [--mode auto|exact|merge]
                       [--conflict archive|skip|fail] [--dry-run] [--force]
agentmem verify-backup --in FILE
```

- `backup` 输出新归档的 `Record`（名称、时间、字节数、`git_head`、计数）。
- `backups` 输出 `{status, archives}`；`status` 与 HTTP 的 `GET /v1/backup` 同一份结构。
- `restore` 的 `--in` 含路径分隔符时按文件路径处理，否则按 `AGENTMEM_BACKUP_DIR` 内的归档名。
  `auto` 是默认模式；`--dry-run` 只计算并返回报告，不写正文、元数据或 Git。
- `verify-backup` 不读配置、不连数据库，可在别的机器上检查从别处拷来的归档。

所有命令沿用 CLI 契约：成功打印 JSON 并以 0 退出；缺参、非法枚举、归档不存在、
目标非空等以可读错误和退出码 1 结束。

## 3. HTTP

| 方法 + 路径 | 权限 | 行为 |
|---|---|---|
| `GET /v1/backup` | `audit:read` | 调度状态 + 最近一次结果 + 归档列表（≤100）+ 上传上限 |
| `POST /v1/backup` | `migrate:run` | 立即备份，`201` + `Record`；忙或目标毫秒已被并发写入占用时 `409` |
| `GET /v1/backup/archive?name=` | `audit:read` | 流式下载；名称非法 `400`，不存在 `404` |
| `PUT /v1/backup/archive?name=` | `migrate:run` | `application/gzip` 原始上传；校验后落盘；损坏 `400`、同名 `409`、超限 `413`、类型不符 `415` |
| `POST /v1/backup/restore` | `migrate:run` | `{name, mode, conflict, dry_run, force}`；`200` 报告；忙 `409`；`name` 必须是 `AGENTMEM_BACKUP_DIR` 内的规范名 |

- 下载、上传、创建与恢复都通过 `http.ResponseController` 解除全局 15s/30s 读写超时，
  否则大归档会被服务端超时截断。
- 上传临时文件建在 `AGENTMEM_BACKUP_DIR` 内，校验通过后用硬链接（`os.Link`）发布到规范名称：
  链接是原子的且从不覆盖，同名并发写入只能有一个成功，另一个得到 `409`。不支持硬链接的文件
  系统回退为「先 `stat` 再 `rename`」，该路径仍有理论竞态，只会在这种挂载上出现。失败或校验
  不通过即删除临时文件；上限 4 GiB（`backup.MaxUploadBytes`）。归档发布后名称不可覆盖。
- 恢复的 `name` 含路径分隔符或绝对路径一律 `400 name must be a canonical archive name`，
  该判断发生在任何磁盘访问之前，因此存在与不存在的路径回答相同；路径能力只留给 CLI 的
  `restore --in`（第 2 节）。
- `GET /v1/backup` 的每条归档都从 manifest 读取 `git_head` 与 `counts`；同一进程内按
  名称 + 大小 + mtime 缓存，轮询不会重复打开 gzip。manifest 读不出来时该条按 0 计数、
  `git_head` 为空、`manifest_unreadable=true`，并记一条只含错误类型的告警——列表与
  `--keep` 裁剪继续可用，控制台在 Bodies 列显示「不可读」而不是 0。
- 1000 个连续毫秒都被占用意味着时钟或目录不是进程预期的状态，属内部/环境异常而非冲突，
  创建返回 `500 no free archive name in the backup directory`（`backup.ErrNameExhausted`）。
  该 500 用一句固定文案点明原因，不回显路径、时间戳或 store 文本。
- 错误正文固定：`400 backup request rejected` / `400 name must be a canonical archive name` /
  `404 archive not found` / `409 backup is busy or the archive already exists` /
  `413 archive exceeds the upload or extraction limit` / `415 Content-Type must be application/gzip` /
  `500 internal error` / `500 no free archive name in the backup directory`。日志只记 `class`
  与错误类型，不回显路径或归档内容。

控制台的 **Backup** 视图（`?view=backup`）消费同一组端点：状态卡、归档表与下载、
立即备份、文件上传，以及带二次确认的恢复表单与报告。令牌只经 `Authorization` 发送；
下载走 `fetch → Blob → 临时 <a download>`，令牌不进 URL。二进制上传/下载在 API 文档的
try-it 面板中标记为 `raw`，只显示说明而禁用发送。

## 4. 恢复语义

| 模式 | 适用 | 行为 |
|---|---|---|
| `auto`（默认） | 不确定目标是否为空 | 目标正文为 0 且元数据无 concept 时选 `exact`，否则 `merge` |
| `exact` | 迁移/灾难恢复 | 要求目标为空（只含 `.git` 视为空）或 `--force`；整目录换入后重新打开 OKF 与 Git，导入四张表（`Replace`），再校验每个 `content_hash` 与正文 |
| `merge` | 增量合并 | 解出 bundle，逐概念按 `content_hash` 决定 apply/skip/fail；正文经 `OKFStore.Put` 重写，资源经 `ApplyResource`；只导入 ACL/指纹/游标 |

冲突策略只影响 `merge` 中**双方都有且 hash 不同**的概念：

- `archive`（默认）：归档赢，覆盖目标正文并产生新提交；
- `skip`：保留目标，计入 `skipped`；
- `fail`：遇到第一个冲突即返回 `backup: restore conflict`，不写任何正文。

恢复报告（`RestoreReport`）包含 `mode`、`dry_run`、`source`（时间/`git_head`/计数）、
`applied` / `skipped` / `conflicts` / `mismatched`、`metadata`（四张表导入数）、
最多 100 条 `actions` 与 `reindex_required`。`mismatched` 表示归档元数据的
`content_hash` 与正文不一致：正文权威，恢复不失败，但会如实计数。

`exact` 后若图投影已装配，会尝试重建；失败只告警并置 `reindex_required=true`。
`merge` 不合并归档的 Git 历史，只按概念产生新提交；大批量迁移优先 `exact`。

## 5. 运行手册

推荐顺序：**先停写 → 校验 → 备份当前状态 → 恢复 → 验证 → 重建投影**。

```bash
# 1) 停写：停掉 serve 或让上游不再写入；CLI 与 serve 不要同时操作同一 bundle
# 2) 校验待恢复的归档（可在别的机器上做）
agentmem verify-backup --in /backups/agentmem-backup-20261202T101500123Z.tar.gz

# 3) 恢复前的安全网：当前状态再打一份
agentmem backup --env .env --out /backups/pre-restore

# 4a) 空目标精确恢复（保留归档的 Git 历史）
agentmem restore --env .env --in /backups/agentmem-backup-20261202T101500123Z.tar.gz --mode exact

# 4b) 已有目标的合并恢复：先 dry-run，再按归档赢落地
agentmem restore --env .env --in agentmem-backup-20261202T101500123Z.tar.gz \
  --mode merge --conflict archive --dry-run
agentmem restore --env .env --in agentmem-backup-20261202T101500123Z.tar.gz \
  --mode merge --conflict archive

# 5) 验证：读概念、查 Git 历史
agentmem concepts --env .env
git -C data/bundle log --oneline -5

# 6) 补齐投影（RAG 与图索引不在归档内）
agentmem migrate --env .env --direction canonical_to_rag
agentmem graph reindex --env .env
```

回滚：`exact` 会把旧目录改名为 `<root>.agentmem-old-<nano>` 并在成功后删除；失败时自动
改回。恢复前那份 `pre-restore` 归档就是最终回滚点。恢复后出现 `reindex_required=true`
不影响正文读取，但图与 RAG 结果在重建前可能陈旧。

## 6. 容量与限制

| 项 | 值 |
|---|---|
| 单次上传 | 4 GiB（HTTP `MaxBytesReader` 与 `backup.Import` 双重限制） |
| 解压总量 | 16 GiB（`maxExtractBytes`，包级变量；测试可下调） |
| 外层成员数 | 200 000 |
| manifest / metadata 成员 | 1 MiB / 256 MiB |
| 归档列表 | 最多 100 条（`GET /v1/backup` 截断） |
| 报告动作 | 最多 100 条 |
| 保留份数 | 1–365，按名称倒序裁剪；正在写的临时文件不参与匹配 |

控制台下载经 `Blob` 占内存，超大归档建议用 CLI 或 `curl`。定时最短 1 分钟，因此
不做秒级 e2e；调度器由包内单测覆盖启动、停止、单飞与失败告警，`AGENTMEM_BACKUP_ENABLED=true`
档位的对外策略与手动路径由 e2e `H89` 覆盖。

## 7. 安全边界

- **不加密、不签名**：归档只依赖目录/文件权限；需要跨信任域传输时由运维自行加密
  （例如 `age` / `gpg`），本服务不持有密钥。
- **路径**：HTTP 的归档名（下载、上传、恢复）先过 `backup.ValidName` 与
  `filepath.Base(name) == name`，恢复也只从 `AGENTMEM_BACKUP_DIR` 解析；CLI 的 `restore --in`
  是唯一的路径入口。解包拒绝绝对路径、`..`、反斜杠、NUL、硬链接与符号链接；
  恢复目标由配置决定，客户端不能指定。
- **内容**：归档只含 bundle 与四张元数据表，不含 `.env`、DSN、令牌、审计流水、
  SQL 参数值或结果值；HTTP 响应不返回文件系统路径。
- **并发**：只有进程内单飞。多实例共享同一 bundle/备份目录不受支持；CLI 与 `serve`
  同时操作时需要先停写。
- **权限**：备份读 `audit:read`，创建/上传/恢复 `migrate:run`。不新增权限码；
  控制台仍需 Bearer 令牌，页面本身仍是匿名可读的静态资源。

## 8. 与 `pg_dump` 的差异

| | agentmem 备份 | `pg_dump` |
|---|---|---|
| 范围 | OKF+Git 正文与历史 + 四张元数据表 | 整个 PostgreSQL 数据库 |
| 权威 | 正文在 Git，元数据是派生状态 | 数据库即权威 |
| 投影 | 不导出，恢复后重建 | 取决于库内容 |
| 审计 | 不导出 | 默认导出 |
| 可读性 | 标准 `tar.gz` + JSON + `bundle.tar` | SQL / 自定义格式 |
| 用途 | 实例迁移与灾难恢复 | DBA 级数据库快照 |

两者不是替代关系：需要保留审计流水或做整库时间点时，仍应使用 `pg_dump`；
agentmem 的归档保证的是**可校验、可移植、能保留 Git 历史的知识快照**。
