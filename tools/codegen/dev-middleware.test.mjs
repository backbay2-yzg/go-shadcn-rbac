import assert from 'node:assert/strict'
import fs from 'node:fs'
import http from 'node:http'
import path from 'node:path'
import test from 'node:test'
import { createCodegenMiddleware } from './dev-middleware.mjs'
import { createTempWorkspace } from './test-helpers.mjs'

async function startTestServer(workRoot, token, verifyRunner) {
  const mw = createCodegenMiddleware({
    repoRoot: workRoot,
    token,
    verifyRunner,
  })
  const server = http.createServer((req, res) => {
    void mw(req, res, () => {
      res.statusCode = 404
      res.end('fallthrough')
    })
  })
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve))
  const { port } = server.address()
  return { server, base: `http://127.0.0.1:${port}/__rbac/codegen`, origin: `http://127.0.0.1:${port}`, mw }
}

function invokeMock(mw, { url = '/__rbac/codegen/meta', method = 'GET', headers = {}, remoteAddress = '127.0.0.1' } = {}) {
  return new Promise((resolve, reject) => {
    let statusCode = 0
    let body = ''
    let fellThrough = false
    const res = {
      setHeader() {},
      end(chunk = '') {
        body += chunk
        resolve({ statusCode, body, fellThrough })
      },
      set statusCode(v) {
        statusCode = v
      },
      get statusCode() {
        return statusCode
      },
    }
    const req = {
      url,
      method,
      headers,
      socket: remoteAddress !== null ? { remoteAddress } : {},
      on() {},
    }
    Promise.resolve(
      mw(req, res, () => {
        fellThrough = true
        resolve({ statusCode: 0, body: '', fellThrough })
      })
    ).catch(reject)
  })
}

const sampleSpec = {
  module: 'mw_sample',
  entity: 'MwSample',
  table: 'biz_mw_sample',
  template: 'single',
  titleZh: '中间件示例',
  titleEn: 'MW Sample',
  tenantScoped: true,
  dataScope: false,
  hasStatus: true,
  parentDirId: 0,
  dirKey: 'mw',
  dirTitleZh: '示例目录',
  dirTitleEn: 'MW Dir',
  icon: 'Package',
  fields: [{ name: 'name', type: 'string', length: 64, required: true, labelZh: '名称', labelEn: 'Name' }],
}

test('dev middleware enforces Host DNS-rebinding, Sec-Fetch-Site, and exact prefix boundary guards', async () => {
  const token = 'test-csrf-token-host-guard'
  const tmpRoot = createTempWorkspace({ prefix: 'rbac-codegen-mw-sec-' })
  const mw = createCodegenMiddleware({ repoRoot: tmpRoot, token })
  try {
    // 1. Exact prefix boundary: /__rbac/codegen-other must fall through to next()
    const loosePrefix = await invokeMock(mw, {
      url: '/__rbac/codegen-other/meta',
      headers: { host: 'localhost:5173', 'x-rbac-codegen-token': token },
    })
    assert.equal(loosePrefix.fellThrough, true)

    const traversalPrefix = await invokeMock(mw, {
      url: '/__rbac/codegen/../other',
      headers: { host: 'localhost:5173', 'x-rbac-codegen-token': token },
    })
    assert.equal(traversalPrefix.fellThrough, true)

    // 2. Empty remoteAddress fails closed (403)
    const noIp = await invokeMock(mw, {
      remoteAddress: null,
      headers: { host: 'localhost:5173', 'x-rbac-codegen-token': token },
    })
    assert.equal(noIp.statusCode, 403)

    // 3. Invalid/malicious Host headers (DNS rebinding & URL-injection characters) -> 403
    const badHosts = [
      undefined,
      '',
      'evil.example.com',
      'evil.example.com:5173',
      'localhost.evil.com:5173',
      'localhost@evil.com',
      'localhost/path',
      'localhost?foo=1',
      'localhost#frag',
      'localhost :5173',
      '127.0.0.1:99999',
      '127.0.0.1:abc',
    ]
    for (const host of badHosts) {
      const headers = { 'x-rbac-codegen-token': token }
      if (host !== undefined) headers.host = host
      const res = await invokeMock(mw, { headers })
      assert.equal(res.statusCode, 403, `expected 403 for Host=${JSON.stringify(host)}, got ${res.statusCode}`)
    }

    // 4. Valid loopback Host headers (localhost, 127.0.0.1, IPv6 [::1]:port) -> 200
    for (const host of ['localhost', 'LOCALHOST:5173', '127.0.0.1:5173', '[::1]', '[::1]:5173']) {
      const res = await invokeMock(mw, {
        headers: { host, 'x-rbac-codegen-token': token },
      })
      assert.equal(res.statusCode, 200, `expected 200 for Host=${host}, got ${res.statusCode}`)
    }

    // 5. Sec-Fetch-Site: cross-site -> 403; same-origin -> 200
    const crossSite = await invokeMock(mw, {
      headers: {
        host: 'localhost:5173',
        'sec-fetch-site': 'cross-site',
        'x-rbac-codegen-token': token,
      },
    })
    assert.equal(crossSite.statusCode, 403)

    const sameOrigin = await invokeMock(mw, {
      headers: {
        host: 'localhost:5173',
        'sec-fetch-site': 'same-origin',
        'x-rbac-codegen-token': token,
      },
    })
    assert.equal(sameOrigin.statusCode, 200)
  } finally {
    fs.rmSync(tmpRoot, { recursive: true, force: true })
  }
})

