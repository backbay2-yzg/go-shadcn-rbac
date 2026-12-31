# 5.2 效率神器：Codegen Studio 全栈代码生成

> **一句话看懂**：上一篇手工加一个 CRUD 模块要改 10 多个文件；本基座内置了纯 **Node 22 零外部依赖全栈代码生成引擎（`tools/codegen/`）**，同时提供 **命令行 CLI** 和 **可视化 Web Studio（`/devtools/codegen`）**——只需填好字段，**一键同时生成 OpenAPI、PG/MySQL 双迁移、Go 模块与集成测试、React Pro 页面与双语词典**，生成不满意还能**带 SHA-256 哈希校验一键无损撤销**！

- **所属契约 Tag / 开关**：`devtools`（仅在 `app.env: dev` 且 `features.devtools: true` 时可开启，**绝不进入生产构建**）
- **核心代码位置**：`tools/codegen/`、`web/vite-plugin-codegen.ts`、`web/src/features/devtools/codegen/`

---

## 1. 单一引擎双入口工作流架构图

```mermaid
flowchart TB
    subgraph INPUT["设计输入 (二选一)"]
        UI["Web Studio 五步向导<br/>http://localhost:5173/devtools/codegen<br/>(Vite 开发插件 /__rbac/codegen/*)"]
        CLI["命令行 CLI<br/>node tools/codegen/cli.mjs apply spec.yaml"]
    end

    ENGINE["纯 Node 22 单一代码生成引擎<br/>tools/codegen/engine.mjs<br/>支持: single (单表) & tree (树表)"]

    subgraph OUTPUT["一次落盘全栈 6 大产物 (路径白名单受控)"]
        O1["contracts/openapi.yaml (追加契约)"]
        O2["db/migrations/{pg,mysql}/ (4个成对SQL + 10000+权限)"]
        O3["backends/go/internal/{model,module,router} + 集成测试"]
        O4["web/src/{api,features,routes,i18n} (Pro页面+双语)"]
        O5["codegen/specs/<module>.yaml (配置快照)"]
        O6["codegen/.history/<runId>.json (SHA-256 哈希撤销清单)"]
    end

    VERIFY["固定白名单校验流水线 (SSE 实时流式输出进度)<br/>pnpm gen:api -> gen:routes -> preflight --strict -> go vet/test -> tsc -b"]

    UI --> ENGINE
    CLI --> ENGINE
    ENGINE --> OUTPUT --> VERIFY
```

---

## 2. 如何开启并使用 Web Studio（五步可视化向导）

### 第一步：在本地开发环境开启 `devtools` 开关
在 `backends/go/config.local.yaml` 中确保：
```yaml
app:
  env: dev       # 必须是 dev，prod 下强制关闭
features:
  devtools: true
```
重启 Go 后端和 `web` 前端（`pnpm dev`），用 `admin` 登录后，左侧菜单立刻出现 **「开发工具 → 在线 API 文档 / 代码生成 Studio」**。

### 第二步：在 `/devtools/codegen` 走完五步向导
1. **基本信息**：填模块名、业务域、表名、模式（`single` 单表 或 `tree` 树表）、是否开启 `DataScope` 与多租户、权限 ID 起始段（自动向 `meta` 询问下一个可用 `10000+` 号段和迁移号！）；
2. **字段设计**：可视化增删列、选数据类型、长度、是否唯一/必填/列表展示/搜索/表单控件；
3. **代码与 Diff 预览**：写入硬盘前先看清每一个新建文件和修改文件的彩色 Diff，也支持**一键导出 ZIP 包**；
4. **写入与实时校验时间线**：点击「应用并校验」，后台自动按白名单顺序执行 `pnpm gen:api` → `pnpm gen:routes` → `preflight.mjs --strict` → `go vet` → `go test` → `tsc -b`，SSE 实时流式输出每步结果；
5. **结果摘要与历史撤销**：不满意或仅做演示实验？在历史记录里点 **「撤销（Undo）」** 瞬间干干净净退回生成前状态！

---

## 3. CLI 命令行 6 大常用指令

如果你更喜欢终端操作，在仓库根目录直接跑 `tools/codegen/cli.mjs`：

```bash
# 1. 查看当前仓库元信息（下一个迁移号、可用权限 ID 段、已有图标与字典列表）
node tools/codegen/cli.mjs meta

# 2. 校验你的 module.yaml 规格书写是否正确
node tools/codegen/cli.mjs validate codegen/specs/ticket.yaml

# 3. 演练计划（只预览将创建/修改哪些文件，不改硬盘）
node tools/codegen/cli.mjs plan codegen/specs/ticket.yaml

# 4. 真正写入全栈代码，并顺手执行全套自动化校验
node tools/codegen/cli.mjs apply codegen/specs/ticket.yaml --verify

# 5. 查看所有生成历史记录（获取 runId）
node tools/codegen/cli.mjs history

# 6. 安全撤销某次生成（仅当文件未被手工二次改动时执行，防误删你的心血！）
node tools/codegen/cli.mjs undo <runId>
```

---

## 4. 为什么这个代码生成器如此安全？

本地开发工具最容易被忽视的安全漏洞是 **恶意网页通过浏览器向 `localhost:5173` 发跨站请求，诱导代码生成器改写你电脑上的代码**！本基座在 `web/vite-plugin-codegen.ts` 与 `tools/codegen/dev-middleware.mjs` 做了 6 层严密防护：
1. **生产零残留**：`pnpm build` 生产打包时强制导出 `CODEGEN_ENABLED = false` 且根本不引入引擎代码；
2. **仅放行本机回环**：强制检验来源 IP 为 loopback、`Host` 仅限 `localhost` / `127.0.0.1` / `[::1]`（防 DNS Rebinding）；
3. **跨站拦截**：检查 `Sec-Fetch-Site`（拒 `cross-site`）与 `Origin`；
4. **每次启动随机 32 字节 CSRF Token**：通过 Vite 虚拟模块 `virtual:rbac-codegen-token` 注入，请求头校验 `X-RBAC-Codegen-Token`（SSE 事件流用每次运行独立的一次性 `?streamToken=`，绝不在 URL 暴露主 CSRF Token）；
5. **写入路径白名单 + 哈希校验撤销**：只能操作 `contracts/`、`db/migrations/`、`backends/go/internal/`、`backends/go/test/integration/`、`web/src/`、`codegen/` 6 个安全目录，严禁 `../` 越界；
6. **并发互斥锁**：`activeRunId` 保护，防止同时触发两次 `apply` / `undo` 写花文件。

---

生成完代码后，往往还要继续往里加自定义交互和复杂业务逻辑。接下来两篇分别给你最实用的「前端避坑开发手册」与「后端避坑开发手册」：[5.3 React 19 前端开发实战手册](/development/03-frontend-dev-guide)。
