# 变更记录

## 0.24.1 - 2027-01-02

- `wechat.creator` 开始保留视频号资料头像；
- 视频号视频的 `author.avatar_url` 也使用资料头像；
- 数据源为视频号助手资料头部的 `.finder-info-container img.avatar`，页面未提供时保持 null；
- `wechat.videos.crawl` 升级到 0.9.0，`wechat.creators.crawl` 升级到 0.2.0；
- 测试通过。

## 0.24.0 - 2027-01-02

- 新增 `wechat.creator` canonical 数据集（schema `1.0.0`）：视频号作者资料、粉丝数和视频数；
- `wechat.videos.crawl` 投影同时输出 `wechat.creator`；
- 新增 `wechat.creators.crawl` workflow 的投影入口（与视频号 crawl 共享实现）；
- 该能力是通用平台数据能力，不包含 dayushijie 用户/角色绑定逻辑；
- 全量 core 测试通过。

## 0.23.0 - 2027-01-02

- 媒体归档新增访问 API：
  - `GET /media` 返回 manifest；
  - `GET /media/lookup?url=...` 按原始 URL 查找归档对象；
  - `GET /media/{sha256}` 返回归档文件本体；
  - 复用 dataset API 的 consumer 认证、限流和 JSONL 审计。
- `lionrpa-media-archive` 新增 `-prune` 清理模式：删除不再被 canonical 引用的 manifest 条目和孤立对象文件；不能和 `-refresh`/`-limit`/`-datasets` 组合；
- 真实清理删除 5 个旧孤立文件；live API 验证 `/media/lookup` 和 `/media/{sha256}` 返回 200；
- 全量 core 测试通过。

## 0.22.0 - 2027-01-02

- 新增媒体归档命令 `lionrpa-media-archive` / `ops/mediaarchive`：
  - 扫描 canonical 数据的封面、头像、图片和媒体 URL；
  - 内容寻址写入 `<datasets.store_root>/.media/objects/<sha256>.<ext>`；
  - 写 `.media/manifest.json`，记录 SHA-256、大小、类型、引用和失败；
  - 默认阻止 loopback/私有/链路本地/CGNAT 地址，限制单文件大小并拒绝 HTML；
  - WeChat 全 datasets 实数据归档 170 个对象、约 70MB、失败 0；
  - 生产部署包新增 `lionrpa-media-archive.service` + `.timer`（每天 03:30 + jitter）。
- `wechat.comment` 投影支持 workflow 的 `comments_truncated`，coverage 不再只依赖 metrics 与 returned 的比较；
- 构建脚本新增 media archive 二进制（11 → 12 个）。
- 全量 core 测试通过。

## 0.21.0 - 2027-01-01

- 新增 canonical 数据集 `wechat.comment`：
  - 从 `wechat.videos.crawl` 的嵌套评论和 `levelTwoComment` 回复投影；
  - 一级评论 `parent_id=null`，回复指向 canonical 父评论 ID；
  - 保留作者、正文、点赞、发布时间、视频 ID、公开短链；
  - 缺失 likes/author/published_at 等保持 null，不用 0/false；
  - 使用视频 metrics 中的评论数作为 total；返回数小于 total 时标记截断；
  - 真实回填扫描 73 个任务、匹配 10 个视频采集任务、写入 1 条 canonical 评论，失败 0。
- 新增 `wechat.comment` 冻结 JSON Schema 与 projector 测试；
- 全量 core 测试通过。

## 0.20.1 - 2027-01-01

- 修复 WSL 生产部署验证发现的备份恢复缺陷：root 执行 restore 时会把文件恢复为 root 所有，导致 `lionrpa` systemd 服务无法访问 audit/dataset/账号数据；
- manifest root 增加 UID/GID；root 执行 restore 后递归恢复目标所有权；旧 manifest 无可选字段时保持旧行为；
- 构建脚本默认 `CGO_ENABLED=0`，支持 Windows 交叉编译 Linux 二进制；
- WSL2 Ubuntu 24.04 验证通过：5 个 systemd 服务、nginx TLS、真实客户端 IP audit、Chrome sandbox、logrotate、备份/恢复和 root restore 所有权修复。

