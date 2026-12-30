import crypto from 'node:crypto'
import fs from 'node:fs'
import path from 'node:path'
import { spawn } from 'node:child_process'
import { allocatePermissionIds, scanRepoMeta } from './meta.mjs'
import { validateSpec } from './spec.mjs'
import { renderArtifacts } from './templates.mjs'

const ALLOWED_WRITE_PREFIXES = [
  'contracts/',
  'db/migrations/',
  'backends/go/internal/',
  'backends/go/test/integration/',
  'web/src/',
  'codegen/',
]

const DERIVED_GENERATED_FILES = [
  'web/src/routeTree.gen.ts',
  'web/src/api/schema.d.ts',
]

function sha256(content) {
  return crypto.createHash('sha256').update(content, 'utf8').digest('hex')
}

function normalizeRel(p) {
  return String(p || '').replace(/\\/g, '/').replace(/^\/+/, '')
}

export function assertAllowedPath(repoRoot, relPath) {
  const norm = normalizeRel(relPath)
  if (norm.includes('..') || !ALLOWED_WRITE_PREFIXES.some((p) => norm.startsWith(p))) {
    throw new Error(`Write path not in whitelist: ${relPath}`)
  }
  const abs = path.resolve(repoRoot, norm)
  const rootAbs = path.resolve(repoRoot)
  if (!abs.startsWith(rootAbs + path.sep)) {
    throw new Error(`Path escapes repo root: ${relPath}`)
  }
  return { norm, abs }
}

function injectMarkers(before, replacements, filePath) {
  let content = before
  for (const { marker, snippet } of replacements) {
    const idx = content.indexOf(marker)
    if (idx === -1) {
      throw new Error(`Injection marker "${marker}" not found in ${filePath}`)
    }
    content = content.slice(0, idx) + snippet + content.slice(idx)
  }
  return content
}

/**
 * 轻量行级差异输出（供预览页与 CLI 展示修改文件的精确变更上下文）。
 */
export function buildUnifiedDiff(before, after, filePath) {
  const a = before.split('\n')
  const b = after.split('\n')
  const out = [`--- a/${filePath}`, `+++ b/${filePath}`]
  let i = 0
  let j = 0
  while (i < a.length || j < b.length) {
    if (i < a.length && j < b.length && a[i] === b[j]) {
      i++
      j++
      continue
    }
    const ctxStart = Math.max(0, i - 2)
    let nextMatchI = -1
    let nextMatchJ = -1
    // 找下一次同步点（插入为主，优先在 b 中向前查找 a[i]）
    if (i < a.length) {
      for (let k = j; k < Math.min(b.length, j + 120); k++) {
        if (b[k] === a[i]) {
          nextMatchI = i
          nextMatchJ = k
          break
        }
      }
    }
    if (nextMatchI === -1) {
      out.push(`@@ -${i + 1} +${j + 1} @@`)
      for (let c = ctxStart; c < i; c++) out.push(` ${a[c]}`)
      while (i < a.length) out.push(`-${a[i++]}`)
      while (j < b.length) out.push(`+${b[j++]}`)
      break
    }
    out.push(`@@ -${ctxStart + 1} +${Math.max(1, j - (i - ctxStart) + 1)} @@`)
    for (let c = ctxStart; c < i; c++) out.push(` ${a[c]}`)
    for (let k = j; k < nextMatchJ; k++) out.push(`+${b[k]}`)
    for (let c = nextMatchI; c < Math.min(a.length, nextMatchI + 2); c++) out.push(` ${a[c]}`)
    i = nextMatchI
    j = nextMatchJ
  }
  return out.join('\n')
}

/**
 * Dry-run 规划：校验 spec，渲染全部新增文件与修改文件及其 diff，不写盘。
 */
