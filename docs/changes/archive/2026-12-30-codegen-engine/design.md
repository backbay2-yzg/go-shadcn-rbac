# 2.7 代码生成引擎设计

- `tools/codegen/meta.mjs`：直接解析 `db/migrations/postgres/`、`contracts/openapi.yaml`、`web/src/lib/icons.ts` 与 `git status`，零数据库依赖获取目录、字典、图标、已占表/路径/权限码/operationId、下一迁移号与 `10000+` 权限号段。
- `tools/codegen/spec.mjs`：YAML 子集解析与序列化 + 严格正则/SQL 保留字/冲突校验。
- `tools/codegen/templates.mjs`：单表与树表模板渲染，保留既有注释并在 `@rbac-gen:*` 锚点注入合并。
- `tools/codegen/engine.mjs`：`plan()`（输出文件清单与行级 diff）、`apply()`（路径白名单写盘 + `codegen/.history/<runId>.json` 哈希留痕）、`undo()`（强哈希校验防覆盖手改代码）、固定白名单校验流 `runVerification()` 与纯 Node ZIP 打包。
- `tools/codegen/cli.mjs` & `engine.test.mjs`：命令行入口与真实生成→编译/契约/迁移校验→撤销防腐测试。
