# 6.4 本教程文档站的本地运行与静态部署

> **一句话看懂**：你正在阅读的这套教程文档站位于仓库根目录的 **`docs-site/`**，基于 **VitePress** 构建。打包后是 100% 纯静态 HTML/JS/CSS（连中文全文搜索也是离线本地的），扔到 **GitHub Pages、Nginx、Vercel、Cloudflare Pages 或任意内网服务器**就能秒开！

---

## 1. 本地运行、打包与质量检查

在仓库根目录或 `docs-site/` 目录下执行：

::: code-group
```bash [直接用 pnpm（推荐，跨平台通用）]
cd docs-site

# 首次安装依赖
pnpm install

# 本地开发预览（热更新，默认 http://localhost:5174）
pnpm dev

# 静态打包（自带严格死链检查，产物输出至 docs-site/.vitepress/dist/）
pnpm build

# 本地预览打包后的静态站点（默认 http://localhost:4174）
pnpm preview

# 校验全站 Mermaid 图表语法 + 33 张表与 18 模块覆盖率
pnpm check:mermaid
```

```bash [使用仓库根目录 Makefile 快捷命令]
make dev-docs     # 启动本地文档预览
make build-docs   # 构建静态文档站点
```
:::

---

## 2. 怎么给教程续写新章节？（随业务一起演进）

当你基于本基座开发了新的业务模块，只需 2 步就能把业务手册加进来：
1. 在 `docs-site/modules/` 或新建目录下放你的 `.md` 文件（支持标准 Markdown、代码组 `::: code-group`、折叠块 `::: details` 以及任意 `mermaid` 架构/ER/时序图）；
2. 在 `docs-site/.vitepress/config.mts` 的 `themeConfig.sidebar` 里追加一行导航链接，运行 `pnpm check:mermaid && pnpm build` 校验零死链即可！

---

## 3. 三种生产静态部署模板（开箱即用）

### 方式一：部署到自有 Nginx 服务器

先把 `docs-site/.vitepress/dist/` 上传到服务器的 `/var/www/rbac-docs`，配置极简 Nginx 虚拟主机：

```nginx
server {
    listen 80;
    server_name docs.example.com;

    root /var/www/rbac-docs;
    index index.html;

    gzip on;
    gzip_types text/plain text/css application/json application/javascript application/xml image/svg+xml;

    location /assets/ {
        expires 30d;
        add_header Cache-Control "public, immutable";
    }

    location / {
        try_files $uri $uri.html $uri/ =404;
    }

    error_page 404 /404.html;
}
```

### 方式二：打包为超轻量 Docker 镜像（仅 ~25MB）

```dockerfile
FROM node:22-alpine AS builder
WORKDIR /app
RUN corepack enable && corepack prepare pnpm@10 --activate
COPY docs-site/package.json docs-site/pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile
COPY docs-site/ ./
RUN pnpm build

FROM nginx:1.27-alpine
COPY --from=builder /app/.vitepress/dist /usr/share/nginx/html
EXPOSE 80
```

### 方式三：免费托管到 GitHub Pages

::: warning 注意 `base` 路径配置
如果部署到 `https://<用户名>.github.io/<仓库名>/`（非自定义根域名），请在 `docs-site/.vitepress/config.mts` 中加上 `base: '/<仓库名>/'`。
:::

在 `.github/workflows/deploy-docs.yml` 中使用官方 `actions/deploy-pages` 即可推送代码自动发版：

```yaml
name: Deploy Docs Site
on:
  push:
    branches: [main]
    paths: ['docs-site/**']
permissions:
  contents: read
  pages: write
  id-token: write
jobs:
  build-and-deploy:
    runs-on: ubuntu-latest
    environment:
      name: github-pages
      url: ${{ steps.deployment.outputs.page_url }}
    steps:
      - uses: actions/checkout@v4
      - uses: pnpm/action-setup@v4
        with: { version: 10 }
      - uses: actions/setup-node@v4
        with: { node-version: 22 }
      - run: cd docs-site && pnpm install && pnpm check:mermaid && pnpm build
      - uses: actions/upload-pages-artifact@v3
        with: { path: docs-site/.vitepress/dist }
      - id: deployment
        uses: actions/deploy-pages@v4
```

---

## 延伸阅读与权威参考

- **VitePress 官方部署指南**：[VitePress — 部署你的站点（中文）](https://vitepress.dev/zh/guide/deploy)

接下来是零基础读者随时可以翻阅的两份压箱底附录：[7.1 全站小白术语小百科](/reference/glossary) 与 [7.2 权威参考文章与学习路线书单](/reference/resources)。