export function plan(repoRoot, rawSpec) {
  const meta = scanRepoMeta(repoRoot)
  const check = validateSpec(rawSpec, meta)
  if (!check.valid) {
    return { valid: false, errors: check.errors, spec: check.spec, files: [], summary: null }
  }
  const permIds = allocatePermissionIds(meta, check.spec.parentDirId, check.spec.menuId)
  const rendered = renderArtifacts(check.spec, meta, permIds)

  const files = []
  const existingErrors = []
  for (const nf of rendered.newFiles) {
    const { norm, abs } = assertAllowedPath(repoRoot, nf.path)
    if (fs.existsSync(abs)) {
      existingErrors.push({
        field: 'files',
        message: `Target file already exists and will not be overwritten: ${norm}`,
      })
      continue
    }
    files.push({
      path: norm,
      layer: nf.layer,
      action: 'add',
      content: nf.content,
      before: '',
      diff: '',
    })
  }
  if (existingErrors.length > 0) {
    return { valid: false, errors: existingErrors, spec: check.spec, files: [], summary: null }
  }
  for (const inj of rendered.injections) {
    const { norm, abs } = assertAllowedPath(repoRoot, inj.path)
    const before = fs.readFileSync(abs, 'utf8')
    const after = injectMarkers(before, inj.replacements, norm)
    files.push({
      path: norm,
      layer: inj.layer,
      action: 'modify',
      content: after,
      before,
      diff: buildUnifiedDiff(before, after, norm),
    })
  }

  const dirtySet = new Set(meta.gitDirtyFiles)
  const dirtyTargets = files.map((f) => f.path).filter((p) => dirtySet.has(p))

  return {
    valid: true,
    errors: [],
    spec: check.spec,
    files,
    summary: {
      ...rendered.summary,
      addedCount: files.filter((f) => f.action === 'add').length,
      modifiedCount: files.filter((f) => f.action === 'modify').length,
      dirtyTargets,
    },
  }
}

/**
 * 写入全部生成产物并在 codegen/.history/<runId>.json 记录快照与哈希（用于安全撤销）。
 */
export function apply(repoRoot, rawSpec, options = {}) {
  const result = plan(repoRoot, rawSpec)
  if (!result.valid) {
    const err = new Error('Spec validation failed')
    err.validationErrors = result.errors
    throw err
  }
  if (!options.force && result.summary.dirtyTargets.length > 0) {
    const err = new Error(`Target files have uncommitted changes: ${result.summary.dirtyTargets.join(', ')}`)
    err.dirtyTargets = result.summary.dirtyTargets
    throw err
  }

  const runId = `${new Date().toISOString().replace(/[:.]/g, '-')}_${result.spec.module}`
  const derivedSnapshots = []
  for (const rel of DERIVED_GENERATED_FILES) {
    const { norm, abs } = assertAllowedPath(repoRoot, rel)
    if (fs.existsSync(abs)) {
      derivedSnapshots.push({
        path: norm,
        before: fs.readFileSync(abs, 'utf8'),
        beforeMtimeMs: fs.statSync(abs).mtimeMs,
      })
    }
  }
  const records = []

  for (const f of result.files) {
    const { norm, abs } = assertAllowedPath(repoRoot, f.path)
    const beforeMtimeMs = f.action === 'modify' && fs.existsSync(abs) ? fs.statSync(abs).mtimeMs : null
    fs.mkdirSync(path.dirname(abs), { recursive: true })
    fs.writeFileSync(abs, f.content, 'utf8')
    records.push({
      path: norm,
      layer: f.layer,
      action: f.action,
      before: f.action === 'modify' ? f.before : null,
      beforeMtimeMs,
      beforeHash: f.action === 'modify' ? sha256(f.before) : null,
      afterHash: sha256(f.content),
    })
  }

  const histDir = path.join(repoRoot, 'codegen', '.history')
  fs.mkdirSync(histDir, { recursive: true })
  const historyEntry = {
    runId,
    module: result.spec.module,
    entity: result.spec.entity,
    titleZh: result.spec.titleZh,
    titleEn: result.spec.titleEn,
    template: result.spec.template,
    createdAt: new Date().toISOString(),
    spec: result.spec,
    summary: result.summary,
    status: 'applied',
    files: records,
    derivedSnapshots,
    steps: [],
  }
  fs.writeFileSync(path.join(histDir, `${runId}.json`), JSON.stringify(historyEntry, null, 2), 'utf8')

  return { runId, plan: result, history: historyEntry }
}

export function listHistory(repoRoot) {
  const histDir = path.join(repoRoot, 'codegen', '.history')
  if (!fs.existsSync(histDir)) return []
  return fs
    .readdirSync(histDir)
    .filter((f) => f.endsWith('.json'))
    .sort()
    .reverse()
    .map((file) => {
      try {
        const data = JSON.parse(fs.readFileSync(path.join(histDir, file), 'utf8'))
        return {
          runId: data.runId,
          module: data.module,
          entity: data.entity,
          titleZh: data.titleZh,
          titleEn: data.titleEn,
          template: data.template,
          createdAt: data.createdAt,
          status: data.status,
          addedCount: data.summary?.addedCount ?? 0,
          modifiedCount: data.summary?.modifiedCount ?? 0,
          spec: data.spec,
        }
      } catch {
        return null
      }
    })
    .filter(Boolean)
}

