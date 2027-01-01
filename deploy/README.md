# LionRPA Linux 生产部署包

> 状态：Linux + systemd + nginx 部署模板；已验证构建脚本可生成完整二进制/配置/服务模板包。  
> 适用：单机、少量账号、受控试点的生产化部署。  
> 不包含：Windows 服务包装、多实例 HA、证书自动签发、自动备份调度、Prometheus 抓取。

## 1. 包内容

`deploy/build.sh` / `deploy/build.ps1` 生成：

```text
dist/
  bin/
    lionrpa-dataset-api
    lionrpa-dataset-backfill
    lionrpa-status
    lionrpa-backup
    lionrpa-restore
    lionrpa-media-archive
    wechat-account-api
    wechat-account-admin
    wechat-account-keeper
    wechat-task-enqueue
    wechat-task-worker
    xiaohongshu-task-worker
  config/
    rpa.example.json
    wechat.example.json
    xiaohongshu.example.json
  env/lionrpa.env.example
  systemd/*.service
  systemd/lionrpa-media-archive.timer
  nginx/lionrpa.conf
  logrotate/lionrpa
  CORE_VERSION
  WORKFLOWS_VERSION
  README.md
```

## 2. 构建

要求：

```text
Linux x86_64（或能运行 Go 的主机）
Go 1.26.x
两个仓库：lionrpa 和 lionrpa-workflows
Go 模块 build 不依赖 go.work
```

Linux：

```bash
cd /path/to/lionrpa
./deploy/build.sh /tmp/lionrpa-dist /path/to/lionrpa-workflows
```

Windows：

```powershell
cd C:\ws-lionrpa
.\deploy\build.ps1 -Out C:\temp\lionrpa-dist -WorkflowsRoot C:\ws-lionrpa-workflows
```

`build.sh` 使用 `GOWORK=off`，不把本地 module 路径带入生产构建；默认 `CGO_ENABLED=0`，Chrome 作为外部进程运行。跨平台构建时仍可显式覆盖 `GOOS` / `GOARCH`。

## 3. 配置

安装后生产配置放在：

```text
/etc/lionrpa/rpa.json
/etc/lionrpa/wechat.json
/etc/lionrpa/xiaohongshu.json
/etc/lionrpa/lionrpa.env
```

`rpa.example.json` 使用：

```text
/var/lib/lionrpa                 账号/任务根目录
/var/lib/lionrpa/browser         Chrome Profile 根目录
/var/lib/lionrpa/datasets        canonical 数据集
/var/log/lionrpa/audit/api.jsonl 审计日志
127.0.0.1:8090                   account/task API
127.0.0.1:8091                   canonical dataset API
```

环境文件示例：

```text
RPA_API_TOKEN=replace-with-a-strong-random-token
```

API 只监听 loopback，外部访问必须经过 nginx/TLS。生产配置中的：

```json
"trusted_proxies": ["127.0.0.1/32", "::1/128"]
```

只信任本机 nginx，audit 的 `remote_addr` 会使用经 X-Forwarded-For 解析出的真实客户端 IP；不配置时始终使用 TCP peer 地址。

通知默认关闭。启用方式：

```json
"notifications": {
  "webhook_url_env": "LIONRPA_WEBHOOK_URL",
  "webhook_secret_env": "LIONRPA_WEBHOOK_SECRET"
}
```

并在 `/etc/lionrpa/lionrpa.env` 注入 URL 和 secret。

多 consumer 模式使用 `api.consumers`，每个 consumer 对应一个 `token_env`；不要同时配置 `api.consumer_id`。

## 4. 安装（systemd）

以下命令需 root 执行：