## 0.20.0 - 2027-01-01

- 新增 `netutil` 与 `api.trusted_proxies`：
  - 只有来自可信代理的 X-Forwarded-For 才会被用于 audit `remote_addr`；
  - 从右向左解析，客户端伪造的左侧条目不会覆盖真实来源；
- API consumer 增加 `token_envs`，支持旧/新 Token 重叠轮换；同一 consumer ID 允许绑定多个 Token；
- 生产部署包增加 logrotate 审计保留配置；
- 生产配置/部署文档增加可信代理、Token 轮换、用户级隔离边界和浏览器 sandbox 基线。

## 0.19.0 - 2027-01-01

- 新增 Linux 生产部署包 `deploy/`：
  - `systemd` unit：账号/任务 API、WeChat/XHS Task Worker、WeChat Account Keeper、canonical 数据集 API；
  - nginx 双域名反向代理 + TLS 模板；
  - 生产 RPA 配置示例（`/var/lib/lionrpa`、loopback API、审计目录）；
  - 环境变量占位示例；
  - `build.sh` / `build.ps1` 生成完整二进制、配置、服务和代理模板包；
  - `deploy/README.md` 安装、配置、启动、升级、备份/回滚手册。
- 新增部署包配置加载测试。
- 构建脚本在 Windows 上成功生成 11 个二进制、3 个配置和部署模板；真实生产配置路径仍需目标 Linux 主机适配。

## 0.18.0 - 2027-01-01

- 新增 `ops/backup`、`lionrpa-backup`、`lionrpa-restore`：
  - 备份 accounts/tasks/datasets/browser/audit，默认包含 browser Profile；
  - manifest 记录每个文件的 size/SHA-256/mode/modtime；
  - 跳过锁文件、临时任务/数据集文件、Chrome Singleton 锁和符号链接；
  - 恢复前验证全部文件哈希；
  - 非空目标默认拒绝；`-force` 将旧目标重命名为 `.pre-restore-<timestamp>`；
  - 恢复失败时执行 best-effort 回滚；
  - 真实备份验证：accounts/tasks/datasets/audit 4 个 root、341 个文件、0 warning（browser 另由测试覆盖）。
- 备份目录默认 0700、文件 0600；命令不内置加密，要求放在受控加密存储上。

## 0.17.0 - 2027-01-01

- 新增 `lionrpa-status` 命令和 `ops/status` 包：
  - 任务队列按状态统计、过期租约、最老 pending/needs_human 时间；
  - 账号状态统计、最老 reauth_required 时间；
  - canonical 数据集数量、complete/truncated/missing_fields；
  - 只读 JSON 输出，供脚本/巡检使用；
- 账号 API 和数据集 API 增加公开 `healthz`/`readyz`；
- 账号/任务 store 增加只读 Ping；数据集 store 增加 Ping；
- 运维/部署文档同步当前命令与健康检查。

## 0.16.0 - 2027-01-01

- 新增 `notify` 运维 webhook 通知包：
  - 支持 `task.failed`、`task.needs_human`、`account.alert` 事件；
  - HMAC-SHA256 签名、3 次重试、5s 单次超时、4xx 非重试；
  - 通知不包含 workflow input/output 或凭证；
- config 新增 `notifications.webhook_url_env` / `notifications.webhook_secret_env`，两者必须同时配置或同时留空；
- WeChat/XHS task worker 在任务失败或 needs_human 时发送通知；
- `wechat-account-keeper` 在账号告警时发送通知。

## 0.15.0 - 2027-01-01

- canonical 数据集写入时按冻结 JSON Schema 校验；schema 内部 JSON 类型先归一化，避免 Go `[]string` 等类型误判；
- 新增 `lionrpa-dataset-backfill` 命令和 `dataset/backfill` 包：
  - 重放已完成任务输出到 canonical store；
  - 支持 `-workflow`、`-limit`、`-dry-run`；
  - 支持历史数据与 ingest 失败后的恢复；