export function readHistoryEntry(repoRoot, runId) {
  if (!/^[a-zA-Z0-9._-]+$/.test(runId)) throw new Error('Invalid runId')
  const file = path.join(repoRoot, 'codegen', '.history', `${runId}.json`)
  if (!fs.existsSync(file)) throw new Error(`History run "${runId}" not found`)
  return JSON.parse(fs.readFileSync(file, 'utf8'))
}

/**
 * 强哈希校验撤销：若任何目标文件在生成后被手工修改，拒绝撤销并返回冲突列表。
 */
export function undo(repoRoot, runId) {
  const entry = readHistoryEntry(repoRoot, runId)
  if (entry.status === 'reverted') {
    return { runId, reverted: true, alreadyReverted: true, conflicts: [] }
  }
  const conflicts = []
  for (const f of entry.files) {
    const { abs } = assertAllowedPath(repoRoot, f.path)
    if (!fs.existsSync(abs)) {
      if (f.action === 'modify') conflicts.push({ path: f.path, reason: 'File was deleted' })
      continue
    }
    const currentHash = sha256(fs.readFileSync(abs, 'utf8'))
    if (currentHash !== f.afterHash) {
      conflicts.push({ path: f.path, reason: 'File was modified after generation' })
    }
  }
  if (conflicts.length > 0) {
    return { runId, reverted: false, conflicts }
  }

  for (const f of entry.files) {
    const { abs } = assertAllowedPath(repoRoot, f.path)
    if (f.action === 'add') {
      if (fs.existsSync(abs)) fs.unlinkSync(abs)
      // 清理空父目录（仅限生成模块目录）
      try {
        const dir = path.dirname(abs)
        if (fs.readdirSync(dir).length === 0) fs.rmdirSync(dir)
      } catch {
        // ignore
      }
    } else if (f.action === 'modify' && typeof f.before === 'string') {
      fs.writeFileSync(abs, f.before, 'utf8')
      if (typeof f.beforeMtimeMs === 'number') {
        const dt = new Date(f.beforeMtimeMs)
        try {
          fs.utimesSync(abs, dt, dt)
        } catch {
          // ignore
        }
      }
    }
  }

  // 还原 pnpm gen:api / pnpm gen:routes 生成的派生文件快照，避免残留指向已删除路由的导入
  for (const snap of entry.derivedSnapshots ?? []) {
    const { abs } = assertAllowedPath(repoRoot, snap.path)
    if (typeof snap.before === 'string') {
      fs.mkdirSync(path.dirname(abs), { recursive: true })
      fs.writeFileSync(abs, snap.before, 'utf8')
      if (typeof snap.beforeMtimeMs === 'number') {
        const dt = new Date(snap.beforeMtimeMs)
        try {
          fs.utimesSync(abs, dt, dt)
        } catch {
          // ignore
        }
      }
    }
  }

  entry.status = 'reverted'
  entry.revertedAt = new Date().toISOString()
  fs.writeFileSync(
    path.join(repoRoot, 'codegen', '.history', `${runId}.json`),
    JSON.stringify(entry, null, 2),
    'utf8'
  )
  return { runId, reverted: true, conflicts: [] }
}

/**
 * 固定白名单校验步骤（不接受任意命令参数，防命令注入）。
 */
