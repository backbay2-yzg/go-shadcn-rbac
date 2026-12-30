import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
export const repoRoot = path.resolve(__dirname, '..', '..')

export function copyDirSync(src, dst) {
  fs.mkdirSync(dst, { recursive: true })
  for (const ent of fs.readdirSync(src, { withFileTypes: true })) {
    const s = path.join(src, ent.name)
    const d = path.join(dst, ent.name)
    if (ent.isDirectory()) copyDirSync(s, d)
    else fs.copyFileSync(s, d)
  }
}

/**
 * 构建隔离的临时仓库副本（默认仅拷贝 codegen 读写涉及的契约、迁移与锚点文件），
 * 避免测试运行期间修改真实工作区。
 */
export function createTempWorkspace({
  prefix = 'rbac-codegen-test-',
  includeGoBackend = false,
  includeRoutes = false,
} = {}) {
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), prefix))
  const relFiles = [
    'contracts/openapi.yaml',
    'backends/go/internal/model/models.go',
    'backends/go/internal/router/router.go',
    'web/src/api/types.ts',
    'web/src/api/index.ts',
    'web/src/api/schema.d.ts',
    'web/src/routeTree.gen.ts',
    'web/src/lib/icons.ts',
    'web/src/i18n/locales/zh-CN.ts',
    'web/src/i18n/locales/en-US.ts',
  ]
  if (includeGoBackend) {
    copyDirSync(path.join(repoRoot, 'backends', 'go'), path.join(tmp, 'backends', 'go'))
  }
  if (includeRoutes) {
    copyDirSync(
      path.join(repoRoot, 'web', 'src', 'routes', '_authenticated'),
      path.join(tmp, 'web', 'src', 'routes', '_authenticated')
    )
  }
  for (const rel of relFiles) {
    const src = path.join(repoRoot, rel)
    const dst = path.join(tmp, rel)
    if (fs.existsSync(src)) {
      fs.mkdirSync(path.dirname(dst), { recursive: true })
      fs.copyFileSync(src, dst)
    }
  }
  copyDirSync(path.join(repoRoot, 'db', 'migrations'), path.join(tmp, 'db', 'migrations'))
  return tmp
}
