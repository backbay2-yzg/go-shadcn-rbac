import { CODEGEN_ENABLED, CODEGEN_TOKEN } from 'virtual:rbac-codegen-token'
import { ApiError } from '@/api/client'
import { triggerBlobDownload } from '@/lib/download'

export { CODEGEN_ENABLED }

export interface CodegenFieldSpec {
  name: string
  column?: string
  type:
    | 'string'
    | 'text'
    | 'int'
    | 'bigint'
    | 'decimal'
    | 'bool'
    | 'date'
    | 'datetime'
    | 'dict'
    | 'ref'
  length?: number
  required?: boolean
  unique?: boolean
  queryMode?: 'none' | 'eq' | 'like'
  listVisible?: boolean
  labelZh: string
  labelEn: string
  dictType?: string
  defaultValue?: string
}

export interface CodegenSpec {
  module: string
  entity: string
  table: string
  template: 'single' | 'tree'
  titleZh: string
  titleEn: string
  tenantScoped: boolean
  dataScope: boolean
  hasStatus: boolean
  platformOnly: boolean
  feature: string
  parentDirId: number
  dirKey: string
  dirTitleZh: string
  dirTitleEn: string
  icon: string
  apiBase?: string
  menuPath?: string
  permPrefix?: string
  fields: CodegenFieldSpec[]
}

export interface CodegenMeta {
  nextMigrationNumber: string
  nextBusinessDirId: number
  dirs: { id: number; title: string; path: string; nextMenuId: number }[]
  dictTypes: { code: string; name: string }[]
  icons: string[]
  existingTables: string[]
  existingPermCodes: string[]
  existingMenuPaths: string[]
  existingApiPaths: string[]
  gitDirtyFiles: string[]
}

export interface ValidationErrorItem {
  field: string
  message: string
}

interface PlannedFile {
  path: string
  layer: string
  action: 'add' | 'modify'
  content: string
  before: string
  diff: string
}

interface PlanSummary {
  migrationNumber: string
  migrationName: string
  addedCount: number
  modifiedCount: number
  dirtyTargets: string[]
  endpoints: {
    method: string
    path: string
    operationId: string
    permission: string
    feature: string
  }[]
  permissions: {
    id: number
    type: string
    code: string
    title: string
    path: string
  }[]
}

export interface PlanResponse {
  valid: boolean
  errors: ValidationErrorItem[]
  spec: CodegenSpec
  files: PlannedFile[]
  summary: PlanSummary | null
}

export interface ApplyResponse {
  runId: string
  summary: PlanSummary
  files: { path: string; layer: string; action: 'add' | 'modify' }[]
}

export interface VerifyStepEvent {
  id: string
  label: string
  status: 'running' | 'passed' | 'failed' | 'skipped'
  durationMs: number
  output: string
}

export interface HistoryItem {
  runId: string
  module: string
  entity: string
  titleZh: string
  titleEn: string
  template: 'single' | 'tree'
  createdAt: string
  status: 'applied' | 'reverted'
  addedCount: number
  modifiedCount: number
  spec: CodegenSpec
}

export interface UndoResult {
  runId: string
  reverted: boolean
  alreadyReverted?: boolean
  conflicts: { path: string; reason: string }[]
}

async function req<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(`/__rbac/codegen${path}`, {
    ...init,
    headers: {
      'Content-Type': 'application/json',
      'X-RBAC-Codegen-Token': CODEGEN_TOKEN,
      ...(init?.headers ?? {}),
    },
  })
  const data = (await res.json().catch(() => ({}))) as T & { error?: string }
  if (!res.ok) {
    throw new ApiError(
      data.error || `HTTP ${res.status}`,
      res.status * 100,
      res.status
    )
  }
  return data
}

export const codegenClient = {
  getMeta: () => req<CodegenMeta>('/meta'),
  validate: (spec: CodegenSpec) =>
    req<{ valid: boolean; errors: ValidationErrorItem[]; spec: CodegenSpec }>(
      '/validate',
      {
        method: 'POST',
        body: JSON.stringify(spec),
      }
    ),
  preview: (spec: CodegenSpec) =>
    req<PlanResponse>('/preview', {
      method: 'POST',
      body: JSON.stringify(spec),
    }),
  apply: (spec: CodegenSpec, force: boolean) =>
    req<ApplyResponse>('/apply', {
      method: 'POST',
      body: JSON.stringify({ spec, force }),
    }),
  listHistory: () => req<{ items: HistoryItem[] }>('/history'),
  undo: (runId: string) =>
    req<UndoResult>(`/history/${encodeURIComponent(runId)}/undo`, {
      method: 'POST',
    }),
  async downloadZip(spec: CodegenSpec): Promise<void> {
    const res = await fetch('/__rbac/codegen/download', {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        'X-RBAC-Codegen-Token': CODEGEN_TOKEN,
      },
      body: JSON.stringify(spec),
    })
    if (!res.ok) {
      const err = (await res.json().catch(() => ({}))) as { error?: string }
      throw new ApiError(
        err.error || `HTTP ${res.status}`,
        res.status * 100,
        res.status
      )
    }
    const blob = await res.blob()
    triggerBlobDownload(blob, `${spec.module || 'module'}-codegen.zip`)
  },
  subscribeRun(
    runId: string,
    onStep: (step: VerifyStepEvent) => void,
    onDone: (ok: boolean) => void
  ): () => void {
    const controller = new AbortController()
    let finished = false
    const finish = (ok: boolean) => {
      if (finished) return
      finished = true
      onDone(ok)
    }

    const run = async () => {
      try {
        const res = await fetch(
          `/__rbac/codegen/runs/${encodeURIComponent(runId)}/events`,
          {
            headers: {
              'X-RBAC-Codegen-Token': CODEGEN_TOKEN,
              Accept: 'text/event-stream',
            },
            signal: controller.signal,
          }
        )
        if (!res.ok || !res.body) {
          finish(false)
          return
        }
        const reader = res.body.getReader()
        const decoder = new TextDecoder()
        let buf = ''
        while (!finished) {
          const { done, value } = await reader.read()
          if (done) break
          buf = (buf + decoder.decode(value, { stream: true })).replace(
            /\r\n/g,
            '\n'
          )
          const parts = buf.split('\n\n')
          buf = parts.pop() ?? ''
          for (const frame of parts) {
            const dataLines = frame
              .split('\n')
              .filter((l) => l.startsWith('data:'))
              .map((l) => l.slice(5).trimStart())
            if (dataLines.length === 0) continue
            try {
              const parsed = JSON.parse(dataLines.join('\n')) as
                | { type: 'step'; step: VerifyStepEvent }
                | { type: 'done'; ok: boolean }
              if (parsed.type === 'step') {
                onStep(parsed.step)
              } else if (parsed.type === 'done') {
                finish(parsed.ok)
                return
              }
            } catch {
              // ignore malformed chunk
            }
          }
        }
        if (!finished && !controller.signal.aborted) {
          finish(false)
        }
      } catch {
        if (!controller.signal.aborted) {
          finish(false)
        }
      }
    }

    void run()
    return () => {
      finished = true
      controller.abort()
    }
  },
}
