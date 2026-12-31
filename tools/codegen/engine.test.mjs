import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import fs from 'node:fs'
import path from 'node:path'
import test from 'node:test'
import { apply, buildZipBuffer, plan, undo } from './engine.mjs'
import { allocatePermissionIds, scanRepoMeta } from './meta.mjs'
import { parseSpecYaml, pluralize, stringifySpecYaml, validateSpec } from './spec.mjs'
import { createTempWorkspace, repoRoot } from './test-helpers.mjs'

const singleSpec = {
  module: 'demo_customer',
  entity: 'DemoCustomer',
  table: 'biz_demo_customer',
  template: 'single',
  titleZh: '示例客户',
  titleEn: 'Demo Customer',
  tenantScoped: true,
  dataScope: true,
  hasStatus: true,
  parentDirId: 0,
  dirKey: 'crm',
  dirTitleZh: '客户中心',
  dirTitleEn: 'CRM',
  icon: 'Building2',
  fields: [
    { name: 'code', type: 'string', length: 64, required: true, unique: true, queryMode: 'eq', labelZh: '客户编码', labelEn: 'Code' },
    { name: 'name', type: 'string', length: 128, required: true, queryMode: 'like', labelZh: '客户名称', labelEn: 'Name' },
    { name: 'level', type: 'dict', dictType: 'sys_common_status', required: true, queryMode: 'eq', labelZh: '等级', labelEn: 'Level' },
    { name: 'creditLimit', type: 'decimal', required: true, labelZh: '授信额度', labelEn: 'Credit Limit' },
    { name: 'vip', type: 'bool', required: true, queryMode: 'eq', labelZh: 'VIP', labelEn: 'VIP' },
    { name: 'note', type: 'text', required: false, listVisible: false, labelZh: '备注', labelEn: 'Note' },
  ],
}

const treeSpec = {
  module: 'demo_category',
  entity: 'DemoCategory',
  table: 'biz_demo_category',
  template: 'tree',
  titleZh: '示例分类',
  titleEn: 'Demo Category',
  tenantScoped: true,
  dataScope: false,
  hasStatus: true,
  parentDirId: 0,
  dirKey: 'catalog',
  dirTitleZh: '资产目录',
  dirTitleEn: 'Catalog',
  icon: 'FolderTree',
  fields: [
    { name: 'name', type: 'string', length: 64, required: true, queryMode: 'like', labelZh: '分类名称', labelEn: 'Name' },
    { name: 'code', type: 'string', length: 64, required: true, unique: true, queryMode: 'eq', labelZh: '分类编码', labelEn: 'Code' },
  ],
}

const richTypedSpec = {
  module: 'demo_order',
  entity: 'DemoOrder',
  table: 'biz_demo_order',
  template: 'single',
  titleZh: '示例"订单" \'A\' \\ B',
  titleEn: 'Demo Order',
  tenantScoped: true,
  dataScope: true,
  hasStatus: true,
  parentDirId: 1000,
  dirKey: 'system',
  icon: 'Building2',
  fields: [
    { name: 'orderNo', type: 'string', length: 64, required: true, unique: true, queryMode: 'eq', labelZh: '订单% "号"', labelEn: 'Order No' },
    { name: 'qty', type: 'int', required: true, defaultValue: '10', queryMode: 'eq', labelZh: '数量', labelEn: 'Quantity' },
    { name: 'customerId', type: 'bigint', required: true, unique: true, queryMode: 'eq', labelZh: '客户ID', labelEn: 'Customer ID' },
    { name: 'parentRef', type: 'ref', required: false, queryMode: 'none', labelZh: '关联引用', labelEn: 'Parent Ref' },
    { name: 'orderDate', type: 'date', required: true, queryMode: 'eq', labelZh: '下单日期', labelEn: 'Order Date' },
    { name: 'paidAt', type: 'datetime', required: false, queryMode: 'eq', labelZh: '支付时间', labelEn: 'Paid At' },
    { name: 'priority', type: 'dict', dictType: 'sys_common_status', required: false, defaultValue: '1', queryMode: 'eq', labelZh: '优先级', labelEn: 'Priority' },
  ],
}

