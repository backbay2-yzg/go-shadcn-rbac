# 2.8 代码生成 Web 界面（Codegen Studio）提案

- **迭代编号**：2.8（L 级，依赖 2.6 `devtools` 开关与 2.7 代码生成引擎）
- **决策依据**：D11、D13、D17

## 目标
在开发模式（`pnpm dev` + `app.env=dev` + `features.devtools=true`）下提供可视化代码生成向导 `/devtools/codegen`，复用 `tools/codegen/` 唯一引擎，支持：
1. 五步可视化向导：基本信息 → 字段设计器 → 代码与 Diff 预览（含 ZIP 导出）→ 写入与 SSE 实时校验流水线 → 生成结果与哈希校验撤销。
2. 历史记录管理：查看 `codegen/.history/` 列表、重新载入配置、强哈希安全撤销。
3. 零生产暴露：Vite 插件仅在 `serve` 挂载 `/__rbac/codegen/*` 中间件，绑定 loopback、Origin 与随机启动 CSRF Token；生产构建不含生成引擎与写盘能力，页面降级为开发模式提示。