- 真实任务回填：73 个任务，56 个匹配采集 workflow，40 个成功写入，16 个非采集 workflow 跳过，0 失败；
- 新增 schema 拒绝、历史回填和真实任务输出验证测试。

## 0.14.0 - 2027-01-01

- canonical 契约 v1 扩展三个 WeChat 数据集：`wechat.leader`、`wechat.leader_product`、`wechat.merchant`；
- 新增 WeChat store workflow 投影：`wechat.leaders.crawl`、`wechat.leader_products.crawl`、`wechat.merchants.crawl`；
- canonical store 增加来源截断覆盖元数据（`.meta/<dataset>.json`），保留上游例如 157/161 的 truncated 信息，避免 API 误报 complete；
- dataset API 增加按 consumer 限流和 JSONL 审计日志，复用 `api.rate_limit_per_minute` / `api.audit_path`；
- API 示例 consumer 改为通用的 `example-consumer`；`consumer_id` 是 API 调用方身份（鉴权/限流/审计），不是业务项目名。

## 0.13.0 - 2027-01-01

- 新增 `dataset` canonical 采集契约 v1：
  - 多数据集 Envelope、dataset/schema 版本、coverage/missing_fields；
  - `xiaohongshu.note`、`xiaohongshu.comment`、`wechat.video` schema；
  - 缺失值保持 null，指标为 `{value, raw, unit}`，空指标不伪造为 0；
  - 文件 canonical store，按稳定 ID 跨 workflow 合并非 null 字段；
  - workflow 输出投影：XHS search/detail/crawl/comments 和 WeChat videos.crawl。
- 新增 `datasetapi` 和 `cmd/lionrpa-dataset-api`：Bearer 鉴权的只读 canonical 数据集查询；
- config 新增 `datasets.store_root` 和 `api.dataset_listen`；
- 工作流 worker 在采集任务成功后自动 ingest，publish/login 等非采集 workflow 为 no-op。

## 0.12.0 - 2026-12-31

- Account Keeper 增加 `WorkflowFor` 回调，可按账号 product 选择巡检 workflow；
- 默认仍使用 `Workflow`；回退为空时使用默认 workflow；
- 支持 store-shop 使用微信小店登录检查，videos 继续使用视频号登录检查。

## web/v0.3.1 - 2026-12-31

- Web 通道新增 `persist-cookies` action：使用 Liongo Page.Cookies/SetCookies 延长 Cookie 过期时间；
- 只返回持久化数量，不向 workflow 暴露 Cookie 值；
- 修复 store 等平台 session cookie 在关闭 Chrome 后丢失的问题；store workflow 已接入自动持久化。

## 0.11.0 - 2026-12-30

- 账号文件注册表 Update/Delete 增加跨进程文件锁，避免多进程覆盖；Create/Get/List 保持原子文件语义；
- 任务支持 `priority`（高值优先）、`needs_human` 状态 `Resume`、生命周期 `events`；
- `task.Store` 增加 `Resume`，新增 `task.ErrNotResumable`；
- `config.api` 增加多 consumer 服务凭据配置（`consumers[].token_env`）、审计路径和每分钟限流；
- 向后兼容 `api.consumer_id` + `RPA_API_TOKEN` 单 consumer 配置。

## 0.10.0 - 2026-12-30

- 新增 `account.Locker`/`account.Lease` 与 `account.FileLocker`：账号 Profile 跨进程文件锁，租约 + 心跳，陈旧锁清理；
- `account` 配置增加 `lock_lease`/`lock_heartbeat`；默认 2m/20s；
- 锁目录为 `<account.store_root>/locks/`；账号文件存储本身不做跨进程锁；
- 为 Web Channel 的账号模式提供跨进程 Profile 租借基础。

## 0.9.0 - 2026-12-30

- `task` 文件队列增加跨进程 Claim/Update/Cancel 文件锁；锁文件 30 秒自动判定陈旧；
- `task.Store` 增加 `Cancel`；pending/needs_human 可取消，running/终态返回 `ErrNotCancellable`；
- 新增 `task.ErrNotCancellable`；更新任务列表/详情中的并发语义。