```bash
useradd --system --home /var/lib/lionrpa --shell /usr/sbin/nologin lionrpa

install -d -o lionrpa -g lionrpa -m 0700 /var/lib/lionrpa
install -d -o lionrpa -g lionrpa -m 0700 /var/lib/lionrpa/browser
install -d -o lionrpa -g lionrpa -m 0700 /var/lib/lionrpa/datasets
install -d -o lionrpa -g lionrpa -m 0700 /var/log/lionrpa /var/log/lionrpa/audit

install -d -o root -g root -m 0755 /opt/lionrpa /opt/lionrpa/bin
install -d -o root -g lionrpa -m 0750 /etc/lionrpa

install -o root -g root -m 0755 /tmp/lionrpa-dist/bin/* /opt/lionrpa/bin/
install -o root -g lionrpa -m 0640 /tmp/lionrpa-dist/config/rpa.example.json /etc/lionrpa/rpa.json
install -o root -g lionrpa -m 0640 /tmp/lionrpa-dist/config/wechat.example.json /etc/lionrpa/wechat.json
install -o root -g lionrpa -m 0640 /tmp/lionrpa-dist/config/xiaohongshu.example.json /etc/lionrpa/xiaohongshu.json
install -o root -g root -m 0600 /tmp/lionrpa-dist/env/lionrpa.env.example /etc/lionrpa/lionrpa.env

install -o root -g root -m 0644 /tmp/lionrpa-dist/systemd/*.service /tmp/lionrpa-dist/systemd/*.timer /etc/systemd/system/
cp /tmp/lionrpa-dist/nginx/lionrpa.conf /etc/nginx/conf.d/lionrpa.conf
cp /tmp/lionrpa-dist/logrotate/lionrpa /etc/logrotate.d/lionrpa

systemctl daemon-reload
nginx -t
systemctl reload nginx
logrotate -d /etc/logrotate.d/lionrpa
```

TLS 证书路径和域名在 `/etc/nginx/conf.d/lionrpa.conf` 中替换；API 端口保持只监听 `127.0.0.1`。

浏览器要求：

```text
安装 Google Chrome stable 或 Chromium
rpa.json 的 browser.executable_path 与实际路径一致
browser.no_sandbox 生产默认 false；如果宿主内核/容器不允许 sandbox，
必须在部署评审后显式改为 true，并接受相应风险
```

## 5. 启动

```bash
systemctl enable --now lionrpa-dataset-api
systemctl enable --now wechat-account-api
systemctl enable --now wechat-task-worker
systemctl enable --now xiaohongshu-task-worker
systemctl enable --now wechat-account-keeper
systemctl enable --now lionrpa-media-archive.timer
```

检查：

```bash
systemctl status lionrpa-dataset-api wechat-account-api wechat-task-worker xiaohongshu-task-worker wechat-account-keeper
curl -fsS http://127.0.0.1:8090/healthz
curl -fsS http://127.0.0.1:8091/healthz
/opt/lionrpa/bin/lionrpa-status -rpa-config /etc/lionrpa/rpa.json
```

通过 nginx 检查：

```bash
curl -fsS https://rpa-data.example.com/healthz
curl -fsS -H "Authorization: Bearer $RPA_API_TOKEN" https://rpa-data.example.com/datasets
```

## 6. Token 轮换

每个 `api.consumers[]` 支持同时配置旧/新 Token 环境变量：

```json
{
  "api": {
    "listen": "127.0.0.1:8090",
    "dataset_listen": "127.0.0.1:8091",
    "consumers": [
      {
        "id": "example-consumer",
        "token_env": "LIONRPA_API_TOKEN_OLD",
        "token_envs": ["LIONRPA_API_TOKEN_NEW"]
      }
    ]
  }
}
```

轮换步骤：

```text
1. 在环境文件同时配置旧/新 Token
2. 重启 account API 和 dataset API
3. 消费方切换到新 Token
4. 从配置/环境移除旧 Token
5. 再次重启 API
```

读取到任意空环境变量时 API 启动失败，因此轮换期间两个变量都必须存在。

Token 值是 consumer 级服务凭据，不是用户级权限；不要把 API Token 下发给终端用户。

## 7. 审计保留

`/etc/logrotate.d/lionrpa` 使用：

```text
daily
rotate 30
maxsize 100M
compress
copytruncate
su lionrpa lionrpa
```

审计文件由 API 以 `O_APPEND` 打开，`copytruncate` 保持现有描述符可用。上线前执行：

```bash
logrotate -d /etc/logrotate.d/lionrpa
```

## 8. 账号与首次登录

本部署包不执行账号扫码/短信登录：

```bash
/opt/lionrpa/bin/wechat-account-admin ...
```

账号完成登录、Worker 启动加载账号后，任务才能执行。账号新增或切换可能需要重启对应 Worker（见任务 Worker 文档）。

