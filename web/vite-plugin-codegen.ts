import crypto from 'node:crypto'
import path from 'node:path'
import type { Plugin } from 'vite'

const VIRTUAL_ID = 'virtual:rbac-codegen-token'
const RESOLVED_VIRTUAL_ID = '\0' + VIRTUAL_ID

/**
 * 开发态代码生成 Vite 插件：
 * - `serve`：注入启动期随机 CSRF Token，动态挂载 `/__rbac/codegen/*` 本地中间件；
 * - `build`：不加载任何代码生成引擎或写盘逻辑，导出 `CODEGEN_ENABLED = false`。
 */
export function rbacCodegenPlugin(): Plugin {
  const token = crypto.randomBytes(32).toString('hex')
  let isServe = false

  return {
    name: 'rbac-codegen-studio',
    configResolved(config) {
      isServe = config.command === 'serve'
    },
    resolveId(id) {
      if (id === VIRTUAL_ID) return RESOLVED_VIRTUAL_ID
      return null
    },
    load(id) {
      if (id !== RESOLVED_VIRTUAL_ID) return null
      if (!isServe) {
        return 'export const CODEGEN_ENABLED = false;\nexport const CODEGEN_TOKEN = "";\n'
      }
      return `export const CODEGEN_ENABLED = true;\nexport const CODEGEN_TOKEN = ${JSON.stringify(token)};\n`
    },
    async configureServer(server) {
      const repoRoot = path.resolve(import.meta.dirname, '..')
      const modUrl = new URL('../tools/codegen/dev-middleware.mjs', import.meta.url).href
      const { createCodegenMiddleware } = (await import(modUrl)) as {
        createCodegenMiddleware: (opts: { repoRoot: string; token: string }) => (
          req: unknown,
          res: unknown,
          next: () => void
        ) => void
      }
      server.middlewares.use(createCodegenMiddleware({ repoRoot, token }) as never)
    },
  }
}