## 0.8.0 - 2026-12-30

- `task.Task`/`task.NewTask` 增加 `consumer_id`，用于 API 侧任务归属与查询隔离；
- 任务队列/Worker 仍可使用空 consumer_id（CLI/后台任务）。

## 0.7.0 - 2026-12-30

- `config` 新增 `tasks.store_root` 与 `worker.id/lease/poll_interval/retry_backoff`，供 WeChat 任务 Worker 与入队 CLI 使用；
- `task.FileStore.Enqueue` 改为先写临时文件再 rename，避免跨进程读取半写任务；
- 不改变任务 API；仍为单 Worker 队列锁模型。

## 0.6.0 - 2026-12-30

- 新增 `task` 文件任务队列：持久任务、租约、重试上限、运行时间、运行中恢复；
- 新增 `task/worker` 通用 Worker：复用 engine 执行 workflow，处理成功/失败/重试/人工介入；
- Account Keeper 新增持久 `next_check_at`/`check_failures`/`last_alert_at`、失败退避和 `OnAlert` 告警回调；
- `config` 新增 `keeper.max_backoff`、`keeper.alert_after` 与 `api.listen`/`api.consumer_id`；
- 账号文件存储新增调度与告警字段；不提供 HTTP API 本身。

## 0.5.1 - 2026-12-30

- config 加载器接受 UTF-8 BOM；
- 移除 account 文件存储测试中的 nil receiver/context 用法；
- 不改变公共 API。

## 0.5.0 - 2026-12-30

- 新增 `config` 包：JSON 运行时配置加载、duration 解析、未知字段/非法值 fail-fast；
- 新增 `configs/rpa.example.json`，覆盖账号存储、browser 与 keeper 配置；
- 配置优先，库代码仍只接收有类型 Options；尚未接入 RPA Worker/CLI 自动装配。

## 0.4.0 - 2026-12-30

- `account/keeper` 增加 `Run` 周期循环：立即执行一次，之后按 Interval + 随机 Jitter 重复；
- 支持 `OnResults` 回调；top-level 错误会结束 Run，由宿主/Worker 负责告警和重启；
- 仍不包含常驻 RPA Worker、退避策略和 dayushijie 通知。

## 0.3.0 - 2026-12-30

- 账号元数据新增 last_login/last_verified/last_used/last_check/reauth_required/failure_reason 字段；
- 新增 `account/keeper`：`RunOnce` 检查 active 账号、回写 active/reauth_required 与失败原因；
- Account Keeper 不保存二维码，不自动扫码；定时 Worker/抖动/通知后置。

## 0.2.0 - 2026-12-30

- 新增 `account` 包：文件账号注册表（os.Root 限域、随机 ID、原子写入、不保存 Cookie/二维码）；
- `channel.OpenOptions` 新增 `AccountID`；workflow 使用账号 ID 而不是裸 Profile；
- `web` 支持从账号注册表加载 browser.AccountManager，按账号串行租借，并验证 Profile 跨 Manager 重启持久化；
- 新增 Web Channel 子模块 `github.com/darkerjoe/lionrpa/web`，封装 Liongo browser；
- Web 基础动作/查询、Shadow Root 作用域、截图查询、fake backend 单元测试、真实 Chrome 集成测试；
- Linux x86_64 + Google Chrome stable 159 目标环境测试镜像定义与全量验证通过；
- CI 增加 `web` 子模块检查；
- 文档统一迁出代码仓库，改由 `C:\doc-workspace\lionrpa\` 作为权威文档入口；
- 补充 fake 通道、human、workflow registry、engine 的负向与取消测试；
- 核心总体覆盖率提升到约 95.3%；
- CI 增加依赖边界检查和静态安全检查。

## 0.1.0 - 2026-12-30

- 初始化独立 LionRPA core；
- 增加通道无关的 Channel/Session/Action/Query/Observation SPI；
- 增加人工介入请求与 Handler；
- 增加 workflow 契约、元数据与显式 Registry；
- 增加最小 engine 与会话生命周期清理；
- 增加 fake Web/Desktop/APP 通道与跨通道测试。
