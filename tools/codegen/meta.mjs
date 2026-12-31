import fs from 'node:fs'
import path from 'node:path'
import { execFileSync } from 'node:child_process'

/**
 * 从 SQL VALUES 块中提取每个元组内的值列表（正确处理单引号字符串与 '' 转义）。
 */
function parseSqlValueTuples(valuesBlock) {
  const tuples = []
  let i = 0
  const n = valuesBlock.length
  while (i < n) {
    // 跳过行注释 -- ...
    if (valuesBlock[i] === '-' && valuesBlock[i + 1] === '-') {
      while (i < n && valuesBlock[i] !== '\n') i++
      continue
    }
    if (valuesBlock[i] !== '(') {
      i++
      continue
    }
    i++ // skip '('
    const vals = []
    let cur = ''
    let inQuote = false
    let depth = 0
    while (i < n) {
      const ch = valuesBlock[i]
      if (inQuote) {
        if (ch === "'") {
          if (valuesBlock[i + 1] === "'") {
            cur += "''"
            i += 2
            continue
          }
          inQuote = false
        }
        cur += ch
        i++
        continue
      }
      if (ch === "'") {
        inQuote = true
        cur += ch
        i++
        continue
      }
      if (ch === '(') {
        depth++
        cur += ch
        i++
        continue
      }
      if (ch === ')') {
        if (depth === 0) {
          vals.push(cur.trim())
          i++
          break
        }
        depth--
        cur += ch
        i++
        continue
      }
      if (ch === ',' && depth === 0) {
        vals.push(cur.trim())
        cur = ''
        i++
        continue
      }
      cur += ch
      i++
    }
    if (vals.length > 0) tuples.push(vals)
  }
  return tuples
}

function unquoteSql(val) {
  if (!val) return ''
  const trimmed = val.trim()
  if (trimmed.startsWith("'") && trimmed.endsWith("'") && trimmed.length >= 2) {
    return trimmed.slice(1, -1).replace(/''/g, "'")
  }
  return trimmed
}

function isPermBlockFree(occupied, menuId) {
  return (
    !occupied.has(menuId) &&
    !occupied.has(menuId + 1) &&
    !occupied.has(menuId + 2) &&
    !occupied.has(menuId + 3) &&
    !occupied.has(menuId + 4)
  )
}

function findFreeBusinessMenuId(occupied, startMenuId) {
  let candidate = Math.max(10100, startMenuId)
  if (candidate % 1000 === 0) candidate += 100
  while (!isPermBlockFree(occupied, candidate)) {
    candidate += 100
    if (candidate % 1000 === 0) candidate += 100
  }
  return candidate
}

function parseLocaleKeys(source) {
  const keys = new Set()
  const eqIdx = source.indexOf('=')
  if (eqIdx === -1) return keys
  const start = source.indexOf('{', eqIdx)
  if (start === -1) return keys

  let i = start + 1
  const n = source.length
  const stack = []
  let expectKey = true
  let lastKey = ''

  while (i < n) {
    const ch = source[i]
    if (/\s/.test(ch)) {
      i++
      continue
    }
    if (ch === '/' && source[i + 1] === '/') {
      i += 2
      while (i < n && source[i] !== '\n') i++
      continue
    }
    if (ch === '/' && source[i + 1] === '*') {
      i += 2
      while (i < n && !(source[i] === '*' && source[i + 1] === '/')) i++
      i += 2
      continue
    }
    if (ch === "'" || ch === '"' || ch === '`') {
      const q = ch
      let val = ''
      i++
      while (i < n) {
        if (source[i] === '\\' && i + 1 < n) {
          val += source[i + 1]
          i += 2
          continue
        }
        if (source[i] === q) {
          i++
          break
        }
        val += source[i]
        i++
      }
      if (expectKey) {
        let j = i
        while (j < n && /\s/.test(source[j])) j++
        if (source[j] === ':') {
          lastKey = val
          if (stack.length === 0) keys.add(val)
          else if (stack.length === 1 && (stack[0] === 'menu' || stack[0] === 'perm')) {
            keys.add(`${stack[0]}.${val}`)
          }
          expectKey = false
          i = j + 1
        }
      }
      continue
    }
    if (ch === '{') {
      stack.push(lastKey)
      lastKey = ''
      expectKey = true
      i++
      continue
    }
    if (ch === '}') {
      if (stack.length === 0) break
      stack.pop()
      lastKey = ''
      expectKey = false
      i++
      continue
    }
    if (ch === ',') {
      expectKey = true
      lastKey = ''
      i++
      continue
    }
    if (expectKey && /[a-zA-Z0-9_$]/.test(ch)) {
      let j = i
      while (j < n && /[a-zA-Z0-9_$]/.test(source[j])) j++
      const ident = source.slice(i, j)
      let k = j
      while (k < n && /\s/.test(source[k])) k++
      if (source[k] === ':') {
        lastKey = ident
        if (stack.length === 0) keys.add(ident)
        else if (stack.length === 1 && (stack[0] === 'menu' || stack[0] === 'perm')) {
          keys.add(`${stack[0]}.${ident}`)
        }
        expectKey = false
        i = k + 1
        continue
      }
      i = j
      continue
    }
    i++
  }
  return keys
}