test('scanRepoMeta parses migrations, Go modules, routes, locale keys, and keeps 10000+ nextMenuId', () => {
  const meta = scanRepoMeta(repoRoot)
  assert.ok(meta.icons.includes('Building2'))
  assert.ok(meta.nextBusinessDirId >= 10000)

  // Verify core directories from 000002_seed_data.up.sql (no i18n_key column)
  const sysDir = meta.dirs.find((d) => d.id === 1000)
  assert.equal(sysDir?.path, '/system')
  assert.ok(sysDir.nextMenuId >= 10000, `expected base dir nextMenuId >= 10000, got ${sysDir.nextMenuId}`)
  assert.equal(meta.dirs.find((d) => d.id === 2000)?.path, '/monitor')
  assert.equal(meta.dirs.find((d) => d.id === 3000)?.path, '/tenant')
  assert.equal(meta.dirs.find((d) => d.id === 4000)?.path, '/files')
  assert.ok(meta.existingMenuPaths.includes('/system/users'))
  assert.ok(meta.existingMenuPaths.includes('/system/roles'))
  assert.ok(!meta.existingMenuPaths.includes('Settings'))
  assert.ok(meta.existingPermCodes.includes('system:user:list'))
  assert.ok(meta.existingPermCodes.includes('system:role:list'))

  // New repo metadata collections
  assert.ok(meta.existingGoModules.includes('user'))
  assert.ok(meta.existingGoModules.includes('sysconfig'))
  assert.ok(meta.existingRoutePaths.includes('/profile'))
  assert.ok(meta.existingRoutePaths.includes('/system/users'))
  assert.ok(meta.existingRoutePaths.includes('/devtools/codegen'))
  assert.ok(meta.existingLocaleKeys.includes('common'))
  assert.ok(meta.existingLocaleKeys.includes('users'))
  assert.ok(meta.existingLocaleKeys.includes('menu.system'))
  assert.ok(meta.existingLocaleKeys.includes('perm.system'))
  assert.ok(meta.existingLocaleKeys.includes('perm.files'))
})

test('pluralize preserves multi-word camelCase and PascalCase casing', () => {
  assert.equal(pluralize('DemoCustomer'), 'DemoCustomers')
  assert.equal(pluralize('LoginLog'), 'LoginLogs')
  assert.equal(pluralize('DemoCategory'), 'DemoCategories')
  assert.equal(pluralize('demoCustomer'), 'demoCustomers')
  assert.equal(pluralize('ApiKey'), 'ApiKeys')
  assert.equal(pluralize('OrderBox'), 'OrderBoxes')
  assert.equal(pluralize('UserStatus'), 'UserStatuses')
  assert.equal(pluralize(''), '')
})

test('allocatePermissionIds strictly allocates 10000+ and checks 5 contiguous IDs', () => {
  const baseMeta = {
    nextBusinessDirId: 10000,
    occupiedPermIds: [1000, 1100, 1101, 1102, 1103, 1104],
  }
  // Selecting base parent dir 1000 must still allocate menu/buttons in 10000+
  const underBase = allocatePermissionIds(baseMeta, 1000, 0)
  assert.equal(underBase.createNewDir, false)
  assert.equal(underBase.dirId, 1000)
  assert.equal(underBase.menuId, 10100)
  assert.equal(underBase.deleteId, 10104)

  // New dir allocates dirId=10000 and menuId=10100..10104
  const newDir = allocatePermissionIds(baseMeta, 0, 0)
  assert.equal(newDir.createNewDir, true)
  assert.equal(newDir.dirId, 10000)
  assert.equal(newDir.menuId, 10100)

  // Partial overlap inside 10100..10104 (only button 10102 taken) must skip to 10200
  const partialMeta = {
    nextBusinessDirId: 11000,
    occupiedPermIds: [1000, 10000, 10102],
  }
  const underBiz = allocatePermissionIds(partialMeta, 10000, 0)
  assert.equal(underBiz.menuId, 10200)
  assert.equal(underBiz.deleteId, 10204)

  // Base dir when 11103 is occupied must skip 11100..11104 to 11200..11204
  const fallbackMeta = {
    nextBusinessDirId: 11000,
    occupiedPermIds: [1000, 11103],
  }
  const underBaseFallback = allocatePermissionIds(fallbackMeta, 1000, 0)
  assert.equal(underBaseFallback.menuId, 11200)
  assert.equal(underBaseFallback.deleteId, 11204)
})

