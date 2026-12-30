import crypto from 'node:crypto'
import {
  apply,
  buildZipBuffer,
  listHistory,
  plan,
  readHistoryEntry,
  runVerification,
  undo,
} from './engine.mjs'
import { scanRepoMeta } from './meta.mjs'
import { validateSpec } from './spec.mjs'

const PREFIX = '/__rbac/codegen'
const LOOPBACK_IPS = new Set(['127.0.0.1', '::1', '::ffff:127.0.0.1'])
const LOOPBACK_HOSTS = new Set(['localhost', '127.0.0.1', '::1', '[::1]'])
const MAX_BODY_BYTES = 2 * 1024 * 1024
const MAX_RUNS = 50
const RUN_TTL_MS = 10 * 60 * 1000

function isLoopbackIp(addr) {
  if (!addr) return false
  return LOOPBACK_IPS.has(addr)
}

function isAllowedHost(hostHeader) {
  if (typeof hostHeader !== 'string' || !hostHeader) return false
  if (/[@/?#\\\s]/.test(hostHeader)) return false
  let hostname = ''
  if (hostHeader.startsWith('[')) {
    const close = hostHeader.indexOf(']')
    if (close === -1) return false
    const rest = hostHeader.slice(close + 1)
    if (rest) {
      if (!/^:\d{1,5}$/.test(rest)) return false
      const port = Number(rest.slice(1))
      if (port < 1 || port > 65535) return false
    }
    hostname = hostHeader.slice(0, close + 1).toLowerCase()
  } else {
    const colon = hostHeader.indexOf(':')
    if (colon !== -1) {
      const portStr = hostHeader.slice(colon + 1)
      if (!/^\d{1,5}$/.test(portStr)) return false
      const port = Number(portStr)
      if (port < 1 || port > 65535) return false
      hostname = hostHeader.slice(0, colon).toLowerCase()
    } else {
      hostname = hostHeader.toLowerCase()
    }
  }
  return LOOPBACK_HOSTS.has(hostname)
}

function isAllowedOrigin(originHeader) {
  if (!originHeader) return true
  try {
    const u = new URL(originHeader)
    return LOOPBACK_HOSTS.has(u.hostname.toLowerCase())
  } catch {
    return false
  }
}

function safeDecodeURIComponent(raw) {
  try {
    return decodeURIComponent(raw)
  } catch {
    return null
  }
}

function constantTimeEq(a, b) {
  if (typeof a !== 'string' || typeof b !== 'string') return false
  const ba = Buffer.from(a)
  const bb = Buffer.from(b)
  if (ba.length !== bb.length) return false
  return crypto.timingSafeEqual(ba, bb)
}

function readJsonBody(req) {
  return new Promise((resolve, reject) => {
    const chunks = []
    let totalBytes = 0
    let done = false

    const fail = (err) => {
      if (done) return
      done = true
      reject(err)
    }

    req.on('data', (chunk) => {
      if (done) return
      const buf = Buffer.isBuffer(chunk) ? chunk : Buffer.from(chunk)
      totalBytes += buf.length
      if (totalBytes > MAX_BODY_BYTES) {
        const err = new Error('Payload too large')
        err.statusCode = 413
        fail(err)
        req.destroy()
        return
      }
      chunks.push(buf)
    })
    req.on('end', () => {
      if (done) return
      done = true
      const raw = Buffer.concat(chunks).toString('utf8')
      if (!raw.trim()) return resolve({})
      try {
        resolve(JSON.parse(raw))
      } catch {
        const err = new Error('Invalid JSON payload')
        err.statusCode = 400
        reject(err)
      }
    })
    req.on('error', fail)
  })
}

function sendJson(res, status, data) {
  res.statusCode = status
  res.setHeader('Content-Type', 'application/json; charset=utf-8')
  res.setHeader('Cache-Control', 'no-store')
  res.end(JSON.stringify(data))
}

function pruneRuns(runs) {
  if (runs.size < MAX_RUNS) return
  for (const [id, st] of runs) {
    if (st.done) {
      if (st.evictTimer) clearTimeout(st.evictTimer)
      runs.delete(id)
      if (runs.size < MAX_RUNS) return
    }
  }
}

/**
 * 创建仅限开发服务器挂载的 /__rbac/codegen/* 中间件。
 * 严格校验 loopback 来源、Origin 与启动期随机 CSRF Token。
 */
export function createCodegenMiddleware({
  repoRoot,
  token,
  allowRemote = process.env.RBAC_CODEGEN_ALLOW_REMOTE === '1',
  verifyRunner = runVerification,
}) {
  const runs = new Map()
  let activeRunId = null

  return async function codegenMiddleware(req, res, next) {
    const rawUrl = req.url || ''
    if (!rawUrl.startsWith(PREFIX)) {
      return next()
    }

    let url
    try {
      url = new URL(rawUrl, 'http://localhost')
    } catch {
      return next()
    }
    if (url.pathname !== PREFIX && !url.pathname.startsWith(`${PREFIX}/`)) {
      return next()
    }
    const subPath = url.pathname.slice(PREFIX.length) || '/'
    const method = (req.method || 'GET').toUpperCase()

    // 1. Loopback, Host (DNS rebinding), Sec-Fetch-Site & Origin guards
    const remoteIp = req.socket?.remoteAddress || ''
    if (!allowRemote && !isLoopbackIp(remoteIp)) {
      return sendJson(res, 403, { error: 'Codegen studio only accepts loopback requests' })
    }
    if (!allowRemote && !isAllowedHost(req.headers?.host)) {
      return sendJson(res, 403, { error: 'Forbidden host for codegen studio' })
    }
    const secFetchSite = String(req.headers?.['sec-fetch-site'] || '').toLowerCase()
    if (!allowRemote && secFetchSite === 'cross-site') {
      return sendJson(res, 403, { error: 'Cross-site requests are forbidden for codegen studio' })
    }
    const origin = req.headers?.origin || ''
    if (!allowRemote && !isAllowedOrigin(origin)) {
      return sendJson(res, 403, { error: 'Forbidden origin for codegen studio' })
    }

    // 2. CSRF token guard:
    //    - All routes accept X-RBAC-Codegen-Token header matching the server CSRF token.
    //    - GET /runs/:id/events ALSO accepts a per-run ?streamToken= (never the master CSRF token).
    const headerToken = String(req.headers?.['x-rbac-codegen-token'] || '')
    const eventsMatch = method === 'GET' ? subPath.match(/^\/runs\/([^/]+)\/events$/) : null
    let authorized = constantTimeEq(headerToken, token)
    if (!authorized && eventsMatch) {
      const runId = safeDecodeURIComponent(eventsMatch[1])
      const runState = runId !== null ? runs.get(runId) : null
      const streamToken = String(url.searchParams.get('streamToken') || '')
      if (runState && runState.streamToken && constantTimeEq(streamToken, runState.streamToken)) {
        authorized = true
      }
    }
    if (!authorized) {
      return sendJson(res, 403, { error: 'Invalid or missing codegen CSRF token' })
    }

    try {
      if (method === 'GET' && subPath === '/meta') {
        return sendJson(res, 200, scanRepoMeta(repoRoot))
      }

      if (method === 'POST' && subPath === '/validate') {
        const body = await readJsonBody(req)
        const meta = scanRepoMeta(repoRoot)
        return sendJson(res, 200, validateSpec(body, meta))
      }

      if (method === 'POST' && subPath === '/preview') {
        const body = await readJsonBody(req)
        return sendJson(res, 200, plan(repoRoot, body))
      }

      if (method === 'POST' && subPath === '/download') {
        const body = await readJsonBody(req)
        const dry = plan(repoRoot, body)
        if (!dry.valid) {
          return sendJson(res, 400, { error: 'Validation failed', errors: dry.errors })
        }
        const zip = buildZipBuffer(dry.files)
        res.statusCode = 200
        res.setHeader('Content-Type', 'application/zip')
        res.setHeader('Content-Disposition', `attachment; filename="${dry.spec.module}-codegen.zip"`)
        res.setHeader('Cache-Control', 'no-store')
        res.end(zip)
        return
      }

      if (method === 'POST' && subPath === '/apply') {
        if (activeRunId) {
          return sendJson(res, 409, {
            error: `Another codegen run "${activeRunId}" is still verifying`,
            activeRunId,
          })
        }
        const body = await readJsonBody(req)
        if (activeRunId) {
          return sendJson(res, 409, {
            error: `Another codegen run "${activeRunId}" is still verifying`,
            activeRunId,
          })
        }
        const specInput = body?.spec ?? body
        const force = Boolean(body?.force)
        const skipVerify = Boolean(body?.skipVerify)
        const applied = apply(repoRoot, specInput, { force })
        pruneRuns(runs)
        const streamToken = crypto.randomBytes(24).toString('hex')
        const runState = {
          runId: applied.runId,
          streamToken,
          events: [],
          clients: new Set(),
          done: false,
          evictTimer: null,
        }
        runs.set(applied.runId, runState)

        const emit = (ev) => {
          if (runState.done) return
          runState.events.push(ev)
          const line = `data: ${JSON.stringify(ev)}\n\n`
          for (const client of runState.clients) {
            client.write(line)
          }
          if (ev.type === 'done') {
            runState.done = true
            for (const client of runState.clients) {
              client.end()
            }
            runState.clients.clear()
            runState.evictTimer = setTimeout(() => {
              runs.delete(applied.runId)
            }, RUN_TTL_MS)
            runState.evictTimer.unref?.()
          }
        }

        if (skipVerify) {
          emit({ type: 'done', ok: true, results: [] })
        } else {
          activeRunId = applied.runId
          void Promise.resolve()
            .then(() => verifyRunner(repoRoot, emit))
            .then((result) => {
              if (!runState.done) {
                emit({ type: 'done', ok: Boolean(result?.ok), results: result?.steps ?? [] })
              }
            })
            .catch((err) => {
              if (!runState.done) {
                emit({ type: 'error', message: String(err?.message || err) })
                emit({ type: 'done', ok: false, results: [] })
              }
            })
            .finally(() => {
              if (activeRunId === applied.runId) {
                activeRunId = null
              }
            })
        }

        return sendJson(res, 200, {
          runId: applied.runId,
          streamToken,
          summary: applied.plan.summary,
          files: applied.plan.files.map((f) => ({ path: f.path, layer: f.layer, action: f.action })),
        })
      }

      if (eventsMatch) {
        const runId = safeDecodeURIComponent(eventsMatch[1])
        if (runId === null) {
          return sendJson(res, 400, { error: 'Invalid runId encoding' })
        }
        const runState = runs.get(runId)
        if (!runState) {
          return sendJson(res, 404, { error: `Run "${runId}" not found` })
        }
        res.statusCode = 200
        res.setHeader('Content-Type', 'text/event-stream; charset=utf-8')
        res.setHeader('Cache-Control', 'no-cache, no-transform')
        res.setHeader('Connection', 'keep-alive')
        for (const ev of runState.events) {
          res.write(`data: ${JSON.stringify(ev)}\n\n`)
        }
        if (runState.done) {
          res.end()
          return
        }
        runState.clients.add(res)
        req.on('close', () => {
          runState.clients.delete(res)
        })
        return
      }

      if (method === 'GET' && subPath === '/history') {
        return sendJson(res, 200, { items: listHistory(repoRoot) })
      }

      const detailMatch = method === 'GET' && subPath.match(/^\/history\/([^/]+)$/)
      if (detailMatch) {
        const runId = safeDecodeURIComponent(detailMatch[1])
        if (runId === null) {
          return sendJson(res, 400, { error: 'Invalid runId encoding' })
        }
        return sendJson(res, 200, readHistoryEntry(repoRoot, runId))
      }

      const undoMatch = method === 'POST' && subPath.match(/^\/history\/([^/]+)\/undo$/)
      if (undoMatch) {
        if (activeRunId) {
          return sendJson(res, 409, {
            error: `Cannot undo while codegen run "${activeRunId}" is still verifying`,
            activeRunId,
          })
        }
        const runId = safeDecodeURIComponent(undoMatch[1])
        if (runId === null) {
          return sendJson(res, 400, { error: 'Invalid runId encoding' })
        }
        return sendJson(res, 200, undo(repoRoot, runId))
      }

      return sendJson(res, 404, { error: 'Not found' })
    } catch (err) {
      const status = err?.statusCode || (err?.validationErrors || err?.dirtyTargets ? 400 : 500)
      return sendJson(res, status, {
        error: err?.message || 'Internal error',
        errors: err?.validationErrors,
        dirtyTargets: err?.dirtyTargets,
      })
    }
  }
}
