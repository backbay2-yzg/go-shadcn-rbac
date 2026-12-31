---
layout: home

hero:
  name: RBAC 管理系统基座
  text: 零基础也能看懂的企业级开发手册
  tagline: 前后端分离 · 契约优先 · 双库等价 · 多租户可开关 · Go / React 19 / 全栈代码生成
  image:
    src: /logo.svg
    alt: RBAC 管理系统基座
  actions:
    - theme: brand
      text: 零基础 5 分钟入门 →
      link: /getting-started/01-basics
    - theme: alt
      text: 架构设计全景
      link: /architecture/01-overview
    - theme: alt
      text: 33 张表 ER 关系
      link: /database/01-design-philosophy
    - theme: alt
      text: 18 大功能手册
      link: /modules/01-auth-session

features:
  - icon: '<svg xmlns="http://www.w3.org/2000/svg" width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M14.5 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7.5L14.5 2z"/><polyline points="14 2 14 8 20 8"/><path d="m10 13-2 2 2 2"/><path d="m14 17 2-2-2-2"/></svg>'
    title: 契约优先 · 后端可替换
    details: 以 OpenAPI 3.1（161 个接口 / 18 个模块）作为唯一事实来源，前端类型自动生成，Go 后端由自动化测试校验一致，可随时无缝替换为 Java / Python / Node.js。
  - icon: '<svg xmlns="http://www.w3.org/2000/svg" width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><ellipse cx="12" cy="5" rx="9" ry="3"/><path d="M3 5v14a9 3 0 0 0 18 0V5"/><path d="M3 12a9 3 0 0 0 18 0"/></svg>'
    title: PostgreSQL & MySQL 双库等价
    details: 33 张基座表（7 全局 + 26 租户）、26 组（每库 52 个）成对纯 SQL 迁移与 101 条权限种子，零方言 SQL 耦合，随时一键切换数据库。
  - icon: '<svg xmlns="http://www.w3.org/2000/svg" width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M6 22V4a2 2 0 0 1 2-2h8a2 2 0 0 1 2 2v18Z"/><path d="M6 12H4a2 2 0 0 0-2 2v6a2 2 0 0 0 2 2h2"/><path d="M18 9h2a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2h-2"/><path d="M10 6h4"/><path d="M10 10h4"/><path d="M10 14h4"/><path d="M10 18h4"/></svg>'
    title: 多租户一键开关 · 零分支退化
    details: tenant.enabled 关闭时所有数据归属默认租户 1，业务代码零分支；开启后具备子域名识别、租户套餐、max_users 配额、租户模拟与 GORM Fail-Closed 硬隔离。
  - icon: '<svg xmlns="http://www.w3.org/2000/svg" width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10"/><path d="m9 12 2 2 4-4"/></svg>'
    title: 企业级安全与 5 级数据权限
    details: 双令牌轮换、图形验证码/Turnstile、MFA/TOTP、OAuth2/OIDC、5 级 DataScope、AES-256-GCM 密文落库、SSRF 防护与自动脱敏审计日志。
  - icon: '<svg xmlns="http://www.w3.org/2000/svg" width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><rect width="7" height="7" x="3" y="3" rx="1"/><rect width="7" height="7" x="14" y="3" rx="1"/><rect width="7" height="7" x="14" y="14" rx="1"/><rect width="7" height="7" x="3" y="14" rx="1"/></svg>'
    title: 全套开箱企业扩展模块
    details: 动态参数、租户化字典、BYOS 文件存储、通知公告、站内信 SSE 实时推送、邮件/短信渠道模板、平台定时任务、Prometheus 与 W3C Trace 观测。
  - icon: '<svg xmlns="http://www.w3.org/2000/svg" width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><polyline points="4 17 10 11 4 5"/><line x1="12" x2="20" y1="19" y2="19"/></svg>'
    title: Codegen Studio + AI 协作基座
    details: 内置纯 Node 22 全栈代码生成引擎（CLI + 可视化 Web Studio）与 6 个项目专属 AI Skills，单表/树表 CRUD 一键生成、带哈希校验一键撤销。
---

## 全站学习路线图

无论你是**完全没做过后台系统的零基础新手**，还是**准备接手二开的后端/前端工程师**，都可以先看这张学习地图找准入口（点击图表右上角可全屏放大）：

```mermaid
mindmap
  root(("RBAC 管理系统基座<br/>学习地图"))
    零基础入门
      1.1 软件启蒙课
      1.2 环境保姆安装
      1.3 5分钟跑起来
      1.4 仓库目录地图
      1.5 配置与功能开关
    架构与框架
      2.1 系统总架构 C4
      2.2 契约优先与错误码
      2.3 17层请求生命周期
      2.4 Go后端 Gin+GORM
      2.5 React19 前端框架
      2.6 双库等价与缓存安全
    数据库 33张表
      3.1 设计哲学与总览
      3.2 RBAC与组织 9表ER
      3.3 多租户套餐 3表ER
      3.4 安全认证 4表ER
      3.5 参数字典文件 6表ER
      3.6 消息通知 6表ER
      3.7 审计与任务 5表ER
    18大功能模块
      认证双令牌 / MFA / OAuth
      RBAC功能与5级数据权限
      多租户 / 套餐 / 配额 / 模拟
      参数 / 字典 / i18n / BYOS文件
      公告 / SSE站内信 / 邮件短信
      定时任务 / 监控 / 可观测
    二开与运维
      从零手写完整模块
      Codegen Studio 一键生成
      AI Skills 协作派生
      替换 Java/Python 后端
      Docker / Nginx / 测试 / FAQ
```

---

## 按角色推荐的阅读顺序

| 你的当前身份 | 建议阅读路线 | 预计上手时间 |
| :--- | :--- | :--- |
| **零基础入门** | [1.1 软件启蒙课](/getting-started/01-basics) → [1.2 环境安装](/getting-started/02-environment) → [1.3 5 分钟跑起来](/getting-started/03-quick-start) → 遇到陌生词随时查 [7.1 术语小百科](/reference/glossary) | 30 分钟跑起系统 |
| **后端 / 全栈开发** | [2.1 系统总架构](/architecture/01-overview) → [2.3 请求生命周期](/architecture/03-request-lifecycle) → [3.1 数据库设计](/database/01-design-philosophy) → [5.1 手写业务模块](/development/01-add-module-manual) | 1 小时吃透主干 |
| **前端开发** | [2.2 契约优先协议](/architecture/02-contract-first) → [2.5 React 19 框架](/architecture/05-frontend-framework) → [5.3 前端开发手册](/development/03-frontend-dev-guide) | 30 分钟开始写页面 |
| **架构师 / 技术选型** | [2.1 系统总架构](/architecture/01-overview) → [2.8 纵深安全防线](/architecture/08-security-architecture) → [4.5 多租户体系](/modules/05-multi-tenant) → [5.6 多语言后端替换](/development/06-multi-language-backend) | 20 分钟完成评估 |
| **运维 / 快速部署** | [1.5 配置与开关](/getting-started/05-configuration) → [6.1 Docker 与 Nginx 部署](/operations/01-docker-deploy) → [6.3 排错 FAQ](/operations/03-faq) | 10 分钟上线运行 |

::: tip 如何使用本手册中的工程图示？
本手册所有架构图、ER 图、时序图、状态机均基于 **Mermaid** 实时渲染，并跟随右上角浅色/暗黑主题自动配色。遇到字段较多的 ER 图或全链路图时，直接点击图表右上角的 **「全屏放大」**，即可使用**鼠标滚轮缩放 + 左键拖拽平移**高清查看。
:::