test('YAML roundtrip handles escaped strings and validateSpec enforces collisions, reserved words, and unique constraints', () => {
  const meta = scanRepoMeta(repoRoot)
  const specWithSpecials = {
    ...singleSpec,
    titleZh: '示例"客户" \\ 备注',
    titleEn: 'Demo "Customer" \\ Note',
  }
  const yaml = stringifySpecYaml(specWithSpecials)
  const parsed = parseSpecYaml(yaml)
  assert.equal(parsed.titleZh, specWithSpecials.titleZh)
  assert.equal(parsed.titleEn, specWithSpecials.titleEn)
  const check = validateSpec(parsed, meta)
  assert.equal(check.valid, true, JSON.stringify(check.errors))

  // Reject SQL reserved column, existing table, invalid dirKey/apiBase/menuPath/permPrefix, menuId < 10000, invalid dictType
  const bad = validateSpec(
    {
      ...singleSpec,
      table: 'sys_user',
      dirKey: '../bad',
      apiBase: '/bad path;drop',
      menuPath: '/bad//path/',
      permPrefix: 'bad prefix',
      menuId: 1100,
      fields: [
        { name: 'select', type: 'string' },
        { name: 'kind', type: 'dict', dictType: 'BAD-DICT!' },
      ],
    },
    meta
  )
  assert.equal(bad.valid, false)
  const badFields = new Set(bad.errors.map((e) => e.field))
  assert.ok(badFields.has('table'))
  assert.ok(badFields.has('dirKey'))
  assert.ok(badFields.has('apiBase'))
  assert.ok(badFields.has('menuPath'))
  assert.ok(badFields.has('permPrefix'))
  assert.ok(badFields.has('menuId'))
  assert.ok(badFields.has('fields.0.name'))
  assert.ok(badFields.has('fields.1.dictType'))

  // Go package normalization collision (sys_config -> sysconfig), route collision (/profile),
  // locale collision (dashboard), operationId collision (LoginLog -> listLoginLogs),
  // non-existent parentDirId, existing new dir path, reserved words, length/defaultValue, unique on text/optional
  const pkgCollision = validateSpec({ ...singleSpec, module: 'sys_config' }, meta)
  assert.equal(pkgCollision.valid, false)
  assert.ok(pkgCollision.errors.some((e) => e.field === 'module' && e.message.includes('sysconfig')))

  const localeCollision = validateSpec({ ...singleSpec, module: 'dashboard' }, meta)
  assert.equal(localeCollision.valid, false)
  assert.ok(localeCollision.errors.some((e) => e.field === 'module' && e.message.includes('Locale key')))

  const routeCollision = validateSpec({ ...singleSpec, menuPath: '/profile' }, meta)
  assert.equal(routeCollision.valid, false)
  assert.ok(routeCollision.errors.some((e) => e.field === 'menuPath' && e.message.includes('Route')))

  const opCollision = validateSpec({ ...singleSpec, entity: 'LoginLog' }, meta)
  assert.equal(opCollision.valid, false)
  assert.ok(opCollision.errors.some((e) => e.field === 'entity' && e.message.includes('listLoginLogs')))

  const nonListOpCollision = validateSpec({ ...singleSpec, entity: 'User' }, meta)
  assert.equal(nonListOpCollision.valid, false)
  assert.ok(nonListOpCollision.errors.some((e) => e.field === 'entity' && e.message.includes('getUser')))

  const badConstraints = validateSpec(
    {
      ...singleSpec,
      module: 'switch',
      entity: 'Interface',
      parentDirId: 99999,
      menuId: 9999,
      fields: [
        { name: 'constructor', type: 'string', length: 5000, required: false, unique: true },
        { name: 'body', type: 'text', required: true, unique: true },
        { name: 'count', type: 'int', defaultValue: '3.14', required: false, unique: true },
      ],
    },
    meta
  )
  assert.equal(badConstraints.valid, false)
  const cf = new Set(badConstraints.errors.map((e) => e.field))
  assert.ok(cf.has('module'))
  assert.ok(cf.has('entity'))
  assert.ok(cf.has('parentDirId'))
  assert.ok(cf.has('menuId'))
  assert.ok(cf.has('fields.0.name'))
  assert.ok(cf.has('fields.0.length'))
  assert.ok(cf.has('fields.0.unique'))
  assert.ok(cf.has('fields.1.unique'))
  assert.ok(cf.has('fields.2.defaultValue'))
  assert.ok(cf.has('fields.2.unique'))

  // New dir path collision (parentDirId: 0 with dirKey: 'system' -> /system already exists)
  const dirPathCollision = validateSpec({ ...singleSpec, parentDirId: 0, dirKey: 'system' }, meta)
  assert.equal(dirPathCollision.valid, false)
  assert.ok(dirPathCollision.errors.some((e) => e.field === 'dirKey'))
})