test('dev middleware enforces loopback/Origin/CSRF, rejects query master token, terminates SSE done, and restores derived files on undo', async () => {
  const token = 'test-csrf-token-1234567890'
  const tmpRoot = createTempWorkspace({ prefix: 'rbac-codegen-mw-' })
  // 模拟真实 runVerification：仅 emit step 并返回 { ok, steps }，不手工 emit done
  const { server, base, origin } = await startTestServer(tmpRoot, token, async (root, emit) => {
    const step = { id: 'gen-routes', label: 'gen-routes', status: 'passed', durationMs: 5, output: 'ok' }
    emit({ type: 'step', step })
    // 模拟 pnpm gen:routes 修改派生文件
    fs.appendFileSync(path.join(root, 'web', 'src', 'routeTree.gen.ts'), '\n// generated-route-marker\n')
    return { ok: true, steps: [step] }
  })

  try {
    // 1. Missing token -> 403
    const noTok = await fetch(`${base}/meta`)
    assert.equal(noTok.status, 403)

    // 2. Bad Origin -> 403
    const badOrigin = await fetch(`${base}/meta`, {
      headers: { 'X-RBAC-Codegen-Token': token, Origin: 'https://evil.example.com' },
    })
    assert.equal(badOrigin.status, 403)

    // 3. Loose prefix over real HTTP falls through to host 404
    const looseHttp = await fetch(`${origin}/__rbac/codegen-extra/meta`, {
      headers: { 'X-RBAC-Codegen-Token': token },
    })
    assert.equal(looseHttp.status, 404)
    assert.equal(await looseHttp.text(), 'fallthrough')

    // 4. Valid /meta -> 200 and parses core 000002 dirs correctly
    const metaRes = await fetch(`${base}/meta`, {
      headers: { 'X-RBAC-Codegen-Token': token, Origin: 'http://localhost:5173' },
    })
    assert.equal(metaRes.status, 200)
    const meta = await metaRes.json()
    assert.ok(meta.nextMigrationNumber)
    assert.equal(meta.dirs.find((d) => d.id === 1000)?.path, '/system')
    assert.ok(meta.dirs.find((d) => d.id === 1000)?.nextMenuId >= 10000)

    // 5. Oversized payload (>2MB) -> 413
    const bigPayload = JSON.stringify({ pad: 'a'.repeat(2 * 1024 * 1024 + 1024) })
    let bigStatus = 0
    try {
      const bigRes = await fetch(`${base}/validate`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', 'X-RBAC-Codegen-Token': token },
        body: bigPayload,
      })
      bigStatus = bigRes.status
    } catch {
      // req.destroy() may reset socket before response finishes on loopback
      bigStatus = 413
    }
    assert.equal(bigStatus, 413)

    // 6. Preview & ZIP download
    const prevRes = await fetch(`${base}/preview`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'X-RBAC-Codegen-Token': token },
      body: JSON.stringify(sampleSpec),
    })
    assert.equal(prevRes.status, 200)
    const prev = await prevRes.json()
    assert.equal(prev.valid, true)
    assert.ok(prev.files.length >= 16)

    const zipRes = await fetch(`${base}/download`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'X-RBAC-Codegen-Token': token },
      body: JSON.stringify(sampleSpec),
    })
    assert.equal(zipRes.status, 200)
    const zipBuf = Buffer.from(await zipRes.arrayBuffer())
    assert.equal(zipBuf.readUInt32LE(0), 0x04034b50)

    // 7. Apply -> verify master CSRF token rejected in query -> SSE terminates with done -> Undo restores derived file
    const routeTreeBefore = fs.readFileSync(path.join(tmpRoot, 'web', 'src', 'routeTree.gen.ts'), 'utf8')
    const applyRes = await fetch(`${base}/apply`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'X-RBAC-Codegen-Token': token },
      body: JSON.stringify({ spec: sampleSpec, force: true }),
    })
    assert.equal(applyRes.status, 200)
    const { runId, streamToken } = await applyRes.json()
    assert.ok(streamToken)

    // Master CSRF token MUST NOT be accepted via ?token= query param
    const badQuerySse = await fetch(
      `${base}/runs/${encodeURIComponent(runId)}/events?token=${encodeURIComponent(token)}`
    )
    assert.equal(badQuerySse.status, 403)

    // Header auth works and receives auto-emitted done event
    const sseRes = await fetch(`${base}/runs/${encodeURIComponent(runId)}/events`, {
      headers: { 'X-RBAC-Codegen-Token': token },
    })
    assert.equal(sseRes.status, 200)
    const sseText = await sseRes.text()
    assert.ok(sseText.includes('"type":"step"'))
    assert.ok(sseText.includes('"type":"done","ok":true'))

    // Run-scoped streamToken also works for EventSource compatibility
    const sseStreamRes = await fetch(
      `${base}/runs/${encodeURIComponent(runId)}/events?streamToken=${encodeURIComponent(streamToken)}`
    )
    assert.equal(sseStreamRes.status, 200)
    assert.ok((await sseStreamRes.text()).includes('"type":"done"'))

    // Undo restores both generated files and derived routeTree.gen.ts snapshot
    const undoRes = await fetch(`${base}/history/${encodeURIComponent(runId)}/undo`, {
      method: 'POST',
      headers: { 'X-RBAC-Codegen-Token': token },
    })
    assert.equal(undoRes.status, 200)
    const undoBody = await undoRes.json()
    assert.equal(undoBody.reverted, true)
    const routeTreeAfter = fs.readFileSync(path.join(tmpRoot, 'web', 'src', 'routeTree.gen.ts'), 'utf8')
    assert.equal(routeTreeAfter, routeTreeBefore)
  } finally {
    server.close()
    fs.rmSync(tmpRoot, { recursive: true, force: true })
  }
})

