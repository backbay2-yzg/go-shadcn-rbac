# 2.8 代码生成 Web 界面任务清单

- [x] 新增双库迁移 `000016_add_devtools_codegen.{up,down}.sql`（菜单权限 `6100`）
- [x] 实现 `tools/codegen/dev-middleware.mjs` 与 `web/vite-plugin-codegen.ts` 并接入 `vite.config.ts`
- [x] 实现 `/devtools/codegen` 五步向导、代码/Diff 预览、ZIP 下载、SSE 实时校验流水线与历史撤销界面（含 `zh-CN`/`en-US` 双语）
- [x] 编写 Vite 中间件安全与接口单测、更新 `docs/specs/codegen.md`，运行 `preflight --strict` + Go/Web/Node 验收并归档