test('templates emit valid tree TreeOption, dict controls, eq filters, httpx handlers, scoped parent checks, and omit unused imports', () => {
  const tmpRoot = createTempWorkspace({ prefix: 'rbac-codegen-eng-' })
  try {
    // 1. Single-table with dict + eq + required bool/decimal + unique string
    const singlePlan = plan(tmpRoot, singleSpec)
    assert.equal(singlePlan.valid, true, JSON.stringify(singlePlan.errors))
    assert.equal(singlePlan.spec.apiBase, '/crm/demo-customers')
    assert.equal(singlePlan.spec.menuPath, '/crm/demo-customers')
    assert.equal(singlePlan.summary.endpoints[0].operationId, 'listDemoCustomers')

    const goSingle = singlePlan.files.find((f) => f.path.endsWith('demo_customer.go') || f.path.endsWith('democustomer.go'))
    assert.ok(goSingle)
    // bool/decimal must NOT get binding:"required"
    assert.ok(!goSingle.content.includes('Vip bool `json:"vip" binding:"required"`'))
    assert.ok(!goSingle.content.includes('CreditLimit float64 `json:"creditLimit" binding:"required"`'))
    // unique string check trims whitespace
    assert.ok(goSingle.content.includes('Where("code = ?", strings.TrimSpace(req.Code))'))
    // queryMode: eq emits exact equality rather than LIKE
    assert.ok(goSingle.content.includes('query.Eq("biz_demo_customer.code", strings.TrimSpace(q.Code))'))
    assert.ok(goSingle.content.includes('query.Eq("biz_demo_customer.level", strings.TrimSpace(q.Level))'))
    assert.ok(goSingle.content.includes('if q.Vip != nil'))
    assert.ok(!goSingle.content.includes('query.Like(q.Keyword, "biz_demo_customer.code"'))
    // Handler.Get uses httpx.Data and resp import is removed
    assert.ok(goSingle.content.includes('httpx.Data(c, out, err)'))
    assert.ok(!goSingle.content.includes('"rbac/server/internal/pkg/resp"'))

    const webDialog = singlePlan.files.find((f) => f.path.endsWith('-form-dialog.tsx'))
    const webPage = singlePlan.files.find((f) => f.path.endsWith('/index.tsx'))
    assert.ok(webDialog.content.includes("useDict('sys_common_status')"))
    assert.ok(webDialog.content.includes('translateDict'))
    assert.ok(webDialog.content.includes('<SelectField'))
    assert.ok(webPage.content.includes('export function DemoCustomersPage()'))
    assert.ok(webPage.content.includes("<DictBadge type='sys_common_status'"))
    assert.ok(webPage.content.includes('levelFilter'))
    assert.ok(webPage.content.includes('vipFilter'))
    assert.ok(webPage.content.includes('loading={list.isFetching}'))
    assert.ok(!webPage.content.includes('list.isLoading'))

    // 2. Tree template uses TreeOption { id, label }, httpx.Query/httpx.Data, scoped parent lookup, and aligned queryKey
    const treePlan = plan(tmpRoot, treeSpec)
    assert.equal(treePlan.valid, true, JSON.stringify(treePlan.errors))
    const goTree = treePlan.files.find((f) => f.path.endsWith('democategory.go'))
    assert.ok(goTree)
    assert.ok(!goTree.content.includes('"rbac/server/internal/pkg/resp"'))
    assert.ok(goTree.content.includes('httpx.Query[ListQuery](c)'))
    assert.ok(goTree.content.includes('httpx.Data(c, items, err)'))
    assert.ok(goTree.content.includes('httpx.Data(c, out, err)'))
    assert.ok(!goTree.content.includes('db.From(ctx).Select("id", "ancestors")'))
    assert.ok(goTree.content.includes('scoped(ctx).Select("biz_demo_category.id", "biz_demo_category.ancestors")'))

    const treeDialog = treePlan.files.find((f) => f.path.endsWith('-form-dialog.tsx'))
    assert.ok(treeDialog.content.includes('id: x.id,'))
    assert.ok(!treeDialog.content.includes('value: x.id,'))
    assert.ok(treeDialog.content.includes("parentId: item?.parentId || '0',"))
    assert.ok(treeDialog.content.includes("queryKey: ['demo_category', 'tree-options']"))
    const treePage = treePlan.files.find((f) => f.path.endsWith('/index.tsx'))
    assert.ok(treePage.content.includes('const { data = [], isFetching } = useQuery('))
    assert.ok(treePage.content.includes('loading={isFetching}'))
    assert.ok(!treePage.content.includes('isLoading'))

    // 3. Tree + !hasStatus + non-string/non-query fields omits unused query import in Go (minimalTree stays valid)
    const minimalTree = {
      ...treeSpec,
      module: 'demo_node',
      entity: 'DemoNode',
      table: 'biz_demo_node',
      hasStatus: false,
      fields: [
        { name: 'name', type: 'text', required: true, queryMode: 'none', labelZh: '名称', labelEn: 'Name' },
        { name: 'weight', type: 'int', required: false, queryMode: 'none', labelZh: '权重', labelEn: 'Weight' },
      ],
    }
    const minPlan = plan(tmpRoot, minimalTree)
    assert.equal(minPlan.valid, true, JSON.stringify(minPlan.errors))
    const goMin = minPlan.files.find((f) => f.path.endsWith('demonode.go'))
    assert.ok(goMin)
    assert.ok(!goMin.content.includes('"rbac/server/internal/pkg/query"'))
    assert.ok(!goMin.content.includes('"rbac/server/internal/pkg/resp"'))
  } finally {
    fs.rmSync(tmpRoot, { recursive: true, force: true })
  }
})