## 9. 媒体归档

`lionrpa-media-archive` 扫描 canonical 数据集中的封面、头像、图片和媒体 URL，内容寻址写入：

```text
/var/lib/lionrpa/datasets/.media/objects/<sha256>.<ext>
/var/lib/lionrpa/datasets/.media/manifest.json
```

归档不修改 `lionrpa.collection/v1` 数据本身；它把临时 CDN URL 变成可保留的本地媒体证据。定时任务：

```text
lionrpa-media-archive.timer
每天 03:30 + 随机延迟，Persistent=true
```

手工执行：

```bash
sudo -u lionrpa /opt/lionrpa/bin/lionrpa-media-archive \
  -rpa-config /etc/lionrpa/rpa.json
```

首次或刷新：

```bash
sudo -u lionrpa /opt/lionrpa/bin/lionrpa-media-archive \
  -rpa-config /etc/lionrpa/rpa.json -refresh
```

归档失败时命令退出非 0，systemd 会记录失败；成功的对象和 manifest 仍保留。媒体是受控证据，不内置加密，必须纳入加密备份。

## 10. 备份、升级与回滚

升级前必须先离线备份：

```bash
systemctl stop wechat-account-api wechat-task-worker xiaohongshu-task-worker wechat-account-keeper lionrpa-dataset-api
/opt/lionrpa/bin/lionrpa-backup \
  -rpa-config /etc/lionrpa/rpa.json \
  -output /var/backups/lionrpa/lionrpa-$(date -u +%Y%m%dT%H%M%SZ)
```

升级二进制：

```bash
systemctl stop wechat-account-api wechat-task-worker xiaohongshu-task-worker wechat-account-keeper lionrpa-dataset-api
install -o root -g root -m 0755 /tmp/lionrpa-dist/bin/* /opt/lionrpa/bin/
# 按需更新 /etc/lionrpa 下配置
systemctl daemon-reload
systemctl start lionrpa-dataset-api wechat-account-api wechat-task-worker xiaohongshu-task-worker wechat-account-keeper
```

回滚：

```text
1. 停止全部服务
2. 恢复上一版二进制和配置
3. 如需要，使用 lionrpa-restore 恢复备份
4. 启动并执行 health/ready/status 检查
```

备份与恢复细节见 docs 仓库的 `backup-restore.md`。备份可能包含 Cookie，必须写入加密存储。

恢复由 root 执行时，会按 manifest 中记录的 UID/GID 递归恢复文件所有权；跨主机恢复时需保证目标系统的服务用户 UID/GID 与备份来源一致，否则应手工修正所有权后再启动服务。

## 11. 用户级隔离与浏览器运行边界

LionRPA 只做 consumer 级服务认证：

```text
一个 consumer token 可以访问该部署中允许该服务读取的账号/任务/数据集
LionRPA 不实现终端用户级 IAM
用户 ↔ 账号绑定、用户级数据权限、绑定 UI 和重新登录通知由消费方项目负责
```

不要把这个 API 直接暴露给终端用户。消费方必须用服务端 token 调用 LionRPA，再在自己的用户会话中做用户级授权。

浏览器运行加固基线：

```text
专用非 root 用户 lionrpa
服务 systemd 使用 User/Group/UMask=0077
生产配置 browser.no_sandbox=false
Profile/账号/数据集目录 0700
API 只监听 127.0.0.1，由 nginx TLS 终止外部访问
```

如果目标内核不允许 Chrome sandbox，不得静默改为 `no_sandbox=true`；必须先记录风险评审、限制宿主访问并接受降级后的安全边界。当前部署包不会自动修改该配置。

## 12. 运行风险与限制

```text
单机文件存储，不是高可用架构
没有系统级服务健康检查/自动重启外部告警
没有 Prometheus 指标端点
没有审计日志轮转/保留策略
没有自动备份调度
没有内置 TLS；TLS 由 nginx 提供
账号登录仍需人工处理，needs_human 需要告警渠道
Chrome 是外部依赖，平台页面变更会使 workflow 失效
```

部署完成后仍应把以下内容作为生产准入项：

```text
备份恢复演练
监控/告警接入
密钥轮换
用户级权限边界
多 Worker/并发压测
数据完整性缺口确认
```
