# 7.2 权威参考文章与学习路线书单

> **一句话看懂**：一份好的教程不仅告诉你“怎么做”，还要帮你铺好“往深处学”的路。下面按 **零基础启蒙 → 后端与数据库 → 现代前端 → 安全与分布式协议 → 软件工程建模** 精选了全网公认最优质、长期稳定的免费官方文档与经典科普文章，按需收藏即可！

---

## 1. 零基础编程与 Web 通识

| 推荐资源 | 为什么推荐（适合什么时候看） |
| :--- | :--- |
| [MDN Web Docs — Web 开发入门（中文）](https://developer.mozilla.org/zh-CN/docs/Learn_web_development) | 全球最权威的前端与 Web 零基础免费课堂 |
| [MDN — HTTP 协议全解（中文）](https://developer.mozilla.org/zh-CN/docs/Web/HTTP) | 彻底搞懂请求头、状态码、CORS 跨域、Cookie 与缓存 |
| [阮一峰 — RESTful API 设计指南](https://www.ruanyifeng.com/blog/2014/05/restful_api.html) | 10 分钟看懂为什么 URL 和 HTTP 动词要这样设计 |
| [Pro Git 官方免费中文书（第二版）](https://git-scm.com/book/zh/v2) | Git 版本控制从入门到精通最权威免费教材 |
| [Docker — 从入门到实践（开源中文书）](https://yeasy.gitbook.io/docker_practice/) | 最通俗易懂的 Docker 容器与 Compose 实战读物 |

---

## 2. Go 后端与双数据库实战

| 推荐资源 | 为什么推荐（适合什么时候看） |
| :--- | :--- |
| [Go 官方互动教程（A Tour of Go 中文）](https://tour.go-zh.org/welcome/1) | 零基础浏览器在线写 Go，半天上手基础语法 |
| [Effective Go（Go 官方编程圣经）](https://go.dev/doc/effective_go) | 学写地道、简洁、符合工程规范的 Go 代码 |
| [Gin Web Framework 官方中文文档](https://gin-gonic.com/zh-cn/docs/) | 本项目后端路由、参数校验与中间件的基础框架 |
| [GORM 官方中文指南](https://gorm.io/zh_CN/docs/) | 深入理解结构体嵌入、Scopes、Hooks、事务与插件机制 |
| [PostgreSQL 16 中文手册](http://www.postgres.cn/docs/16/) | 查阅 PostgreSQL 数据类型、唯一索引与锁机制 |
| [MySQL 8.0 Official Reference Manual](https://dev.mysql.com/doc/refman/8.0/en/) | 对比 MySQL 8.0 InnoDB 索引、字符集与方言细节 |
| [Redis Official Documentation](https://redis.io/docs/latest/) | 理解 KV 过期策略、`SetNX` 分布式锁与高性能缓存模式 |

---

## 3. React 19 与现代前端生态

| 推荐资源 | 为什么推荐（适合什么时候看） |
| :--- | :--- |
| [React 官方中文文档（react.dev）](https://zh-hans.react.dev/) | 新版互动式教材，彻底理解组件、状态与 Hooks 思维 |
| [TypeScript 官方中文手册](https://www.typescriptlang.org/zh/docs/) | 掌握类型系统，秒懂 OpenAPI 自动生成的 `schema.d.ts` |
| [Vite 官方中文文档](https://cn.vitejs.dev/) | 理解现代构建工具、开发代理与插件机制（含本项目 Codegen 插件） |
| [TanStack Router 官方文档](https://tanstack.com/router/latest) | 类型安全的文件路由、路由守卫与参数管理 |
| [TanStack Query 官方文档](https://tanstack.com/query/latest) | 服务端状态缓存、失效刷新与 `MutationCache` 最佳实践 |
| [shadcn/ui 组件文档](https://ui.shadcn.com/) & [Tailwind CSS v4](https://tailwindcss.com/docs) | 定制高颜值企业级后台界面与响应式/暗黑主题 |
| [Zod 官方文档](https://zod.dev/) & [React Hook Form](https://react-hook-form.com/) | 企业级表单校验与服务端错误精准回填 |

---

## 4. 安全认证、协议与云原生可观测

| 推荐资源 | 为什么推荐（适合什么时候看） |
| :--- | :--- |
| [OWASP Cheat Sheet Series（安全速查百科）](https://cheatsheetseries.owasp.org/) | 全世界最实用的工程师安全落地清单（密码/会话/SSRF/文件上传/访问控制） |
| [阮一峰 — JSON Web Token 入门教程](https://www.ruanyifeng.com/blog/2018/07/json_web_token-tutorial.html) | 零门槛吃透 JWT 签名与双令牌设计 |
| [阮一峰 — OAuth 2.0 的四种方式](https://www.ruanyifeng.com/blog/2019/04/oauth-grant-types.html) | 看懂 GitHub / OIDC 三方授权登录流程 |
| [IETF RFC 6238 (TOTP)](https://datatracker.ietf.org/doc/html/rfc6238) & [RFC 7636 (PKCE)](https://datatracker.ietf.org/doc/html/rfc7636) | 深入 MFA 动态口令与 OAuth2 PKCE 的原始标准协议 |
| [阮一峰 — Server-Sent Events 教程](https://www.ruanyifeng.com/blog/2017/05/server-sent_events.html) | 5 分钟搞懂 SSE 实时推送原理与浏览器实践 |
| [Prometheus 官方入门文档](https://prometheus.io/docs/prometheus/latest/getting_started/) | 搭起你的第一套指标监控与告警大盘 |
| [The Twelve-Factor App（十二要素应用中文）](https://12factor.net/zh_cn/) | 现代云原生后端在配置、日志、无状态进程上的经典工程纲领 |

---

## 5. 软件工程建模与文档绘图

| 推荐资源 | 为什么推荐（适合什么时候看） |
| :--- | :--- |
| [The C4 Model 官方网站](https://c4model.com/) | 学会用 4 个层级把复杂系统架构画得清晰克制 |
| [Mermaid 官方语法文档](https://mermaid.js.org/intro/) | 用纯文本像写代码一样画架构图、ER 图、时序图、状态机和思维导图 |
| [VitePress 官方中文文档](https://vitepress.dev/zh/) | 定制和扩展你正在看的这套官方文档站 |
| [Conventional Commits 提交规范（中文）](https://www.conventionalcommits.org/zh-hans/v1.0.0/) | 写出整洁、可自动生成 Changelog 的 Git 提交信息 |

---

**恭喜你逛完了整本手册！** 现在就可以回到仓库动手运行系统、或者用 Codegen Studio 生成你的第一个业务模块了。祝你开发愉快！