function scanRouteFiles(dir, prefix, out) {
  for (const ent of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, ent.name)
    if (ent.isDirectory()) {
      scanRouteFiles(full, `${prefix}/${ent.name}`, out)
    } else if (ent.isFile() && /\.(tsx|ts)$/.test(ent.name)) {
      const base = ent.name.replace(/\.(tsx|ts)$/, '')
      out.add(`${prefix}/${base}`)
      if (base === 'index' && prefix) {
        out.add(prefix)
      }
    }
  }
}

/**
 * 扫描仓库元数据（完全不依赖数据库连接）：
 * - 下一个 6 位迁移编号
 * - 已存在的表名、字典类型、菜单目录、已占用权限 ID / code / path
 * - 已存在的 OpenAPI paths 与 operationId
 * - 已注册的前端图标名称
 * - git 工作区状态
 */
export function scanRepoMeta(repoRoot) {
  const pgDir = path.join(repoRoot, 'db', 'migrations', 'postgres')
  const sqlFiles = fs.existsSync(pgDir)
    ? fs.readdirSync(pgDir).filter((f) => f.endsWith('.up.sql')).sort()
    : []

  let maxMig = 0
  const existingTables = new Set()
  const dictTypes = []
  const dictTypeSet = new Set()
  const dirs = []
  const dirSeen = new Set()
  const occupiedPermIds = new Set()
  const existingPermCodes = new Set()
  const existingMenuPaths = new Set()

  for (const file of sqlFiles) {
    const m = /^(\d{6})_/.exec(file)
    if (m) maxMig = Math.max(maxMig, Number(m[1]))
    const content = fs.readFileSync(path.join(pgDir, file), 'utf8')

    for (const tm of content.matchAll(/CREATE\s+TABLE\s+(?:IF\s+NOT\s+EXISTS\s+)?([a-zA-Z0-9_]+)/gi)) {
      existingTables.add(tm[1].toLowerCase())
    }

    // 解析 sys_dict_type 种子（按列头解析）
    const dictBlockRe = /INSERT\s+INTO\s+sys_dict_type\s*\(([^)]+)\)\s*VALUES([\s\S]*?);/gi
    for (const blk of content.matchAll(dictBlockRe)) {
      const cols = blk[1].split(',').map((s) => s.trim().toLowerCase())
      const codeIdx = cols.indexOf('code')
      const nameIdx = cols.indexOf('name')
      if (codeIdx === -1 || nameIdx === -1) continue
      for (const row of parseSqlValueTuples(blk[2])) {
        const code = unquoteSql(row[codeIdx])
        const name = unquoteSql(row[nameIdx])
        if (code && !dictTypeSet.has(code)) {
          dictTypeSet.add(code)
          dictTypes.push({ code, name })
        }
      }
    }

    // 解析 sys_permission 种子（动态按 INSERT 列头映射，兼容含/不含 i18n_key、status 等列的历史迁移）
    const permBlockRe = /INSERT\s+INTO\s+sys_permission\s*\(([^)]+)\)\s*VALUES([\s\S]*?);/gi
    for (const blk of content.matchAll(permBlockRe)) {
      const cols = blk[1].split(',').map((s) => s.trim().toLowerCase())
      const idIdx = cols.indexOf('id')
      const typeIdx = cols.indexOf('type')
      const titleIdx = cols.indexOf('title')
      const codeIdx = cols.indexOf('code')
      const pathIdx = cols.indexOf('path')
      if (idIdx === -1 || typeIdx === -1) continue
      for (const row of parseSqlValueTuples(blk[2])) {
        const id = Number(row[idIdx])
        if (!Number.isFinite(id) || id <= 0) continue
        const type = unquoteSql(row[typeIdx])
        const title = titleIdx >= 0 ? unquoteSql(row[titleIdx]) : ''
        const code = codeIdx >= 0 ? unquoteSql(row[codeIdx]) : ''
        const menuPath = pathIdx >= 0 ? unquoteSql(row[pathIdx]) : ''
        occupiedPermIds.add(id)
        if (code) existingPermCodes.add(code)
        if (menuPath) existingMenuPaths.add(menuPath)
        if (type === 'dir' && !dirSeen.has(id)) {
          dirSeen.add(id)
          dirs.push({ id, title, path: menuPath })
        }
      }
    }
  }

  // 解析 OpenAPI paths 与 operationId
  const openapiPath = path.join(repoRoot, 'contracts', 'openapi.yaml')
  const existingApiPaths = new Set()
  const existingOperationIds = new Set()
  if (fs.existsSync(openapiPath)) {
    const raw = fs.readFileSync(openapiPath, 'utf8')
    for (const m of raw.matchAll(/^  (\/[^\s:]+):\s*$/gm)) {
      existingApiPaths.add(m[1])
    }
    for (const m of raw.matchAll(/^\s+operationId:\s*([a-zA-Z0-9_]+)\s*$/gm)) {
      existingOperationIds.add(m[1])
    }
  }

  // 解析前端图标注册表
  const iconsPath = path.join(repoRoot, 'web', 'src', 'lib', 'icons.ts')
  const icons = []
  if (fs.existsSync(iconsPath)) {
    const raw = fs.readFileSync(iconsPath, 'utf8')
    const regMatch = /export\s+const\s+iconRegistry[^=]*=\s*\{([\s\S]*?)\}/m.exec(raw)
    if (regMatch) {
      for (const m of regMatch[1].matchAll(/\b([A-Z][a-zA-Z0-9]*)\b/g)) {
        if (!icons.includes(m[1])) icons.push(m[1])
      }
    }
  }

  // 扫描已有 Go 业务模块目录名
  const goModuleDir = path.join(repoRoot, 'backends', 'go', 'internal', 'module')
  const existingGoModules = new Set()
  if (fs.existsSync(goModuleDir)) {
    for (const ent of fs.readdirSync(goModuleDir, { withFileTypes: true })) {
      if (ent.isDirectory()) {
        existingGoModules.add(ent.name.toLowerCase().replace(/[^a-z0-9]/g, ''))
      }
    }
  }

  // 递归扫描已有前端认证路由路径
  const routesDir = path.join(repoRoot, 'web', 'src', 'routes', '_authenticated')
  const existingRoutePaths = new Set()
  if (fs.existsSync(routesDir)) {
    scanRouteFiles(routesDir, '', existingRoutePaths)
  }

  // 扫描 zh-CN.ts 顶层键以及 menu.* / perm.* 键
  const zhLocalePath = path.join(repoRoot, 'web', 'src', 'i18n', 'locales', 'zh-CN.ts')
  const existingLocaleKeys = fs.existsSync(zhLocalePath)
    ? parseLocaleKeys(fs.readFileSync(zhLocalePath, 'utf8'))
    : new Set()

  // 计算下一个可用 10000+ 业务目录段
  const usedBlocks = new Set([...occupiedPermIds].filter((id) => id >= 10000).map((id) => Math.floor(id / 1000) * 1000))
  let nextBusinessDirId = 10000
  while (usedBlocks.has(nextBusinessDirId)) nextBusinessDirId += 1000

  // 计算每个已有目录下推荐的下一个百位菜单 ID（严格遵守 1000..9999 基座保留，业务模块一律 10000+ 且校验 5 个连续 ID）
  const dirsWithNext = dirs
    .sort((a, b) => a.id - b.id)
    .map((d) => {
      let nextMenuId
      if (d.id >= 10000) {
        const base = Math.floor(d.id / 1000) * 1000
        nextMenuId = base + 100
        while (nextMenuId < base + 1000 && !isPermBlockFree(occupiedPermIds, nextMenuId)) {
          nextMenuId += 100
        }
        if (nextMenuId >= base + 1000) {
          nextMenuId = findFreeBusinessMenuId(occupiedPermIds, nextBusinessDirId + 100)
        }
      } else {
        nextMenuId = findFreeBusinessMenuId(occupiedPermIds, nextBusinessDirId + 100)
      }
      return { ...d, nextMenuId }
    })

  // 检查 git 工作区变更文件（禁用 quotepath、NUL 分隔、展开未跟踪目录）
  let gitDirtyFiles = []
  try {
    const out = execFileSync(
      'git',
      ['-c', 'core.quotepath=false', 'status', '--porcelain=v1', '-z', '-uall'],
      {
        cwd: repoRoot,
        encoding: 'utf8',
        stdio: ['ignore', 'pipe', 'ignore'],
      }
    )
    const tokens = out.split('\0')
    const dirtySet = new Set()
    for (let i = 0; i < tokens.length; i++) {
      const entry = tokens[i]
      if (entry.length < 4) continue
      const status = entry.slice(0, 2)
      const filePath = entry.slice(3).replace(/\\/g, '/')
      const isRenameOrCopy = status[0] === 'R' || status[0] === 'C' || status[1] === 'R' || status[1] === 'C'
      if (!status.trim() || status === '!!') {
        if (isRenameOrCopy) i++
        continue
      }
      if (filePath) dirtySet.add(filePath)
      if (isRenameOrCopy) {
        const origPath = (tokens[++i] || '').replace(/\\/g, '/')
        if (origPath) dirtySet.add(origPath)
      }
    }
    gitDirtyFiles = [...dirtySet].sort()
  } catch {
    // 非 git 仓库或未安装 git 时忽略
  }

  return {
    nextMigrationNumber: String(maxMig + 1).padStart(6, '0'),
    nextBusinessDirId,
    dirs: dirsWithNext,
    dictTypes,
    icons,
    occupiedPermIds: [...occupiedPermIds].sort((a, b) => a - b),
    existingTables: [...existingTables].sort(),
    existingPermCodes: [...existingPermCodes].sort(),
    existingMenuPaths: [...existingMenuPaths].sort(),
    existingApiPaths: [...existingApiPaths].sort(),
    existingOperationIds: [...existingOperationIds].sort(),
    existingGoModules: [...existingGoModules].sort(),
    existingRoutePaths: [...existingRoutePaths].sort(),
    existingLocaleKeys: [...existingLocaleKeys].sort(),
    gitDirtyFiles,
  }
}

