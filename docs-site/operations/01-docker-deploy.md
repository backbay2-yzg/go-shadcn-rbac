# 6.1 Docker Compose 与 Nginx 生产部署

> **一句话看懂**：项目在 `deploy/` 目录已经帮你写好了生产级 `Dockerfile.go`、`Dockerfile.web`、`nginx.conf` 和 PostgreSQL / MySQL 两套 Docker Compose 编排文件。你只需准备好安全环境变量（尤其是 `JWT_SECRET` 和 `ENCRYPTION_KEY`），一条命令即可部署上线！

---

## 1. 生产容器部署拓扑图

```mermaid
flowchart TB
    USER["外部用户浏览器 (HTTPS)"] --> EDGE["边缘 HTTPS 反向代理 / 云 LB<br/>(终结 TLS 证书)"]
    EDGE --> NG["web 容器 (Nginx :3000 -> :80)<br/>• 托管 React 静态产物 (/assets 强缓存 30 天)<br/>• client_max_body_size 25m<br/>• /api/v1/message/stream 专用无缓冲 SSE 代理<br/>• /api/* 代理至 backend:8080"]
    NG --> GO["backend 容器 (Go :8080, APP_ENV=prod)<br/>挂载持久卷 rbac_uploads:/app/uploads"]
    GO --> DB[("postgres:16-alpine 或 mysql:8.0<br/>挂载持久卷 pg_data / mysql_data")]
    GO --> RED[("redis:7-alpine<br/>共享缓存 / 会话吊销 / 分布式锁")]
    PROM["Prometheus"] -.->|"携带 X-Metrics-Token<br/>拉取 /metrics"| GO
```

---

## 2. 生产一键部署命令（PG / MySQL 切换）

::: code-group
```bash [PostgreSQL（推荐默认）]
JWT_SECRET="$(openssl rand -base64 36)" \
ENCRYPTION_KEY="$(openssl rand -base64 36)" \
CORS_ORIGINS="https://admin.example.com" \
  docker compose -f deploy/docker-compose.yml up -d --build
```

```bash [MySQL 8.0]
JWT_SECRET="$(openssl rand -base64 36)" \
ENCRYPTION_KEY="$(openssl rand -base64 36)" \
CORS_ORIGINS="https://admin.example.com" \
  docker compose -f deploy/docker-compose.yml -f deploy/docker-compose.mysql.yml up -d --build
```

```powershell [Windows PowerShell（生成强随机密钥启动 PG）]
$env:JWT_SECRET = -join ((48..57 + 65..90 + 97..122) | Get-Random -Count 48 | ForEach-Object {[char]$_})
$env:ENCRYPTION_KEY = -join ((48..57 + 65..90 + 97..122) | Get-Random -Count 48 | ForEach-Object {[char]$_})
$env:CORS_ORIGINS = "https://admin.example.com"
docker compose -f deploy/docker-compose.yml up -d --build
```
:::

---

## 3. 生产上线前「8 项必检安全加固清单」

| 检查项 | 环境变量 / 配置项 | 为什么要改？ |
| :---: | :--- | :--- |
| **1** | **`JWT_SECRET`** | 必须 ≥ 32 字符强随机串，绝不使用代码库里的示例串 |
| **2** | **`ENCRYPTION_KEY`** | 强烈建议独立于 `JWT_SECRET` 配置 ≥ 32 字符密钥，确保将来轮换 JWT 密钥时不影响解密历史 S3/SMTP/MFA 密文 |
| **3** | **`CORS_ORIGINS`** | 务必从 `*` 收敛为真实前端域名（如 `https://admin.example.com`） |
| **4** | **`TRUSTED_PROXIES`** | 只信任你的 Nginx / 云负载均衡网段，防止黑客伪造 `X-Forwarded-For` 绕过 IP 黑名单和限流 |
| **5** | **`admin` 初始密码** | 首次登录后立刻修改 `admin / admin123`，并建议为超管开启 MFA！ |
| **6** | **数据库默认密码** | 生产环境替换 `docker-compose.yml` 中的 `rbac_password`，且不要把 5432/3306 端口暴露给公网 |
| **7** | **`APP_OBSERVABILITY_METRICS_TOKEN`** | 开启 Prometheus 监控时必配强令牌，防止 `/metrics` 被公网未授权抓取 |
| **8** | **多机集群 `APP_SNOWFLAKE_NODE`** | 若部署多个 `backend` 副本，给每台实例分配不同的机器号（`0–1023`），且务必连接同一个 Redis |

---

## 4. `deploy/nginx.conf` 3 处关键配置解读

别小看仓库自带的 46 行 `nginx.conf`，它帮你提前避开了生产环境 3 个最常见的坑：

1. **大文件上传防 `413 Request Entity Too Large`**：Nginx 默认只允许传 1MB，配置里已设为 `client_max_body_size 25m`（与后端 20 MiB 文件上限完美匹配）。
2. **SSE 实时推送绝不卡顿**：专门为 `location = /api/v1/message/stream` 关闭了代理缓冲（`proxy_buffering off; proxy_cache off;`）、开启 HTTP/1.1 空连接头并拉长读超时至 `3600s`。
3. **React 单页应用（SPA）刷新不 404**：`location / { try_files $uri $uri/ /index.html; }`，保证在 `/system/users` 按 `F5` 刷新浏览器时不会报 Nginx 404，而是交回 React Router 接管！

---

## 延伸阅读与权威参考

- **Nginx 反向代理官方指南**：[NGINX Reverse Proxy Documentation](https://docs.nginx.com/nginx/admin-guide/web-server/reverse-proxy/)
- **Docker 生产安全最佳实践**：[Docker Security Best Practices](https://docs.docker.com/engine/security/)

下一篇看看如何用一整套自动化测试给你的代码质量保驾护航：[6.2 自动化测试与质量门禁指南](/operations/02-testing-and-ci)。
