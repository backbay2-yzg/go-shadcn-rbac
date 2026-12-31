# 1.2 开发环境保姆级安装

> **一句话看懂**：想在自己电脑上运行或改造这套系统，先选好你的目标——**只体验系统**，装一个 Docker 就够了；**要做二次开发**，按清单装好 Git、Go、Node.js 22 和 pnpm 即可。

---

## 1. 我需要装哪些软件？（按需对照表）

不要一股脑全装，先看你需要哪一档：

| 工具 | 它是干嘛的（大白话） | 仅体验运行 | 本地二次开发 | 版本要求 |
| :--- | :--- | :---: | :---: | :--- |
| **Git** | 下载代码、管理代码版本（相当于“代码时光机”） | 必须 | 必须 | 任意新版 |
| **Docker Desktop** | 一键打包运行数据库、Redis、前后端的“集装箱引擎” | 推荐 | 可选 | 24+（含 Compose v2） |
| **Go** | 运行和编译本项目后端代码的编程语言环境 | 不需要 | 必须 | **Go 1.24+**（以 `backends/go/go.mod` 为准） |
| **Node.js** | 运行前端 React、代码生成引擎和文档站的 JS 运行时 | 不需要 | 必须 | **Node 22 LTS+** |
| **pnpm** | 比 npm 更省空间、更快的前端依赖包管理工具 | 不需要 | 必须 | **pnpm 10+** |
| **VS Code** | 最受欢迎的免费写代码编辑器 | 可选 | 推荐 | 任意新版 |

::: tip 零安装数据库福利！
做本地开发时，你**不需要自己手动安装 PostgreSQL 或 MySQL**！本项目在 `backends/go/cmd/devpg` 内置了零依赖的**内嵌 PostgreSQL**，一条 `go run ./cmd/devpg` 就能直接启动数据库。
:::

---

## 2. 逐项保姆级安装步骤

### 第一步：安装 Git（拉取代码必备）

::: code-group
```powershell [Windows]
# 方式一（推荐）：使用 Windows 自带 winget 一键安装
winget install --id Git.Git -e --source winget

# 方式二：官网下载安装包，一路点 Next 即可
# https://git-scm.com/downloads/win
```

```bash [macOS]
# 终端敲 git 会自动弹窗引导安装 Xcode Command Line Tools，或用 Homebrew：
brew install git
```

```bash [Linux (Ubuntu/Debian)]
sudo apt update && sudo apt install -y git
```
:::

验证安装（打开新终端输入）：
```bash
git --version
# 看到类似 git version 2.4x.x 即成功
```

---

### 第二步：安装 Docker Desktop（只想一键跑起来看这里）

- 前往官网下载对应系统版本：[Docker Desktop 官方下载](https://www.docker.com/products/docker-desktop/)
- Windows 用户安装时确保勾选 **WSL 2** 引擎（安装向导会自动提示）。
- 安装后启动桌面端小鲸鱼图标，等左下角变绿后验证：

```bash
docker --version
docker compose version
```

---

### 第三步：安装 Go（二次开发后端必备）

1. 前往官网下载安装：[Go 官方下载页面](https://go.dev/dl/)（国内可访问 [Go 中文镜像站](https://golang.google.cn/dl/)）。
2. 安装完成后**重启终端**，验证并配置国内模块加速代理（防止下载依赖超时）：

```bash
go version
# 看到类似 go version go1.24.x 或更高即成功

# 国内网络强烈建议配置 Go Proxy 加速
go env -w GOPROXY=https://goproxy.cn,direct
```

---

### 第四步：安装 Node.js 22+ 与 pnpm 10+（前端 / 代码生成 / 文档站必备）

1. 前往 [Node.js 官网](https://nodejs.org/zh-cn) 下载 **22.x LTS** 安装包（一路默认安装）。
2. 打开新终端启用 `pnpm`（Node 自带 Corepack，或者直接用 npm 全局装）：

```bash
node -v
# 确认显示 v22.x.x 或更高

# 安装 pnpm 10
npm install -g pnpm@10

# 验证 pnpm
pnpm -v
```

::: details 国内网络提速：配置 npm / pnpm 国内镜像
如果执行 `pnpm install` 下载缓慢，可切换国内淘宝镜像源：
```bash
pnpm config set registry https://registry.npmmirror.com
```
:::

---

### 第五步：安装编辑器 VS Code（推荐）

前往 [VS Code 官网](https://code.visualstudio.com/) 下载安装，顺手在左侧扩展商店装这几个免费插件，开发体验立刻翻倍：
- **Go**（官方插件，Go 代码提示与跳转）
- **ESLint** & **Prettier**（前端代码风格检查与自动格式化）
- **Tailwind CSS IntelliSense**（前端样式智能补全）
- **YAML**（编辑 `contracts/openapi.yaml` 契约文件有语法提示）

---

## 3. 零基础终端命令行 5 分钟速通

很多新手怕“黑框框”（Windows 推荐用 **PowerShell / Windows Terminal**，macOS/Linux 用自带 **Terminal**），其实日常只需要记住这 **6 条命令**：

| 命令 | 意思（大白话） | 举例 |
| :--- | :--- | :--- |
| `pwd` | 我现在在哪个文件夹？ | `pwd` |
| `ls` | 看看当前文件夹里有哪些文件 | `ls` |
| `cd 路径` | 切换到指定文件夹（`cd ..` 返回上一级） | `cd backends/go` |
| `Ctrl + C` | 强制停止正在运行的程序（最常用救急键！） | 停止正在跑的后端或前端服务 |
| `↑` / `↓` 方向键 | 翻出刚才敲过的历史命令，不用重敲 | 按上箭头再回车即可重跑 |
| `Tab` 键 | 自动补全文件名/文件夹名（敲前两字母按 Tab） | 输入 `cd back` 按 `Tab` 自动补成 `backends/` |

::: warning Windows 用户的环境变量小贴士
文档中给的启动命令有时需要临时传环境变量（比如 `JWT_SECRET`）：
- **macOS / Linux / Git Bash** 写法：`JWT_SECRET="xxx" docker compose ...`
- **Windows PowerShell** 写法：`$env:JWT_SECRET="xxx"; docker compose ...`

本手册所有涉及环境变量的命令都会同时提供 **PowerShell** 和 **Bash** 两个标签页，直接复制对应系统的即可！
:::

---

## 延伸阅读与权威参考

- **Git 入门**：[廖雪峰 Git 教程](https://liaoxuefeng.com/books/git/introduction/index.html) / [Pro Git 官方免费中文书](https://git-scm.com/book/zh/v2)
- **Docker 入门**：[Docker 官方 Get Started](https://docs.docker.com/get-started/) / [Docker — 从入门到实践（免费开源中文书）](https://yeasy.gitbook.io/docker_practice/)
- **Go 语言入门**：[Go 官方中文互动指南（A Tour of Go）](https://tour.go-zh.org/welcome/1)
- **Node & pnpm**：[pnpm 官方中文文档](https://pnpm.io/zh/)

环境都装好后，进入最爽的一步：[1.3 5 分钟把项目跑起来](/getting-started/03-quick-start)！