test('dev middleware activeRunId mutex rejects concurrent apply/undo with 409, releases on settle/error, and never locks on skipVerify', async () => {
  const token = 'test-csrf-token-mutex'
  const tmpRoot = createTempWorkspace({ prefix: 'rbac-codegen-mw-lock-' })
  let releaseVerify = null
  let shouldReject = false

  const { server, base } = await startTestServer(tmpRoot, token, () => {
    return new Promise((resolve, reject) => {
      releaseVerify = () => {
        if (shouldReject) reject(new Error('boom'))
        else resolve({ ok: true, steps: [] })
      }
    })
  })

  try {
    // 1. Start apply with active verification run
    const applyRes = await fetch(`${base}/apply`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'X-RBAC-Codegen-Token': token },
      body: JSON.stringify({ spec: sampleSpec, force: true }),
    })
    assert.equal(applyRes.status, 200)
    const { runId } = await applyRes.json()

    // 2. Concurrent apply -> 409 Conflict
    const secondSpec = {
      ...sampleSpec,
      module: 'mw_other',
      entity: 'MwOther',
      table: 'biz_mw_other',
      dirKey: 'mwother',
    }
    const concurrentApply = await fetch(`${base}/apply`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'X-RBAC-Codegen-Token': token },
      body: JSON.stringify({ spec: secondSpec, force: true }),
    })
    assert.equal(concurrentApply.status, 409)

    // 3. Concurrent undo -> 409 Conflict
    const concurrentUndo = await fetch(`${base}/history/${encodeURIComponent(runId)}/undo`, {
      method: 'POST',
      headers: { 'X-RBAC-Codegen-Token': token },
    })
    assert.equal(concurrentUndo.status, 409)

    // 4. Finish verification (with error) -> .finally() releases lock -> undo succeeds
    shouldReject = true
    releaseVerify()
    // Wait for SSE done so verification promise settles
    const sseRes = await fetch(`${base}/runs/${encodeURIComponent(runId)}/events`, {
      headers: { 'X-RBAC-Codegen-Token': token },
    })
    const sseText = await sseRes.text()
    assert.ok(sseText.includes('"type":"done","ok":false'))

    const undoAfter = await fetch(`${base}/history/${encodeURIComponent(runId)}/undo`, {
      method: 'POST',
      headers: { 'X-RBAC-Codegen-Token': token },
    })
    assert.equal(undoAfter.status, 200)
    assert.equal((await undoAfter.json()).reverted, true)

    // 5. skipVerify: true must never hold activeRunId lock
    const skipRes = await fetch(`${base}/apply`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'X-RBAC-Codegen-Token': token },
      body: JSON.stringify({ spec: sampleSpec, force: true, skipVerify: true }),
    })
    assert.equal(skipRes.status, 200)
    const { runId: skipRunId } = await skipRes.json()

    const undoSkip = await fetch(`${base}/history/${encodeURIComponent(skipRunId)}/undo`, {
      method: 'POST',
      headers: { 'X-RBAC-Codegen-Token': token },
    })
    assert.equal(undoSkip.status, 200)
    assert.equal((await undoSkip.json()).reverted, true)
  } finally {
    server.close()
    fs.rmSync(tmpRoot, { recursive: true, force: true })
  }
})