test('templates escape special chars and properly generate bigint/ref/date/datetime/int artifacts', () => {
  const tmpRoot = createTempWorkspace({ prefix: 'rbac-codegen-rich-' })
  try {
    const res = plan(tmpRoot, richTypedSpec)
    assert.equal(res.valid, true, JSON.stringify(res.errors))

    // Permission IDs must be 10000+ even though parentDirId is base dir 1000
    assert.equal(res.summary.permIds.dirId, 1000)
    assert.ok(res.summary.permIds.menuId >= 10000)

    const openapi = res.files.find((f) => f.path === 'contracts/openapi.yaml')
    assert.ok(openapi.content.includes(`description: ${JSON.stringify(richTypedSpec.titleZh)}`))

    const pgUp = res.files.find((f) => f.path.startsWith('db/migrations/postgres/') && f.path.endsWith('.up.sql'))
    const myUp = res.files.find((f) => f.path.startsWith('db/migrations/mysql/') && f.path.endsWith('.up.sql'))
    assert.ok(pgUp.content.includes(`'示例"订单" ''A'' \\ B'`))
    assert.ok(myUp.content.includes(`'示例"订单" ''A'' \\\\ B'`))
    assert.ok(pgUp.content.includes('qty INT NOT NULL DEFAULT 10'))

    const goMod = res.files.find((f) => f.path.endsWith('demoorder.go'))
    assert.ok(goMod.content.includes('errs.NotFound("示例\\"订单\\" \'A\' \\\\ B")'))
    assert.ok(goMod.content.includes('errs.Conflict("订单%% \\"号\\" %v 已存在"'))
    assert.ok(goMod.content.includes('func parseQueryTime(field, raw string)'))
    assert.ok(goMod.content.includes('parseQueryTime("orderDate", raw)'))
    assert.ok(goMod.content.includes('parseQueryTime("paidAt", raw)'))

    const goTest = res.files.find((f) => f.path.endsWith('demoorder_gen_test.go'))
    assert.ok(goTest.content.includes('"customerId": "1"'))
    assert.ok(goTest.content.includes('"parentRef": "0"'))
    assert.ok(goTest.content.includes('"orderDate": "2026-01-02T00:00:00Z"'))
    assert.ok(goTest.content.includes('"paidAt": nil'))

    const formDialog = res.files.find((f) => f.path.endsWith('-form-dialog.tsx'))
    assert.ok(formDialog.content.includes('qty: z.number().int(),'))
    assert.ok(formDialog.content.includes('customerId: z.string().trim().min(1,'))
    assert.ok(formDialog.content.includes('/^\\d+$/'))
    assert.ok(formDialog.content.includes("parentRef: z.string().trim().refine((val) => val === '' || /^\\d+$/.test(val)"))
    assert.ok(formDialog.content.includes("import { toDateInputValue } from '@/lib/format'"))
    assert.ok(formDialog.content.includes("orderDate: toDateInputValue(item?.orderDate, 'UTC')"))
    assert.ok(formDialog.content.includes("priority: item ? (item.priority || '__none__') : '1',"))
    assert.ok(formDialog.content.includes('T00:00:00Z'))
    assert.ok(formDialog.content.includes("type='date' required"))
    assert.ok(formDialog.content.includes("type='datetime-local'"))
    assert.ok(formDialog.content.includes('toDateTimeLocalValue'))
    assert.ok(formDialog.content.includes('.toISOString()'))
    assert.ok(formDialog.content.includes("orderDate: z.string().min(1, t('validation.requiredName'))"))

    const page = res.files.find((f) => f.path.endsWith('/index.tsx'))
    assert.ok(page.content.includes("import { formatDate, formatDateTime } from '@/lib/format'"))
    assert.ok(page.content.includes("formatDate(r.orderDate, 'UTC')"))
    assert.ok(page.content.includes('formatDateTime(r.paidAt)'))
    assert.ok(page.content.includes('loading={list.isFetching}'))
    assert.ok(!page.content.includes('list.isLoading'))
    assert.ok(page.content.includes('StatusFilterSelect'))
    assert.ok(page.content.includes('<StatusFilterSelect value={status} onChange={setStatus} />'))

    // String defaultValue exceeding column length must be rejected
    const badDefaultRes = plan(tmpRoot, {
      ...singleSpec,
      fields: [
        { name: 'code', labelZh: '编码', labelEn: 'Code', type: 'string', length: 4, required: true, defaultValue: 'TOOLONG' },
      ],
    })
    assert.equal(badDefaultRes.valid, false)
    assert.ok(badDefaultRes.errors.some((e) => e.field === 'fields.0.defaultValue' && e.message.includes('exceeds column length')))
  } finally {
    fs.rmSync(tmpRoot, { recursive: true, force: true })
  }
})