export async function runVerification(repoRoot, onEvent = () => {}) {
  const isWin = process.platform === 'win32'
  const pnpmCmd = isWin ? 'pnpm.cmd' : 'pnpm'
  const steps = [
    { id: 'gen-api', label: 'pnpm gen:api', cmd: pnpmCmd, args: ['gen:api'], cwd: path.join(repoRoot, 'web') },
    { id: 'gen-routes', label: 'pnpm gen:routes', cmd: pnpmCmd, args: ['gen:routes'], cwd: path.join(repoRoot, 'web') },
    { id: 'preflight', label: 'preflight.mjs --strict', cmd: process.execPath, args: [path.join(repoRoot, '.agents/skills/rbac-verify/scripts/preflight.mjs'), '--strict'], cwd: repoRoot },
    { id: 'go-vet', label: 'go vet ./...', cmd: 'go', args: ['vet', './...'], cwd: path.join(repoRoot, 'backends/go') },
    { id: 'go-contract', label: 'go test contract & migrations', cmd: 'go', args: ['test', '-count=1', './internal/infra/db', './internal/router'], cwd: path.join(repoRoot, 'backends/go') },
    { id: 'web-tsc', label: 'tsc -b', cmd: pnpmCmd, args: ['exec', 'tsc', '-b'], cwd: path.join(repoRoot, 'web') },
  ]

  const results = []
  let failed = false
  for (const st of steps) {
    if (failed) {
      const skipped = { id: st.id, label: st.label, status: 'skipped', durationMs: 0, output: '' }
      results.push(skipped)
      onEvent({ type: 'step', step: skipped })
      continue
    }
    const started = Date.now()
    onEvent({ type: 'step', step: { id: st.id, label: st.label, status: 'running', durationMs: 0, output: '' } })
    const res = await execStep(st.cmd, st.args, st.cwd)
    const item = {
      id: st.id,
      label: st.label,
      status: res.code === 0 ? 'passed' : 'failed',
      durationMs: Date.now() - started,
      output: res.output,
    }
    results.push(item)
    onEvent({ type: 'step', step: item })
    if (res.code !== 0) failed = true
  }
  return { ok: !failed, steps: results }
}

function execStep(cmd, args, cwd) {
  return new Promise((resolve) => {
    const child = spawn(cmd, args, {
      cwd,
      shell: process.platform === 'win32' && cmd.endsWith('.cmd'),
      stdio: ['ignore', 'pipe', 'pipe'],
    })
    let out = ''
    child.stdout.on('data', (d) => { out += d.toString() })
    child.stderr.on('data', (d) => { out += d.toString() })
    child.on('error', (err) => resolve({ code: 1, output: out + String(err) }))
    child.on('close', (code) => resolve({ code: code ?? 1, output: out.trim() }))
  })
}

/**
 * 零依赖 Store 模式 ZIP 打包器（用于 Web 端预览/下载生成文件包）。
 */
export function buildZipBuffer(files) {
  const localParts = []
  const centralParts = []
  let offset = 0

  for (const f of files) {
    const nameBuf = Buffer.from(normalizeRel(f.path), 'utf8')
    const dataBuf = Buffer.from(f.content ?? '', 'utf8')
    const crc = crc32(dataBuf)

    const local = Buffer.alloc(30 + nameBuf.length)
    local.writeUInt32LE(0x04034b50, 0)
    local.writeUInt16LE(20, 4)
    local.writeUInt16LE(0x0800, 6) // UTF-8
    local.writeUInt16LE(0, 8) // STORE
    local.writeUInt32LE(crc, 14)
    local.writeUInt32LE(dataBuf.length, 18)
    local.writeUInt32LE(dataBuf.length, 22)
    local.writeUInt16LE(nameBuf.length, 26)
    nameBuf.copy(local, 30)
    localParts.push(local, dataBuf)

    const central = Buffer.alloc(46 + nameBuf.length)
    central.writeUInt32LE(0x02014b50, 0)
    central.writeUInt16LE(20, 4)
    central.writeUInt16LE(20, 6)
    central.writeUInt16LE(0x0800, 8)
    central.writeUInt16LE(0, 10)
    central.writeUInt32LE(crc, 16)
    central.writeUInt32LE(dataBuf.length, 20)
    central.writeUInt32LE(dataBuf.length, 24)
    central.writeUInt16LE(nameBuf.length, 28)
    central.writeUInt32LE(offset, 42)
    nameBuf.copy(central, 46)
    centralParts.push(central)

    offset += local.length + dataBuf.length
  }

  const centralBuf = Buffer.concat(centralParts)
  const eocd = Buffer.alloc(22)
  eocd.writeUInt32LE(0x06054b50, 0)
  eocd.writeUInt16LE(files.length, 8)
  eocd.writeUInt16LE(files.length, 10)
  eocd.writeUInt32LE(centralBuf.length, 12)
  eocd.writeUInt32LE(offset, 16)

  return Buffer.concat([...localParts, centralBuf, eocd])
}

const CRC_TABLE = (() => {
  const t = new Uint32Array(256)
  for (let i = 0; i < 256; i++) {
    let c = i
    for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1
    t[i] = c >>> 0
  }
  return t
})()

function crc32(buf) {
  let c = 0xffffffff
  for (let i = 0; i < buf.length; i++) c = CRC_TABLE[(c ^ buf[i]) & 0xff] ^ (c >>> 8)
  return (c ^ 0xffffffff) >>> 0
}
