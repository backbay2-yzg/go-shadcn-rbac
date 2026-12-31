#!/usr/bin/env node
/**
 * 教程文档站静态质量校验脚本（零外部依赖，Node 22+）：
 *   1. 检查 config.mts 中声明的所有侧边栏/导航栏路径是否均有真实 .md 文件；
 *   2. 提取全部 ```mermaid 代码块，校验图表头合法性、语法基础规范并统计图表分布；
 *   3. 校验全部 33 张基座数据表与 18 个模块 Tag 均已在教程文档中覆盖讲解。
 */

import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const docsRoot = path.resolve(__dirname, '..')

const REQUIRED_TABLES = [
  'sys_tenant_package',
  'sys_tenant_package_permission',
  'sys_tenant',
  'sys_permission',
  'sys_config',
  'sys_dict_type',
  'sys_dict_data',
  'sys_storage_config',
  'sys_dept',
  'sys_post',
  'sys_user_post',
  'sys_user',
  'sys_user_password_history',
  'sys_role',
  'sys_user_role',
  'sys_role_permission',
  'sys_role_dept',
  'sys_user_session',
  'sys_login_log',
  'sys_operation_log',
  'sys_api_log',
  'sys_tenant_config',
  'sys_file',
  'sys_notice',
  'sys_notice_read',
  'sys_job',
  'sys_job_log',
  'sys_message',
  'sys_notify_channel',
  'sys_notify_template',
  'sys_notify_log',
  'sys_user_social',
  'sys_user_mfa',
]

const REQUIRED_TAGS = [
  'public',
  'auth',
  'user',
  'role',
  'permission',
  'dept',
  'post',
  'dict',
  'config',
  'file',
  'monitor',
  'job',
  'notice',
  'message',
  'notify',
  'social',
  'devtools',
  'tenant',
]

const VALID_MERMAID_HEADERS = [
  /^flowchart\s+(TD|TB|BT|RL|LR)\b/,
  /^graph\s+(TD|TB|BT|RL|LR)\b/,
  /^sequenceDiagram\b/,
  /^erDiagram\b/,
  /^stateDiagram(-v2)?\b/,
  /^classDiagram\b/,
  /^mindmap\b/,
  /^gantt\b/,
  /^xychart-beta\b/,
]

function walkMarkdown(dir) {
  const results = []
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    if (entry.name === 'node_modules' || entry.name === '.vitepress') continue
    const full = path.join(dir, entry.name)
    if (entry.isDirectory()) {
      results.push(...walkMarkdown(full))
    } else if (entry.isFile() && entry.name.endsWith('.md')) {
      results.push(full)
    }
  }
  return results.sort()
}

let errors = 0
const mdFiles = walkMarkdown(docsRoot)

// 1. 校验 config.mts 内的链接指向
const configText = fs.readFileSync(path.join(docsRoot, '.vitepress', 'config.mts'), 'utf8')
const linkRe = /link:\s*'(\/[^']+)'/g
let linkMatch
const checkedLinks = new Set()
while ((linkMatch = linkRe.exec(configText)) !== null) {
  const route = linkMatch[1]
  if (checkedLinks.has(route)) continue
  checkedLinks.add(route)
  const target = route === '/' ? path.join(docsRoot, 'index.md') : path.join(docsRoot, `${route.slice(1)}.md`)
  if (!fs.existsSync(target)) {
    console.error(`[LINK ERROR] 路由 ${route} 缺少对应文件: ${path.relative(docsRoot, target)}`)
    errors++
  }
}

// 2. 提取并校验全部 Mermaid 代码块 + 汇总全站文本
const mermaidStats = new Map()
let totalMermaid = 0
let combinedText = ''