test('plan rejects when any target newFile already exists on disk instead of silently overwriting', () => {
  const tmpRoot = createTempWorkspace({ prefix: 'rbac-codegen-exists-' })
  try {
    const existingSpecFile = path.join(tmpRoot, 'codegen', 'specs', 'demo_customer.yaml')
    fs.mkdirSync(path.dirname(existingSpecFile), { recursive: true })
    fs.writeFileSync(existingSpecFile, '# sentinel content\n', 'utf8')

    const res = plan(tmpRoot, singleSpec)
    assert.equal(res.valid, false)
    assert.ok(res.errors.some((e) => e.field === 'files' && e.message.includes('codegen/specs/demo_customer.yaml')))

    assert.throws(() => apply(tmpRoot, singleSpec, { force: true }), /Spec validation failed/)
    assert.equal(fs.readFileSync(existingSpecFile, 'utf8'), '# sentinel content\n')
  } finally {
    fs.rmSync(tmpRoot, { recursive: true, force: true })
  }
})

test('apply and hash-verified undo cleanly restore generated files and derived snapshots', () => {
  const tmpRoot = createTempWorkspace({ prefix: 'rbac-codegen-undo-' })
  try {
    const dry = plan(tmpRoot, singleSpec)
    assert.equal(dry.valid, true, JSON.stringify(dry.errors))
    assert.ok(dry.files.length >= 16)
    const zip = buildZipBuffer(dry.files)
    assert.equal(zip.readUInt32LE(0), 0x04034b50)

    const schemaBefore = fs.readFileSync(path.join(tmpRoot, 'web/src/api/schema.d.ts'), 'utf8')
    const routeTreeBefore = fs.readFileSync(path.join(tmpRoot, 'web/src/routeTree.gen.ts'), 'utf8')

    const { runId } = apply(tmpRoot, singleSpec, { force: true })
    // Simulate pnpm gen:api and pnpm gen:routes modifying derived artifacts
    fs.appendFileSync(path.join(tmpRoot, 'web/src/api/schema.d.ts'), '\n// gen-api-change\n')
    fs.appendFileSync(path.join(tmpRoot, 'web/src/routeTree.gen.ts'), '\n// gen-routes-change\n')

    const rev = undo(tmpRoot, runId)
    assert.equal(rev.reverted, true, JSON.stringify(rev.conflicts))
    assert.equal(fs.readFileSync(path.join(tmpRoot, 'web/src/api/schema.d.ts'), 'utf8'), schemaBefore)
    assert.equal(fs.readFileSync(path.join(tmpRoot, 'web/src/routeTree.gen.ts'), 'utf8'), routeTreeBefore)
  } finally {
    fs.rmSync(tmpRoot, { recursive: true, force: true })
  }
})

test(
  'single, tree & richTyped apply pass Go vet and contract tests in isolated workspace (opt-in via RBAC_CODEGEN_GO_TEST=1)',
  { skip: process.env.RBAC_CODEGEN_GO_TEST !== '1' },
  () => {
    for (const sp of [singleSpec, treeSpec, richTypedSpec]) {
      const tmpRoot = createTempWorkspace({ prefix: 'rbac-codegen-go-', includeGoBackend: true })
      try {
        const { runId } = apply(tmpRoot, sp, { force: true })
        execFileSync('go', ['vet', './...'], { cwd: path.join(tmpRoot, 'backends', 'go'), stdio: 'pipe' })
        execFileSync('go', ['test', '-count=1', './internal/infra/db', './internal/router'], {
          cwd: path.join(tmpRoot, 'backends', 'go'),
          stdio: 'pipe',
        })
        const rev = undo(tmpRoot, runId)
        assert.equal(rev.reverted, true, JSON.stringify(rev.conflicts))
      } finally {
        fs.rmSync(tmpRoot, { recursive: true, force: true })
      }
    }
  }
)
