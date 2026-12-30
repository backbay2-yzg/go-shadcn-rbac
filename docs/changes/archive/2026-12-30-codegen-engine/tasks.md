# 2.7 代码生成引擎任务清单

- [x] 在契约/Go/Web 锚点文件添加 `@rbac-gen:*` 注释标记，更新 `.gitignore` 忽略 `codegen/.history/`
- [x] 实现 `tools/codegen/{meta,spec,templates,engine,cli}.mjs`（支持 `single` 与 `tree` 模板、dry-run diff、哈希校验撤销、ZIP 打包与固定校验步骤）
- [x] 编写 `tools/codegen/engine.test.mjs`（实测单表与树表生成、Go 编译/契约/迁移一致性校验及哈希安全撤销）
- [x] 运行测试与 `preflight.mjs --strict`，更新 `docs/specs/codegen.md` 并归档