for (const file of mdFiles) {
  const rel = path.relative(docsRoot, file).replace(/\\/g, '/')
  const content = fs.readFileSync(file, 'utf8')
  combinedText += '\n' + content

  const fenceRe = /```mermaid\r?\n([\s\S]*?)```/g
  let m
  let blockIdx = 0
  while ((m = fenceRe.exec(content)) !== null) {
    blockIdx++
    totalMermaid++
    const body = m[1].trim()
    if (!body) {
      console.error(`[MERMAID ERROR] ${rel} 第 ${blockIdx} 张图为空`)
      errors++
      continue
    }
    const firstLine = body
      .split(/\r?\n/)
      .map((l) => l.trim())
      .find((l) => l && !l.startsWith('%%')) || ''

    const matched = VALID_MERMAID_HEADERS.some((re) => re.test(firstLine))
    if (!matched) {
      console.error(`[MERMAID ERROR] ${rel} 第 ${blockIdx} 张图头不合法: "${firstLine}"`)
      errors++
      continue
    }

    const kind = firstLine.split(/\s+/)[0]
    mermaidStats.set(kind, (mermaidStats.get(kind) || 0) + 1)

    // 额外校验：检测 flowchart/graph 中未加引号却含小括号的节点标签（常见 Mermaid 语法坑）
    if (/^(flowchart|graph)\b/.test(firstLine)) {
      const lines = body.split(/\r?\n/)
      for (let i = 1; i < lines.length; i++) {
        const line = lines[i].trim()
        if (!line || line.startsWith('%%') || line.startsWith('subgraph') || line === 'end' || line.startsWith('style ') || line.startsWith('classDef ') || line.startsWith('class ')) {
          continue
        }
        // 检查形如 id[未加引号(括号)] 的标签
        const unquotedBracket = /\b[A-Za-z0-9_]+\[([^"\]]*[()（）][^"\]]*)\]/g
        let um
        while ((um = unquotedBracket.exec(line)) !== null) {
          if (/[()]/.test(um[1])) {
            console.error(`[MERMAID WARN/ERR] ${rel} 第 ${blockIdx} 张图第 ${i + 1} 行方括号标签含英文括号但未加引号: ${um[0]}`)
            errors++
          }
        }
      }
    }

    // 额外校验：检测 sequenceDiagram 的 Note / 消息行中含未转义英文分号 `;`（Mermaid 会当语句分隔符报错）
    if (/^sequenceDiagram\b/.test(firstLine)) {
      const lines = body.split(/\r?\n/)
      for (let i = 1; i < lines.length; i++) {
        const line = lines[i].trim()
        if (/^Note\s+(over|left of|right of)\b/i.test(line) && line.includes(';')) {
          console.error(`[MERMAID WARN/ERR] ${rel} 第 ${blockIdx} 张图第 ${i + 1} 行 sequenceDiagram Note 含英文分号 ';': ${line}`)
          errors++
        }
      }
    }
  }
}

// 3. 校验全部 33 张表与 18 个模块 Tag 覆盖率
const missingTables = REQUIRED_TABLES.filter((t) => !combinedText.includes(t))
const missingTags = REQUIRED_TAGS.filter((t) => !new RegExp(`\\b${t}\\b`).test(combinedText))

if (missingTables.length > 0) {
  console.error(`[COVERAGE ERROR] 遗漏数据库表 (${missingTables.length}): ${missingTables.join(', ')}`)
  errors++
}
if (missingTags.length > 0) {
  console.error(`[COVERAGE ERROR] 遗漏模块 Tag (${missingTags.length}): ${missingTags.join(', ')}`)
  errors++
}

console.log(`=== docs-site 校验报告 ===`)
console.log(`Markdown 文档数: ${mdFiles.length}`)
console.log(`侧边栏/导航路由: ${checkedLinks.size}`)
console.log(`Mermaid 图表总数: ${totalMermaid}`)
for (const [k, v] of [...mermaidStats.entries()].sort()) {
  console.log(`  - ${k}: ${v}`)
}
console.log(`33 张基座表覆盖: ${REQUIRED_TABLES.length - missingTables.length}/${REQUIRED_TABLES.length}`)
console.log(`18 个模块 Tag 覆盖: ${REQUIRED_TAGS.length - missingTags.length}/${REQUIRED_TAGS.length}`)

if (errors > 0) {
  console.error(`\n校验失败：发现 ${errors} 处问题。`)
  process.exit(1)
}
console.log(`\n校验通过！所有链接、Mermaid 图表语法与业务覆盖度均达标。`)
