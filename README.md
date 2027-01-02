# LionRPA

LionRPA 是跨桌面软件、移动 APP、Web 浏览器的独立 RPA 产品。browser 只是 Web 通道，不是 RPA 整体。

> 本仓库只保留最小入口文档和代码。完整架构、API、测试、部署、运维、ADR 等文档统一放在：
> `C:\doc-workspace\lionrpa\`
>
> 当前状态：core `v0.24.0`；账号元数据使用文件注册表、登录态使用持久 browser Profile；提供 Account Keeper 基础巡检与周期运行、退避/持久调度/告警回调、运行时 JSON 配置加载、文件任务队列、通用 Worker、标准采集契约与 canonical 数据集存储/API；canonical v1 当前冻结 `xiaohongshu.note`、`xiaohongshu.comment`、`wechat.creator`、`wechat.video`、`wechat.comment`、`wechat.leader`、`wechat.leader_product`、`wechat.merchant`，入库时按冻结 JSON Schema 校验，数据集 API 支持多 consumer 鉴权、按 consumer 限流和审计日志，并提供历史任务回填命令；任务失败、needs_human 和账号告警可发送带 HMAC 签名的 webhook 通知；新增 `lionrpa-status` 只读运维快照和账号/数据集 API `healthz`/`readyz`；新增离线备份/恢复命令 `lionrpa-backup`/`lionrpa-restore`；新增 `lionrpa-media-archive` 媒体归档命令和 systemd timer，WeChat 实数据归档 170 个对象、约 70MB、失败 0；媒体归档新增 `-prune` 清理和数据集 API `/media`、`/media/lookup`、`/media/{sha256}` 访问接口；`wechat.comment` 读取 workflow 新增 `comments_truncated` 并投影到 canonical coverage；新增 Linux `deploy/` 生产部署包（systemd、nginx TLS、生产配置、环境文件、logrotate、构建脚本）；API 审计支持可信代理客户端 IP 解析和 `token_envs` 双 Token 重叠轮换；HTTP 账号/任务 API 在 workflow 模块中实现，canonical 数据集 API 在 core 中实现；Web/browser 适配器已在 Windows 与 Linux + Chrome stable 159 验证；桌面/APP 真实适配器后置；2027-01-02 项目决定暂时搁置桌面/APP 自动化需求，当前 dayushijie V1 只使用 Web 通道，Channel SPI 和跨通道目标保留。

## 当前代码

```text
channel/       通道无关的 Channel/Session/Action/Query/Observation SPI
human/         人工介入请求与 Handler
workflow/      工作流契约、元数据、显式 Registry
engine/        最小执行器：运行工作流、管理通道会话
config/        运行时 JSON 配置加载与校验（账号、browser、keeper、API、tasks、worker、datasets）
dataset/       标准采集契约、JSON Schema 校验、指标解析、canonical 合并、覆盖率元数据与文件存储、workflow 投影
dataset/backfill 历史已完成任务回填到 canonical 数据集
notify/        带 HMAC 签名的运维 webhook 通知
netutil/       可信代理与客户端 IP 解析
ops/status     账号/任务/canonical 数据集只读运维快照
ops/backup     离线备份/恢复、manifest、SHA-256 校验
ops/mediaarchive 媒体 URL 内容寻址归档、manifest、SSRF 防护
deploy/        Linux 生产部署包：systemd、nginx TLS、生产配置、环境文件、构建脚本
cmd/           dataset API、历史任务回填、status、backup、restore、media archive 命令
datasetapi/    canonical 数据集只读 HTTP API handler
cmd/           dataset API 启动命令
account/       执行账号元数据文件注册表（不使用数据库，不含用户绑定）
account/keeper 账号健康巡检、状态回写、退避、持久调度与告警回调
task/          文件任务队列（持久任务、租约、重试、运行时间）
task/worker    通用任务 Worker：领取任务并交给 engine 执行
channeltest/   测试用 fake 通道（Web/Desktop/APP）
configs/       非密钥运行时配置示例
web/           独立子模块：Liongo browser 的 Web Channel 适配器
```

根 module 不依赖 browser；只有 `web/` 子模块依赖 browser。

依赖方向：`engine -> workflow/channel/human`；core 不依赖 browser、桌面或移动适配器。

## 验证

```powershell
cd C:\ws-lionrpa
$env:GOWORK = "off"
go test ./... -count=1
go test ./... -count=1 -race
go vet ./...

cd C:\ws-lionrpa\web
$env:GOWORK = "off"
go test ./... -count=1
go test ./... -count=1 -race
```

## 相关仓库

```text
RPA core           git@github.com:darkerjoe/lionrpa.git
Workflow packs     git@github.com:darkerjoe/lionrpa-workflows.git
文档中心           C:\doc-workspace\lionrpa\
```

所有远端统一使用 SSH 地址。
