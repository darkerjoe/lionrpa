# 变更记录

## 未发布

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
