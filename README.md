# LionRPA

LionRPA 是独立的跨通道 RPA 产品仓库：以**通道无关的 Channel SPI**连接 Web、桌面软件和移动 APP，由一个核心负责流程、任务、通道会话、人工介入、凭证引用、证据和审计。

> 状态：初始化阶段。已建立 core / Channel SPI / fake 通道测试基线；Web 通道适配 browser 及桌面/APP 真实适配器后续实现。  
> 文档中心：`C:\doc-workspace\lionrpa\`  
> 代码仓库：`C:\ws-lionrpa\`

## 目录

```text
channel/        通道无关的 Channel/Session/Action/Observation SPI
human/          人工介入请求与 Handler
workflow/       工作流契约、元数据、Registry
engine/         最小执行器（工作流运行、通道会话生命周期）
channeltest/    测试用 fake 通道（Web/Desktop/APP）
examples/       （后续）示例工作流
```

依赖方向：

```text
engine -> workflow/channel/human
workflow -> channel/human
channel -> 标准库
human -> 标准库
channeltest -> channel（仅测试支持）
core 不依赖 browser、桌面或移动适配器
```

## 快速验证

```powershell
go test ./... -count=1
go test ./... -count=1 -race
```

## 文档

- [ARCHITECTURE.md](ARCHITECTURE.md)
- [docs/workflow-layout.md](docs/workflow-layout.md)
- [docs/usage.md](docs/usage.md)
- [docs/config.md](docs/config.md)
- [docs/compatibility.md](docs/compatibility.md)
- [docs/test-guide.md](docs/test-guide.md)
- [docs/deployment.md](docs/deployment.md)
- [docs/operations.md](docs/operations.md)
- [docs/security.md](docs/security.md)
- [docs/data-model.md](docs/data-model.md)
- [docs/data-changes.md](docs/data-changes.md)
- [docs/permissions.md](docs/permissions.md)
- [docs/consumers.md](docs/consumers.md)
- 文档中心：`C:\doc-workspace\lionrpa\README.md`

## 下一步

1. 完善 RPA core：Run/Step、任务队列/租约、人工任务、凭证引用、证据与审计；
2. 实现 Web Channel 适配器，接入 Liongo browser；
3. 迁移 `wechat-channels` 的 `publish` 到 `wechat/videos/publish`，新增 `crawl`；
4. 用 fake 通道验证跨通道流程；之后实现 Windows 桌面、Android APP 适配器。
