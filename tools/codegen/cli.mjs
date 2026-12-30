#!/usr/bin/env node
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { apply, listHistory, plan, runVerification, undo } from './engine.mjs'
import { scanRepoMeta } from './meta.mjs'
import { parseSpecYaml, validateSpec } from './spec.mjs'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const repoRoot = path.resolve(__dirname, '..', '..')

function loadSpecArg(specPath) {
  if (!specPath) {
    console.error('Usage: node tools/codegen/cli.mjs <meta|validate|plan|apply|history|undo> [arg]')
    process.exit(2)
  }
  const raw = fs.readFileSync(path.resolve(specPath), 'utf8')
  return specPath.endsWith('.json') ? JSON.parse(raw) : parseSpecYaml(raw)
}

async function main() {
  const [cmd, arg, ...rest] = process.argv.slice(2)
  switch (cmd) {
    case 'meta': {
      console.log(JSON.stringify(scanRepoMeta(repoRoot), null, 2))
      return
    }
    case 'validate': {
      const spec = loadSpecArg(arg)
      const res = validateSpec(spec, scanRepoMeta(repoRoot))
      console.log(JSON.stringify(res, null, 2))
      if (!res.valid) process.exit(1)
      return
    }
    case 'plan': {
      const spec = loadSpecArg(arg)
      const res = plan(repoRoot, spec)
      if (!res.valid) {
        console.error(JSON.stringify(res.errors, null, 2))
        process.exit(1)
      }
      console.log(
        JSON.stringify(
          {
            summary: res.summary,
            files: res.files.map((f) => ({ path: f.path, action: f.action, layer: f.layer })),
          },
          null,
          2
        )
      )
      return
    }
    case 'apply': {
      const spec = loadSpecArg(arg)
      const force = rest.includes('--force')
      const verify = rest.includes('--verify')
      const out = apply(repoRoot, spec, { force })
      console.log(`[OK] Applied runId=${out.runId} (added=${out.plan.summary.addedCount}, modified=${out.plan.summary.modifiedCount})`)
      if (verify) {
        const v = await runVerification(repoRoot, (ev) => {
          const s = ev.step
          if (s.status !== 'running') {
            console.log(`  [${s.status.toUpperCase()}] ${s.label} (${s.durationMs}ms)`)
            if (s.status === 'failed' && s.output) console.error(s.output)
          }
        })
        if (!v.ok) process.exit(1)
      }
      return
    }
    case 'history': {
      console.log(JSON.stringify(listHistory(repoRoot), null, 2))
      return
    }
    case 'undo': {
      if (!arg) {
        console.error('Usage: node tools/codegen/cli.mjs undo <runId>')
        process.exit(2)
      }
      const res = undo(repoRoot, arg)
      console.log(JSON.stringify(res, null, 2))
      if (!res.reverted) process.exit(1)
      return
    }
    default:
      console.error('Usage: node tools/codegen/cli.mjs <meta|validate|plan|apply|history|undo> [arg]')
      process.exit(2)
  }
}

main().catch((err) => {
  console.error(err.message || err)
  process.exit(1)
})