/**
 * 为目标目录分配可用的菜单 ID 与 4 个按钮 ID（query / create / update / delete）。
 * 业务模块菜单与按钮严格分配在 10000+ 号段（1000..9999 为基座保留），并校验连续 5 个 ID 均未占用。
 */
export function allocatePermissionIds(meta, parentDirId, requestedMenuId) {
  const occupied = new Set(meta.occupiedPermIds || [])
  const nextBizBase = Math.max(10000, Number(meta.nextBusinessDirId) || 10000)
  const reqMenu = Number(requestedMenuId) || 0
  let dirId = Number(parentDirId) || 0
  let createNewDir = false
  if (dirId === 0) {
    dirId = nextBizBase
    while (occupied.has(dirId) || (reqMenu > 0 && dirId >= reqMenu && dirId <= reqMenu + 4)) {
      dirId += 1000
    }
    createNewDir = true
  }

  let menuId = reqMenu
  if (menuId <= 0) {
    if (dirId >= 10000) {
      const base = Math.floor(dirId / 1000) * 1000
      menuId = base + 100
      while (menuId < base + 1000 && !isPermBlockFree(occupied, menuId)) {
        menuId += 100
      }
      if (menuId >= base + 1000) {
        menuId = findFreeBusinessMenuId(occupied, nextBizBase + 100)
      }
    } else {
      // 基座目录 (1000..9999) 下挂载业务菜单时，菜单与按钮 ID 仍必须分配在 10000+ 号段
      menuId = findFreeBusinessMenuId(occupied, nextBizBase + 100)
    }
  }
  return {
    createNewDir,
    dirId,
    menuId,
    queryId: menuId + 1,
    createId: menuId + 2,
    updateId: menuId + 3,
    deleteId: menuId + 4,
  }
}
