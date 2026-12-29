# 变更记录

## 未发布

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
