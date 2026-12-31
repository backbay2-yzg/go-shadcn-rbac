import { defineConfig } from 'vitepress'
import { groupIconMdPlugin, groupIconVitePlugin } from 'vitepress-plugin-group-icons'

const rawBase = process.env.DOCS_BASE || '/'
const base = rawBase.endsWith('/') ? rawBase : `${rawBase}/`

export default defineConfig({
  base,
  lang: 'zh-CN',
  title: 'RBAC 管理系统基座',
  description: '前后端分离 · 契约优先 · 双库等价 · 多租户企业级开发手册（零基础小白友好）',
  lastUpdated: true,
  cleanUrls: false,
  ignoreDeadLinks: false,

  head: [
    ['link', { rel: 'icon', type: 'image/svg+xml', href: `${base}logo.svg` }],
    ['meta', { name: 'theme-color', content: '#2563eb' }],
  ],

  markdown: {
    lineNumbers: true,
    theme: {
      light: 'github-light',
      dark: 'tokyo-night',
    },
    config(md) {
      md.use(groupIconMdPlugin)

      const defaultFence = md.renderer.rules.fence!
      md.renderer.rules.fence = (tokens, idx, options, env, self) => {
        const token = tokens[idx]
        const lang = token.info.trim().toLowerCase()
        if (lang === 'mermaid') {
          const encoded = encodeURIComponent(token.content.trim())
          return `<MermaidViewer code="${encoded}" />\n`
        }
        return defaultFence(tokens, idx, options, env, self)
      }
    },
  },

  vite: {
    plugins: [groupIconVitePlugin()],
    optimizeDeps: {
      include: ['mermaid'],
    },
  },

  themeConfig: {
    logo: '/logo.svg',
    siteTitle: 'RBAC 管理系统基座',

    nav: [
      { text: '零基础入门', link: '/getting-started/01-basics', activeMatch: '/getting-started/' },
      { text: '架构设计', link: '/architecture/01-overview', activeMatch: '/architecture/' },
      { text: '数据库设计', link: '/database/01-design-philosophy', activeMatch: '/database/' },
      { text: '功能手册', link: '/modules/01-auth-session', activeMatch: '/modules/' },
      { text: '开发实战', link: '/development/01-add-module-manual', activeMatch: '/development/' },
      { text: '部署运维', link: '/operations/01-docker-deploy', activeMatch: '/operations/' },
      { text: '术语与资料', link: '/reference/glossary', activeMatch: '/reference/' },
    ],

    sidebar: {
      '/getting-started/': [
        {
          text: '一、零基础入门',
          collapsed: false,
          items: [
            { text: '1.1 零基础软件启蒙课', link: '/getting-started/01-basics' },
            { text: '1.2 开发环境保姆级安装', link: '/getting-started/02-environment' },
            { text: '1.3 5 分钟把项目跑起来', link: '/getting-started/03-quick-start' },
            { text: '1.4 仓库目录地图与读码顺序', link: '/getting-started/04-project-structure' },
            { text: '1.5 配置文件、环境变量与功能开关', link: '/getting-started/05-configuration' },
          ],
        },
        {
          text: '下一步推荐',
          items: [
            { text: '→ 系统总体架构设计', link: '/architecture/01-overview' },
            { text: '→ 全站小白术语小百科', link: '/reference/glossary' },
          ],
        },
      ],

      '/architecture/': [
        {
          text: '二、架构与框架设计',
          collapsed: false,
          items: [
            { text: '2.1 系统总体架构设计（C4 / 分层）', link: '/architecture/01-overview' },
            { text: '2.2 契约优先与统一通信协议', link: '/architecture/02-contract-first' },
            { text: '2.3 一次 HTTP 请求的完整生命周期', link: '/architecture/03-request-lifecycle' },
            { text: '2.4 Go 后端框架设计（Gin + GORM）', link: '/architecture/04-backend-framework' },
            { text: '2.5 React 19 前端框架设计', link: '/architecture/05-frontend-framework' },
            { text: '2.6 双数据库等价架构（PG / MySQL）', link: '/architecture/06-dual-database' },
            { text: '2.7 缓存设计与版本化失效架构', link: '/architecture/07-cache-and-consistency' },
            { text: '2.8 纵深安全防线全景', link: '/architecture/08-security-architecture' },
          ],
        },
        {
          text: '下一步推荐',
          items: [
            { text: '→ 数据库设计与 33 张表 ER 图', link: '/database/01-design-philosophy' },
          ],
        },
      ],

      '/database/': [
        {
          text: '三、数据库设计与表关系',
          collapsed: false,
          items: [
            { text: '3.1 数据库设计哲学与 33 张表全景', link: '/database/01-design-philosophy' },
            { text: '3.2 RBAC 权限与组织岗位域（9 表）', link: '/database/02-er-rbac-org' },
            { text: '3.3 多租户与套餐配额域（3 表）', link: '/database/03-er-tenant' },
            { text: '3.4 安全认证与会话域（4 表）', link: '/database/04-er-auth-security' },
            { text: '3.5 参数、字典与文件存储域（6 表）', link: '/database/05-er-system-file' },
            { text: '3.6 消息公告与通知渠道域（6 表）', link: '/database/06-er-message-notify' },
            { text: '3.7 审计日志与定时任务域（5 表）', link: '/database/07-er-monitor-job' },
          ],
        },
        {
          text: '下一步推荐',
          items: [
            { text: '→ 进入 18 大功能模块详解', link: '/modules/01-auth-session' },
          ],
        },
      ],

      '/modules/': [
        {
          text: '四、功能模块详解（核心域）',
          collapsed: false,
          items: [
            { text: '4.1 登录认证、双令牌轮换与锁屏', link: '/modules/01-auth-session' },
            { text: '4.2 验证码、密码策略、MFA 与三方登录', link: '/modules/02-security-mfa-social' },
            { text: '4.3 RBAC 功能权限与 5 级数据权限', link: '/modules/03-rbac-permissions' },
            { text: '4.4 用户、角色、部门、岗位与菜单', link: '/modules/04-user-role-org' },
            { text: '4.5 多租户与套餐配额体系', link: '/modules/05-multi-tenant' },
          ],
        },
        {
          text: '基础能力与可选扩展模块',
          collapsed: false,
          items: [
            { text: '4.6 动态参数、租户化字典与国际化', link: '/modules/06-config-dict-i18n' },
            { text: '4.7 文件中心与租户化 BYOS 存储', link: '/modules/07-file-storage' },
            { text: '4.8 通知公告、站内信与 SSE 实时推送', link: '/modules/08-notice-message-sse' },
            { text: '4.9 邮件 / 短信通知渠道与模板', link: '/modules/09-notify-channels' },
            { text: '4.10 定时任务、审计监控与可观测性', link: '/modules/10-monitor-job-observability' },
          ],
        },
      ],

      '/development/': [
        {
          text: '五、开发实战指南',
          collapsed: false,
          items: [
            { text: '5.1 手把手从零新增业务模块（工单实战）', link: '/development/01-add-module-manual' },
            { text: '5.2 Codegen Studio 全栈代码生成', link: '/development/02-codegen-studio' },
            { text: '5.3 React 19 前端开发实战手册', link: '/development/03-frontend-dev-guide' },
            { text: '5.4 Go 后端开发实战手册', link: '/development/04-backend-dev-guide' },
            { text: '5.5 用 AI Skills 协作与派生新项目', link: '/development/05-ai-workflow' },
            { text: '5.6 接入 Java / Python 等其他语言后端', link: '/development/06-multi-language-backend' },
          ],
        },
      ],

      '/operations/': [
        {
          text: '六、部署运维与排错',
          collapsed: false,
          items: [
            { text: '6.1 Docker Compose 与 Nginx 生产部署', link: '/operations/01-docker-deploy' },
            { text: '6.2 自动化测试与质量门禁指南', link: '/operations/02-testing-and-ci' },
            { text: '6.3 新手高频报错与 1 分钟排错 FAQ', link: '/operations/03-faq' },
            { text: '6.4 本教程文档站的运行与静态部署', link: '/operations/04-deploy-docs-site' },
          ],
        },
      ],

      '/reference/': [
        {
          text: '七、术语小百科与参考资料',
          collapsed: false,
          items: [
            { text: '7.1 全站小白术语小百科', link: '/reference/glossary' },
            { text: '7.2 权威参考文章与学习路线书单', link: '/reference/resources' },
          ],
        },
      ],
    },

    outline: {
      level: [2, 3],
      label: '本页目录',
    },

    docFooter: {
      prev: '上一篇',
      next: '下一篇',
    },

    lastUpdated: {
      text: '最后更新',
      formatOptions: {
        dateStyle: 'short',
        timeStyle: 'short',
      },
    },

    returnToTopLabel: '回到顶部',
    sidebarMenuLabel: '菜单',
    darkModeSwitchLabel: '主题切换',
    lightModeSwitchTitle: '切换到浅色模式',
    darkModeSwitchTitle: '切换到深色模式',

    search: {
      provider: 'local',
      options: {
        translations: {
          button: {
            buttonText: '搜索文档',
            buttonAriaLabel: '搜索文档',
          },
          modal: {
            noResultsText: '没有找到相关内容，换个关键词试试（如：数据权限、双令牌、租户）',
            resetButtonTitle: '清空搜索词',
            socialLinks: [
      { icon: 'github', link: 'https://github.com/backbay2-yzg/go-shadcn-rbac' },
    ],

    footer: {
              selectText: '选择',
              navigateText: '切换',
              closeText: '关闭',
            },
          },
        },
      },
    },

    socialLinks: [
      { icon: 'github', link: 'https://github.com/backbay2-yzg/go-shadcn-rbac' },
    ],

    footer: {
      message: '契约优先 · 双数据库等价 · 多租户可开关企业级 RBAC 开发基座',
      copyright: 'RBAC 管理系统基座官方文档 · Mintlify 现代科技风主题',
    },
  },
})
