import { pluralize, stringifySpecYaml, toCamel, toKebab, toPascal } from './spec.mjs'

/**
 * 根据规范化的 spec + 已分配迁移号/权限 ID，渲染所有全栈生成产物。
 * 返回：
 * - newFiles: [{ path, layer, content }]
 * - injections: [{ path, layer, replacements: [{ marker, snippet }] }]
 * - summary: { migrationNumber, permIds, endpoints, permissions }
 */
export function renderArtifacts(spec, meta, permIds) {
  const entity = spec.entity
  const entityPlural = toPascal(pluralize(toCamel(entity)))
  const pkg = spec.module.replace(/[^a-z0-9]/g, '')
  const slug = toKebab(spec.module)
  const dirSlug = toKebab(spec.dirKey)
  const migNum = meta.nextMigrationNumber
  const migName = `${migNum}_add_${spec.module}`
  const isTree = spec.template === 'tree'
  const apiBase = spec.apiBase
  const permList = `${spec.permPrefix}:list`
  const permQuery = `${spec.permPrefix}:query`
  const permCreate = `${spec.permPrefix}:create`
  const permUpdate = `${spec.permPrefix}:update`
  const permDelete = `${spec.permPrefix}:delete`

  const opList = `list${entityPlural}`
  const opGet = `get${entity}`
  const opCreate = `create${entity}`
  const opUpdate = `update${entity}`
  const opDelete = `delete${entity}`

  const endpoints = [
    { method: 'GET', path: apiBase, operationId: opList, permission: permList, feature: spec.feature },
    { method: 'POST', path: apiBase, operationId: opCreate, permission: permCreate, feature: spec.feature },
    { method: 'GET', path: `${apiBase}/{id}`, operationId: opGet, permission: permQuery, feature: spec.feature },
    { method: 'PUT', path: `${apiBase}/{id}`, operationId: opUpdate, permission: permUpdate, feature: spec.feature },
    { method: 'DELETE', path: `${apiBase}/{id}`, operationId: opDelete, permission: permDelete, feature: spec.feature },
  ]

  const permissions = [
    ...(permIds.createNewDir
      ? [{ id: permIds.dirId, type: 'dir', code: '', title: spec.dirTitleZh, path: `/${dirSlug}` }]
      : []),
    { id: permIds.menuId, type: 'menu', code: permList, title: spec.titleZh, path: spec.menuPath },
    { id: permIds.queryId, type: 'button', code: permQuery, title: `${spec.titleZh}详情`, path: '' },
    { id: permIds.createId, type: 'button', code: permCreate, title: `新增${spec.titleZh}`, path: '' },
    { id: permIds.updateId, type: 'button', code: permUpdate, title: `修改${spec.titleZh}`, path: '' },
    { id: permIds.deleteId, type: 'button', code: permDelete, title: `删除${spec.titleZh}`, path: '' },
  ]

  // ---------------- 1. OpenAPI fragments ----------------
  const eqFields = spec.fields.filter((f) => f.queryMode === 'eq')
  const featureLine = spec.feature ? `\n      x-feature: ${spec.feature}` : ''
  const tagSnippet = `  - { name: ${pkg}, description: ${yamlStr(spec.titleZh)} }\n`
  const listDataSchema = isTree
    ? `                      data: { type: array, items: { $ref: '#/components/schemas/${entity}' } }`
    : `                      data: { $ref: '#/components/schemas/${entity}Page' }`
  const eqParamLines = eqFields
    .map((f) => `        - { name: ${f.name}, in: query, schema: ${openApiQueryType(f)} }`)
    .join('\n')
  const listParams = [
    ...(isTree ? [] : [`        - $ref: '#/components/parameters/Page'`, `        - $ref: '#/components/parameters/PageSize'`]),
    `        - $ref: '#/components/parameters/Keyword'`,
    ...(spec.hasStatus ? [`        - $ref: '#/components/parameters/Status'`] : []),
    ...(eqParamLines ? [eqParamLines] : []),
  ].join('\n')

  const pathsSnippet = `  # ======================= ${pkg} (generated) =======================
  ${apiBase}:
    get:
      tags: [${pkg}]
      operationId: ${opList}
      summary: ${yamlStr(`${spec.titleZh}${isTree ? '树形列表' : '分页列表'}`)}
      x-permission: ${permList}${featureLine}
      parameters:
${listParams}
      responses:
        '200':
          description: OK
          content:
            application/json:
              schema:
                allOf:
                  - $ref: '#/components/schemas/Envelope'
                  - properties:
${listDataSchema}
    post:
      tags: [${pkg}]
      operationId: ${opCreate}
      summary: ${yamlStr(`新增${spec.titleZh}`)}
      x-permission: ${permCreate}${featureLine}
      requestBody:
        required: true
        content:
          application/json:
            schema: { $ref: '#/components/schemas/${entity}Save' }
      responses:
        '200': { $ref: '#/components/responses/Created' }

  ${apiBase}/{id}:
    parameters: [{ $ref: '#/components/parameters/IdPath' }]
    get:
      tags: [${pkg}]
      operationId: ${opGet}
      summary: ${yamlStr(`${spec.titleZh}详情`)}
      x-permission: ${permQuery}${featureLine}
      responses:
        '200':
          description: OK
          content:
            application/json:
              schema:
                allOf:
                  - $ref: '#/components/schemas/Envelope'
                  - properties: { data: { $ref: '#/components/schemas/${entity}' } }
    put:
      tags: [${pkg}]
      operationId: ${opUpdate}
      summary: ${yamlStr(`修改${spec.titleZh}`)}
      x-permission: ${permUpdate}${featureLine}
      requestBody:
        required: true
        content:
          application/json:
            schema: { $ref: '#/components/schemas/${entity}Save' }
      responses:
        '200': { $ref: '#/components/responses/Ok' }
    delete:
      tags: [${pkg}]
      operationId: ${opDelete}
      summary: ${yamlStr(`删除${spec.titleZh}`)}
      x-permission: ${permDelete}${featureLine}
      responses:
        '200': { $ref: '#/components/responses/Ok' }

`

  const dtoReqFields = ['id', ...(isTree ? ['parentId', 'sort'] : []), ...spec.fields.map((f) => f.name), ...(spec.hasStatus ? ['status'] : []), 'createdAt', 'updatedAt']
  const saveReqFields = [...(isTree ? ['parentId'] : []), ...spec.fields.filter((f) => f.required).map((f) => f.name), ...(spec.hasStatus ? ['status'] : [])]

  const fieldPropLines = spec.fields.map((f) => `        ${f.name}: ${openApiType(f)}`).join('\n')
  const savePropLines = spec.fields.map((f) => `        ${f.name}: ${openApiSaveType(f)}`).join('\n')

  const schemasSnippet = `
    # ---------- ${pkg} (generated) ----------
    ${entity}:
      type: object
      required: [${dtoReqFields.join(', ')}]
      properties:
        id: { $ref: '#/components/schemas/ID' }${isTree ? `\n        parentId: { $ref: '#/components/schemas/ID' }\n        sort: { type: integer }` : ''}
${fieldPropLines}${spec.hasStatus ? `\n        status: { $ref: '#/components/schemas/Status' }` : ''}
        createdAt: { type: string, format: date-time }
        updatedAt: { type: string, format: date-time }${isTree ? `\n        children: { type: array, items: { $ref: '#/components/schemas/${entity}' } }` : ''}${!isTree ? `
    ${entity}Page:
      allOf:
        - $ref: '#/components/schemas/PageMeta'
        - type: object
          required: [items]
          properties:
            items: { type: array, items: { $ref: '#/components/schemas/${entity}' } }` : ''}
    ${entity}Save:
      type: object${saveReqFields.length ? `\n      required: [${saveReqFields.join(', ')}]` : ''}
      properties:${isTree ? `\n        parentId: { $ref: '#/components/schemas/ID' }\n        sort: { type: integer }` : ''}
${savePropLines}${spec.hasStatus ? `\n        status: { $ref: '#/components/schemas/Status' }` : ''}
`

  // ---------------- 2. Paired PG & MySQL migrations ----------------
  const pgUp = renderMigrationUp(spec, migNum, permIds, 'postgres')
  const pgDown = renderMigrationDown(spec, migNum, permIds, 'postgres')
  const myUp = renderMigrationUp(spec, migNum, permIds, 'mysql')
  const myDown = renderMigrationDown(spec, migNum, permIds, 'mysql')

  // ---------------- 3. Go Model, Module, Router, Integration Test ----------------
  const goModelSnippet = renderGoModel(spec)
  const goModuleCode = renderGoModule(spec, pkg, entity)
  const goImportSnippet = `\t"rbac/server/internal/module/${pkg}"\n`
  const goHandlerVar = `h${entity}`
  const goHandlerSnippet = `\t${goHandlerVar} := ${pkg}.NewHandler(a)\n`
  const featureArg = spec.feature ? `, Feature: "${spec.feature}"` : ''
  const goRoutesSnippet = `
		// ${pkg} (generated)
		{Method: GET, Path: "${apiBase}", OperationID: "${opList}", Perm: "${permList}"${featureArg}, Handler: ${goHandlerVar}.List},
		{Method: POST, Path: "${apiBase}", OperationID: "${opCreate}", Perm: "${permCreate}"${featureArg}, Handler: ${goHandlerVar}.Create},
		{Method: GET, Path: "${apiBase}/:id", OperationID: "${opGet}", Perm: "${permQuery}"${featureArg}, Handler: ${goHandlerVar}.Get},
		{Method: PUT, Path: "${apiBase}/:id", OperationID: "${opUpdate}", Perm: "${permUpdate}"${featureArg}, Handler: ${goHandlerVar}.Update},
		{Method: DELETE, Path: "${apiBase}/:id", OperationID: "${opDelete}", Perm: "${permDelete}"${featureArg}, Handler: ${goHandlerVar}.Delete},
`
  const goTestCode = renderGoIntegrationTest(spec, entity)

  // ---------------- 4. Web Types, API Client, Pages, Route, Locales ----------------
  const webTypesSnippet = `\nexport type ${entity} = S['${entity}']\nexport type ${entity}Save = S['${entity}Save']\n`
  const webApiImportSnippet = `  ${entity},\n  ${entity}Save,\n`
  const apiVar = `${toCamel(entity)}Api`
  const eqQueryTsLines = eqFields
    .map((f) => {
      const tsType =
        f.type === 'int' || f.type === 'decimal'
          ? 'number'
          : f.type === 'bool'
            ? 'boolean'
            : f.type === 'bigint' || f.type === 'ref'
              ? 'ID'
              : 'string'
      return `\n  ${f.name}?: ${tsType}`
    })
    .join('')
  const webApiSnippet = `
// ---------------- ${pkg} (generated) ----------------
export interface ${entity}Query${isTree ? '' : ' extends PageParams'} {
  keyword?: string${spec.hasStatus ? `\n  status?: Status` : ''}${eqQueryTsLines}
}
export const ${apiVar} = {
  ${opList}: (q?: ${entity}Query) => api.get<${isTree ? `${entity}[]` : `PageResult<${entity}>`}>('${apiBase}', q),
  ${opGet}: (id: ID) => api.get<${entity}>(\`${apiBase}/\${id}\`),
  ${opCreate}: (body: ${entity}Save) => api.post<IdResult>('${apiBase}', body),
  ${opUpdate}: (id: ID, body: ${entity}Save) => api.put<null>(\`${apiBase}/\${id}\`, body),
  ${opDelete}: (id: ID) => api.delete<null>(\`${apiBase}/\${id}\`),
}
`

  const webFormDialog = renderWebFormDialog(spec, entity, apiVar, opCreate, opUpdate, opList)
  const webIndexPage = renderWebPage(spec, entity, slug, apiVar, opList, opDelete, permCreate, permUpdate, permDelete)
  const routeRelPath = spec.menuPath.replace(/^\//, '')
  const webRouteFile = `import { createFileRoute } from '@tanstack/react-router'
import { ${entityPlural}Page } from '@/features/${dirSlug}/${slug}'

export const Route = createFileRoute('/_authenticated/${routeRelPath}')({
  component: ${entityPlural}Page,
})
`

  const { zhMenu, enMenu, zhPerm, enPerm, zhLoc, enLoc } = renderLocales(spec, pkg, entity)

  const newFiles = [
    { path: `db/migrations/postgres/${migName}.up.sql`, layer: 'migration', content: pgUp },
    { path: `db/migrations/postgres/${migName}.down.sql`, layer: 'migration', content: pgDown },
    { path: `db/migrations/mysql/${migName}.up.sql`, layer: 'migration', content: myUp },
    { path: `db/migrations/mysql/${migName}.down.sql`, layer: 'migration', content: myDown },
    { path: `backends/go/internal/module/${pkg}/${pkg}.go`, layer: 'go', content: goModuleCode },
    { path: `backends/go/test/integration/${pkg}_gen_test.go`, layer: 'go', content: goTestCode },
    { path: `web/src/features/${dirSlug}/${slug}/${slug}-form-dialog.tsx`, layer: 'web', content: webFormDialog },
    { path: `web/src/features/${dirSlug}/${slug}/index.tsx`, layer: 'web', content: webIndexPage },
    { path: `web/src/routes/_authenticated/${routeRelPath}.tsx`, layer: 'web', content: webRouteFile },
    { path: `codegen/specs/${spec.module}.yaml`, layer: 'spec', content: stringifySpecYaml({ ...spec, menuId: permIds.menuId }) },
  ]

  const injections = [
    {
      path: 'contracts/openapi.yaml',
      layer: 'contract',
      replacements: [
        { marker: '  # @rbac-gen:tags', snippet: tagSnippet },
        { marker: '  # @rbac-gen:paths', snippet: pathsSnippet },
        { marker: '    # @rbac-gen:schemas', snippet: schemasSnippet },
      ],
    },
    {
      path: 'backends/go/internal/model/models.go',
      layer: 'go',
      replacements: [
        {
          marker: spec.tenantScoped ? '// @rbac-gen:tenant-models' : '// @rbac-gen:global-models',
          snippet: goModelSnippet,
        },
      ],
    },
    {
      path: 'backends/go/internal/router/router.go',
      layer: 'go',
      replacements: [
        { marker: '\t// @rbac-gen:imports', snippet: goImportSnippet },
        { marker: '\t// @rbac-gen:handlers', snippet: goHandlerSnippet },
        { marker: '\t\t// @rbac-gen:routes', snippet: goRoutesSnippet },
      ],
    },
    {
      path: 'web/src/api/types.ts',
      layer: 'web',
      replacements: [{ marker: '// @rbac-gen:types', snippet: webTypesSnippet }],
    },
    {
      path: 'web/src/api/index.ts',
      layer: 'web',
      replacements: [
        { marker: '  // @rbac-gen:imports', snippet: webApiImportSnippet },
        { marker: '// @rbac-gen:apis', snippet: webApiSnippet },
      ],
    },
    {
      path: 'web/src/i18n/locales/zh-CN.ts',
      layer: 'i18n',
      replacements: [
        { marker: '    // @rbac-gen:menu', snippet: zhMenu },
        { marker: '    // @rbac-gen:perm', snippet: zhPerm },
        { marker: '  // @rbac-gen:locales', snippet: zhLoc },
      ],
    },
    {
      path: 'web/src/i18n/locales/en-US.ts',
      layer: 'i18n',
      replacements: [
        { marker: '    // @rbac-gen:menu', snippet: enMenu },
        { marker: '    // @rbac-gen:perm', snippet: enPerm },
        { marker: '  // @rbac-gen:locales', snippet: enLoc },
      ],
    },
  ]

  return {
    newFiles,
    injections,
    summary: {
      migrationNumber: migNum,
      migrationName: migName,
      permIds,
      endpoints,
      permissions,
    },
  }
}

function openApiType(f) {
  switch (f.type) {
    case 'int':
      return '{ type: integer }'
    case 'bigint':
    case 'ref':
      return "{ $ref: '#/components/schemas/ID' }"
    case 'decimal':
      return '{ type: number }'
    case 'bool':
      return '{ type: boolean }'
    case 'date':
    case 'datetime':
      return "{ type: [string, 'null'], format: date-time }"
    default:
      return '{ type: string }'
  }
}

function openApiQueryType(f) {
  switch (f.type) {
    case 'int':
      return '{ type: integer }'
    case 'decimal':
      return '{ type: number }'
    case 'bool':
      return '{ type: boolean }'
    case 'bigint':
    case 'ref':
      return "{ $ref: '#/components/schemas/ID' }"
    default:
      return '{ type: string }'
  }
}

function openApiSaveType(f) {
  switch (f.type) {
    case 'int':
      return '{ type: integer }'
    case 'bigint':
    case 'ref':
      return "{ $ref: '#/components/schemas/ID' }"
    case 'decimal':
      return '{ type: number }'
    case 'bool':
      return '{ type: boolean }'
    case 'date':
    case 'datetime':
      return "{ type: [string, 'null'], format: date-time }"
    case 'text':
      return '{ type: string }'
    default:
      return f.length ? `{ type: string, maxLength: ${f.length} }` : '{ type: string, maxLength: 128 }'
  }
}

function sqlColumn(f, dialect) {
  const isPg = dialect === 'postgres'
  switch (f.type) {
    case 'text':
      return `${f.column} TEXT NULL`
    case 'int': {
      const n = Number(f.defaultValue)
      const def = Number.isFinite(n) ? Math.trunc(n) : 0
      return `${f.column} INT NOT NULL DEFAULT ${def}`
    }
    case 'bigint':
    case 'ref':
      return `${f.column} BIGINT NOT NULL DEFAULT 0`
    case 'decimal':
      return `${f.column} DECIMAL(18,4) NOT NULL DEFAULT 0`
    case 'bool':
      return isPg
        ? `${f.column} BOOLEAN NOT NULL DEFAULT FALSE`
        : `${f.column} TINYINT(1) NOT NULL DEFAULT 0`
    case 'date':
    case 'datetime':
      return isPg ? `${f.column} TIMESTAMPTZ NULL` : `${f.column} DATETIME(3) NULL`
    default: {
      const len = f.length || 128
      const def = escSql(f.defaultValue || '', dialect)
      return `${f.column} VARCHAR(${len}) NOT NULL DEFAULT '${def}'`
    }
  }
}

function renderMigrationUp(spec, migNum, permIds, dialect) {
  const isPg = dialect === 'postgres'
  const isTree = spec.template === 'tree'
  const cols = []
  cols.push(isPg ? '    id BIGINT PRIMARY KEY' : '    id BIGINT NOT NULL PRIMARY KEY')
  if (spec.tenantScoped) cols.push('    tenant_id BIGINT NOT NULL')
  if (isTree) {
    cols.push('    parent_id BIGINT NOT NULL DEFAULT 0')
    cols.push("    ancestors VARCHAR(500) NOT NULL DEFAULT '0'")
    cols.push('    sort INT NOT NULL DEFAULT 0')
  }
  for (const f of spec.fields) {
    cols.push(`    ${sqlColumn(f, dialect)}`)
  }
  if (spec.hasStatus) cols.push('    status SMALLINT NOT NULL DEFAULT 1')
  if (spec.dataScope) cols.push('    dept_id BIGINT NOT NULL DEFAULT 0')
  cols.push('    created_by BIGINT NOT NULL DEFAULT 0')
  cols.push(
    isPg
      ? '    created_at TIMESTAMPTZ NOT NULL DEFAULT now()'
      : '    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3)'
  )
  cols.push(
    isPg
      ? '    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()'
      : '    updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3)'
  )
  cols.push('    deleted_at BIGINT NOT NULL DEFAULT 0')

  const uniqueFields = spec.fields.filter((f) => f.unique)
  const indexes = []
  if (!isPg) {
    for (const uf of uniqueFields) {
      const colsExpr = spec.tenantScoped ? `tenant_id, ${uf.column}, deleted_at` : `${uf.column}, deleted_at`
      cols.push(`    UNIQUE KEY uk_${spec.table}_${uf.column} (${colsExpr})`)
    }
    if (spec.tenantScoped) cols.push(`    KEY idx_${spec.table}_tenant (tenant_id, created_at)`)
    if (spec.dataScope) cols.push(`    KEY idx_${spec.table}_dept (tenant_id, dept_id)`)
  } else {
    for (const uf of uniqueFields) {
      const colsExpr = spec.tenantScoped ? `tenant_id, ${uf.column}, deleted_at` : `${uf.column}, deleted_at`
      indexes.push(`CREATE UNIQUE INDEX uk_${spec.table}_${uf.column} ON ${spec.table} (${colsExpr});`)
    }
    if (spec.tenantScoped) indexes.push(`CREATE INDEX idx_${spec.table}_tenant ON ${spec.table} (tenant_id, created_at);`)
    if (spec.dataScope) indexes.push(`CREATE INDEX idx_${spec.table}_dept ON ${spec.table} (tenant_id, dept_id);`)
  }

  const tail = isPg ? ');' : ') ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;'
  const feat = spec.feature || ''
  const plat = spec.platformOnly ? 'TRUE' : 'FALSE'
  const modKey = spec.module
  const dirSlug = toKebab(spec.dirKey)
  const permRows = []
  if (permIds.createNewDir) {
    permRows.push(
      `(${permIds.dirId}, 0, 'dir', '${escSql(spec.dirTitleZh, dialect)}', 'menu.${modKey}._self', '', '/${dirSlug}', '${spec.icon}', 70, TRUE, TRUE, ${plat}, '${feat}', 1)`
    )
  }
  const parentId = permIds.dirId
  permRows.push(
    `(${permIds.menuId}, ${parentId}, 'menu', '${escSql(spec.titleZh, dialect)}', 'menu.${modKey}.list', '${spec.permPrefix}:list', '${spec.menuPath}', '${spec.icon}', 1, TRUE, TRUE, ${plat}, '${feat}', 1)`,
    `(${permIds.queryId}, ${permIds.menuId}, 'button', '${escSql(spec.titleZh, dialect)}详情', 'perm.${modKey}.query', '${spec.permPrefix}:query', '', '', 1, TRUE, TRUE, ${plat}, '${feat}', 1)`,
    `(${permIds.createId}, ${permIds.menuId}, 'button', '新增${escSql(spec.titleZh, dialect)}', 'perm.${modKey}.create', '${spec.permPrefix}:create', '', '', 2, TRUE, TRUE, ${plat}, '${feat}', 1)`,
    `(${permIds.updateId}, ${permIds.menuId}, 'button', '修改${escSql(spec.titleZh, dialect)}', 'perm.${modKey}.update', '${spec.permPrefix}:update', '', '', 3, TRUE, TRUE, ${plat}, '${feat}', 1)`,
    `(${permIds.deleteId}, ${permIds.menuId}, 'button', '删除${escSql(spec.titleZh, dialect)}', 'perm.${modKey}.delete', '${spec.permPrefix}:delete', '', '', 4, TRUE, TRUE, ${plat}, '${feat}', 1)`
  )
  const idList = [
    ...(permIds.createNewDir ? [permIds.dirId] : []),
    permIds.menuId,
    permIds.queryId,
    permIds.createId,
    permIds.updateId,
    permIds.deleteId,
  ].join(', ')

  return `-- ${migNum} ${escSqlComment(spec.titleZh)} (${isPg ? 'PostgreSQL' : 'MySQL 8.0+'}) [generated]

CREATE TABLE ${spec.table} (
${cols.join(',\n')}
${tail}
${indexes.length ? `\n${indexes.join('\n')}\n` : ''}
INSERT INTO sys_permission (id, parent_id, type, title, i18n_key, code, path, icon, sort, visible, keep_alive, platform_only, feature, status) VALUES
${permRows.join(',\n')};
${!spec.platformOnly ? `\nINSERT INTO sys_tenant_package_permission (package_id, permission_id)\nSELECT 1, id FROM sys_permission WHERE id IN (${idList}) AND platform_only = FALSE;\n` : ''}`
}

function renderMigrationDown(spec, migNum, permIds, dialect) {
  const idList = [
    ...(permIds.createNewDir ? [permIds.dirId] : []),
    permIds.menuId,
    permIds.queryId,
    permIds.createId,
    permIds.updateId,
    permIds.deleteId,
  ].join(', ')
  return `-- ${migNum} 回滚 ${escSqlComment(spec.titleZh)} (${dialect === 'postgres' ? 'PostgreSQL' : 'MySQL 8.0+'}) [generated]

DELETE FROM sys_role_permission WHERE permission_id IN (${idList});
DELETE FROM sys_tenant_package_permission WHERE permission_id IN (${idList});
DELETE FROM sys_permission WHERE id IN (${idList});

DROP TABLE IF EXISTS ${spec.table};
`
}

function goFieldType(f) {
  switch (f.type) {
    case 'int':
      return 'int'
    case 'bigint':
    case 'ref':
      return 'types.ID'
    case 'decimal':
      return 'float64'
    case 'bool':
      return 'bool'
    case 'date':
    case 'datetime':
      return '*time.Time'
    case 'text':
      return '*string'
    default:
      return 'string'
  }
}

function goDtoType(f) {
  return f.type === 'text' ? 'string' : goFieldType(f)
}

function renderGoModel(spec) {
  const isTree = spec.template === 'tree'
  const lines = [
    `\ntype ${spec.entity} struct {`,
    '\tBase',
    '\tSoftDelete',
  ]
  if (spec.tenantScoped) lines.push('\tTenantScoped')
  if (isTree) {
    lines.push('\tParentID  types.ID')
    lines.push('\tAncestors string')
    lines.push('\tSort      int')
  }
  for (const f of spec.fields) {
    lines.push(`\t${toPascal(f.name)} ${goFieldType(f)} \`gorm:"column:${f.column}"\``)
  }
  if (spec.hasStatus) lines.push('\tStatus int16')
  if (spec.dataScope) lines.push('\tDeptID types.ID')
  lines.push('\tCreatedBy types.ID')
  lines.push('}')
  lines.push(`func (${spec.entity}) TableName() string { return "${spec.table}" }\n`)
  return lines.join('\n')
}

function renderGoModule(spec, pkg, entity) {
  const isTree = spec.template === 'tree'
  const eqFields = spec.fields.filter((f) => f.queryMode === 'eq')
  const likeCols = spec.fields
    .filter((f) => f.queryMode === 'like' && (f.type === 'string' || f.type === 'text' || f.type === 'dict'))
    .map((f) => `"${spec.table}.${f.column}"`)
  if (likeCols.length === 0 && eqFields.length === 0) {
    const firstStr = spec.fields.find((f) => f.type === 'string' || f.type === 'dict')
    if (firstStr) likeCols.push(`"${spec.table}.${firstStr.column}"`)
  }
  const uniqueFields = spec.fields.filter((f) => f.unique)
  const eqDateFields = eqFields.filter((f) => f.type === 'date' || f.type === 'datetime')
  const hasStrings =
    spec.fields.some((f) => f.type === 'string' || f.type === 'dict') ||
    eqFields.some((f) => !['int', 'decimal', 'bool', 'bigint', 'ref'].includes(f.type)) ||
    isTree
  const usesQuery =
    !isTree ||
    likeCols.length > 0 ||
    spec.hasStatus ||
    eqFields.some((f) => !['int', 'decimal', 'bool', 'date', 'datetime'].includes(f.type))
  const needsPerm = spec.dataScope
  const needsTree = isTree

  const eqQueryStructLines = eqFields
    .map((f) => {
      const fn = toPascal(f.name)
      let goType = 'string'
      if (f.type === 'int') goType = '*int'
      else if (f.type === 'decimal') goType = '*float64'
      else if (f.type === 'bool') goType = '*bool'
      else if (f.type === 'bigint' || f.type === 'ref') goType = 'types.ID'
      return `\t${fn} ${goType} \`form:"${f.name}"\``
    })
    .join('\n')

  const eqScopeChains = eqFields
    .filter((f) => !['int', 'decimal', 'bool', 'date', 'datetime'].includes(f.type))
    .map((f) => {
      const fn = toPascal(f.name)
      const valExpr = f.type === 'bigint' || f.type === 'ref' ? `q.${fn}` : `strings.TrimSpace(q.${fn})`
      return `.Scopes(query.Eq("${spec.table}.${f.column}", ${valExpr}))`
    })
    .join('')

  const eqPtrFilters = eqFields
    .filter((f) => ['int', 'decimal', 'bool'].includes(f.type))
    .map((f) => {
      const fn = toPascal(f.name)
      return `\tif q.${fn} != nil {\n\t\ttx = tx.Where("${spec.table}.${f.column} = ?", *q.${fn})\n\t}`
    })
    .join('\n')

  const eqDateErrReturn = isTree ? 'return nil, err' : 'return nil, 0, err'
  const eqDateFilters = eqDateFields
    .map((f) => {
      const fn = toPascal(f.name)
      return `\tif raw := strings.TrimSpace(q.${fn}); raw != "" {
\t\tparsed, dateOnly, err := parseQueryTime("${f.name}", raw)
\t\tif err != nil {
\t\t\t${eqDateErrReturn}
\t\t}
\t\tif dateOnly {
\t\t\ttx = tx.Where("${spec.table}.${f.column} >= ? AND ${spec.table}.${f.column} < ?", parsed, parsed.Add(24*time.Hour))
\t\t} else {
\t\t\ttx = tx.Where("${spec.table}.${f.column} = ?", parsed)
\t\t}
\t}`
    })
    .join('\n')

  const dtoFields = spec.fields
    .map((f) => `\t${toPascal(f.name)} ${goDtoType(f)} \`json:"${f.name}"\``)
    .join('\n')
  const saveFields = spec.fields
    .map((f) => {
      const rules = []
      // Go validator 的 required 会拒绝 bool=false 与 int/float64=0，仅对非零值类型追加 required
      if (f.required && !['bool', 'int', 'decimal'].includes(f.type)) rules.push('required')
      if (f.type === 'string' && f.length) rules.push(`max=${f.length}`)
      else if (f.type === 'dict') rules.push(`max=${f.length || 128}`)
      const tag = rules.length ? ` binding:"${rules.join(',')}"` : ''
      return `\t${toPascal(f.name)} ${goDtoType(f)} \`json:"${f.name}"${tag}\``
    })
    .join('\n')

  const toDtoAssign = spec.fields
    .map((f) => {
      const fn = toPascal(f.name)
      return f.type === 'text' ? `\t\t${fn}: derefStr(m.${fn}),` : `\t\t${fn}: m.${fn},`
    })
    .join('\n')

  const createAssign = spec.fields
    .map((f) => {
      const fn = toPascal(f.name)
      if (f.type === 'text') return `\t\t${fn}: strPtr(req.${fn}),`
      if (f.type === 'string' || f.type === 'dict') return `\t\t${fn}: strings.TrimSpace(req.${fn}),`
      return `\t\t${fn}: req.${fn},`
    })
    .join('\n')

  const updateMap = spec.fields
    .map((f) => {
      const fn = toPascal(f.name)
      const val = f.type === 'string' || f.type === 'dict' ? `strings.TrimSpace(req.${fn})` : `req.${fn}`
      return `\t\t"${f.column}": ${val},`
    })
    .join('\n')

  const uniqueChecksCreate = uniqueFields
    .map((f) => {
      const fn = toPascal(f.name)
      const valExpr = f.type === 'string' || f.type === 'dict' ? `strings.TrimSpace(req.${fn})` : `req.${fn}`
      const conflictFmt = goStr(`${String(f.labelZh).replace(/%/g, '%%')} %v 已存在`)
      return `\tvar dup${fn} int64
\tif err := db.From(ctx).Model(&model.${entity}{}).Where("${f.column} = ?", ${valExpr}).Count(&dup${fn}).Error; err != nil {
\t\treturn 0, err
\t}
\tif dup${fn} > 0 {
\t\treturn 0, errs.Conflict(${conflictFmt}, ${valExpr})
\t}`
    })
    .join('\n')

  const uniqueChecksUpdate = uniqueFields
    .map((f) => {
      const fn = toPascal(f.name)
      const valExpr = f.type === 'string' || f.type === 'dict' ? `strings.TrimSpace(req.${fn})` : `req.${fn}`
      const conflictFmt = goStr(`${String(f.labelZh).replace(/%/g, '%%')} %v 已存在`)
      return `\tvar dup${fn} int64
\tif err := db.From(ctx).Model(&model.${entity}{}).Where("${f.column} = ? AND id <> ?", ${valExpr}, id).Count(&dup${fn}).Error; err != nil {
\t\treturn err
\t}
\tif dup${fn} > 0 {
\t\treturn errs.Conflict(${conflictFmt}, ${valExpr})
\t}`
    })
    .join('\n')

  const hasText = spec.fields.some((f) => f.type === 'text')
  const scopedFn = spec.dataScope
    ? `func scoped(ctx context.Context) *gorm.DB {
\treturn db.From(ctx).Model(&model.${entity}{}).Scopes(perm.DataScope(ctx, "${spec.table}.dept_id", "${spec.table}.created_by"))
}`
    : `func scoped(ctx context.Context) *gorm.DB {
\treturn db.From(ctx).Model(&model.${entity}{})
}`

  const platformGuard = spec.platformOnly
    ? `\tif !s.app.Tenants.IsPlatform(ctxkit.MustTenantID(ctx)) {\n\t\treturn %RET%errs.ErrForbidden\n\t}\n`
    : ''

  return `package ${pkg}

import (
	"context"
	"errors"
${hasStrings ? '\t"strings"\n' : ''}	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"rbac/server/internal/app"
	"rbac/server/internal/infra/db"
	"rbac/server/internal/model"
	"rbac/server/internal/pkg/ctxkit"
	"rbac/server/internal/pkg/errs"
	"rbac/server/internal/pkg/httpx"
${usesQuery ? '\t"rbac/server/internal/pkg/query"\n' : ''}${needsTree ? '\t"rbac/server/internal/pkg/tree"\n' : ''}	"rbac/server/internal/pkg/types"
${needsPerm ? '\t"rbac/server/internal/service/perm"\n' : ''})

type ListQuery struct {
${isTree ? '' : '\tquery.PageQuery\n'}	Keyword string \`form:"keyword"\`
${spec.hasStatus ? '\tStatus  int16  `form:"status" binding:"omitempty,oneof=1 2"`\n' : ''}${eqQueryStructLines ? `${eqQueryStructLines}\n` : ''}}

type SaveRequest struct {
${isTree ? '\tParentID types.ID `json:"parentId"`\n\tSort     int      `json:"sort"`\n' : ''}${saveFields}
${spec.hasStatus ? '\tStatus int16 `json:"status" binding:"required,oneof=1 2"`\n' : ''}}

type ${entity}DTO struct {
	ID types.ID \`json:"id"\`
${isTree ? '\tParentID types.ID `json:"parentId"`\n\tSort     int      `json:"sort"`\n' : ''}${dtoFields}
${spec.hasStatus ? '\tStatus int16 `json:"status"`\n' : ''}	CreatedAt time.Time \`json:"createdAt"\`
	UpdatedAt time.Time \`json:"updatedAt"\`
${isTree ? `\tChildren []*${entity}DTO \`json:"children"\`\n` : ''}}
${
  isTree
    ? `
func (n *${entity}DTO) NodeID() types.ID       { return n.ID }
func (n *${entity}DTO) NodeParentID() types.ID { return n.ParentID }
func (n *${entity}DTO) NodeSort() int          { return n.Sort }
func (n *${entity}DTO) AddChild(c *${entity}DTO) { n.Children = append(n.Children, c) }
`
    : ''
}
type Service struct{ app *app.App }

func NewService(a *app.App) *Service { return &Service{app: a} }

${scopedFn}

func toDTO(m *model.${entity}) ${entity}DTO {
	return ${entity}DTO{
		ID: m.ID,
${isTree ? '\t\tParentID: m.ParentID,\n\t\tSort:     m.Sort,\n' : ''}${toDtoAssign}
${spec.hasStatus ? '\t\tStatus: m.Status,\n' : ''}		CreatedAt: m.CreatedAt,
		UpdatedAt: m.UpdatedAt,
${isTree ? `\t\tChildren: []*${entity}DTO{},\n` : ''}	}
}
${
  isTree
    ? `
func (s *Service) List(ctx context.Context, q *ListQuery) ([]*${entity}DTO, error) {
${platformGuard.replace('%RET%', 'nil, ')}	tx := scoped(ctx)${likeCols.length ? `.Scopes(query.Like(q.Keyword, ${likeCols.join(', ')}))` : ''}${spec.hasStatus ? `.Scopes(query.Eq("${spec.table}.status", q.Status))` : ''}${eqScopeChains}
${eqPtrFilters ? `${eqPtrFilters}\n` : ''}${eqDateFilters ? `${eqDateFilters}\n` : ''}	var rows []model.${entity}
	if err := tx.Order("${spec.table}.sort, ${spec.table}.id").Find(&rows).Error; err != nil {
		return nil, err
	}
	nodes := make([]*${entity}DTO, len(rows))
	for i := range rows {
		d := toDTO(&rows[i])
		nodes[i] = &d
	}
	return tree.Build(nodes), nil
}
`
    : `
func (s *Service) List(ctx context.Context, q *ListQuery) ([]${entity}DTO, int64, error) {
${platformGuard.replace('%RET%', 'nil, 0, ')}	tx := scoped(ctx)${likeCols.length ? `.Scopes(query.Like(q.Keyword, ${likeCols.join(', ')}))` : ''}${spec.hasStatus ? `.Scopes(query.Eq("${spec.table}.status", q.Status))` : ''}${eqScopeChains}
${eqPtrFilters ? `${eqPtrFilters}\n` : ''}${eqDateFilters ? `${eqDateFilters}\n` : ''}	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.${entity}
	if err := tx.Order("${spec.table}.created_at DESC").Scopes(query.Paginate(q.PageQuery)).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	out := make([]${entity}DTO, len(rows))
	for i := range rows {
		out[i] = toDTO(&rows[i])
	}
	return out, total, nil
}
`
}
func (s *Service) Get(ctx context.Context, id types.ID) (*${entity}DTO, error) {
${platformGuard.replace('%RET%', 'nil, ')}	var m model.${entity}
	if err := scoped(ctx).Where("${spec.table}.id = ?", id).First(&m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errs.NotFound(${goStr(spec.titleZh)})
		}
		return nil, err
	}
	d := toDTO(&m)
	return &d, nil
}

func (s *Service) Create(ctx context.Context, req *SaveRequest) (types.ID, error) {
${platformGuard.replace('%RET%', '0, ')}${uniqueChecksCreate ? `${uniqueChecksCreate}\n` : ''}${
    isTree
      ? `\tancestors := "0"
\tif req.ParentID != 0 {
\t\tvar p model.${entity}
\t\tif err := scoped(ctx).Select("${spec.table}.id", "${spec.table}.ancestors").Where("${spec.table}.id = ?", req.ParentID).First(&p).Error; err != nil {
\t\t\tif errors.Is(err, gorm.ErrRecordNotFound) {
\t\t\t\treturn 0, errs.Validation(errs.FieldError{Field: "parentId", Message: "上级节点不存在"})
\t\t\t}
\t\t\treturn 0, err
\t\t}
\t\tancestors = p.Ancestors + "," + p.ID.String()
\t}\n`
      : ''
  }	m := &model.${entity}{
${isTree ? '\t\tParentID:  req.ParentID,\n\t\tAncestors: ancestors,\n\t\tSort:      req.Sort,\n' : ''}${createAssign}
${spec.hasStatus ? '\t\tStatus: req.Status,\n' : ''}${spec.dataScope ? '\t\tDeptID: currentDeptID(ctx),\n' : ''}		CreatedBy: ctxkit.UserID(ctx),
	}
	if err := db.From(ctx).Create(m).Error; err != nil {
		return 0, err
	}
	return m.ID, nil
}

func (s *Service) Update(ctx context.Context, id types.ID, req *SaveRequest) error {
${platformGuard.replace('%RET%', '')}	var existing model.${entity}
	if err := scoped(ctx).Where("${spec.table}.id = ?", id).First(&existing).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errs.NotFound(${goStr(spec.titleZh)})
		}
		return err
	}
${uniqueChecksUpdate ? `${uniqueChecksUpdate}\n` : ''}	updates := map[string]any{
${isTree ? '\t\t"parent_id": req.ParentID,\n\t\t"sort":      req.Sort,\n' : ''}${updateMap}
${spec.hasStatus ? '\t\t"status": req.Status,\n' : ''}	}
${
  isTree
    ? `\tif req.ParentID == id {
\t\treturn errs.Biz("不能将自身设为上级节点")
\t}
\tif req.ParentID != existing.ParentID {
\t\tnewAnc := "0"
\t\tif req.ParentID != 0 {
\t\t\tvar p model.${entity}
\t\t\tif err := scoped(ctx).Select("${spec.table}.id", "${spec.table}.ancestors").Where("${spec.table}.id = ?", req.ParentID).First(&p).Error; err != nil {
\t\t\t\tif errors.Is(err, gorm.ErrRecordNotFound) {
\t\t\t\t\treturn errs.Validation(errs.FieldError{Field: "parentId", Message: "上级节点不存在"})
\t\t\t\t}
\t\t\t\treturn err
\t\t\t}
\t\t\tnewAnc = p.Ancestors + "," + p.ID.String()
\t\t\tif strings.HasPrefix(newAnc+",", existing.Ancestors+","+existing.ID.String()+",") {
\t\t\t\treturn errs.Biz("不能移动到自身或下级节点下")
\t\t\t}
\t\t}
\t\tupdates["ancestors"] = newAnc
\t\toldPrefix := existing.Ancestors + "," + existing.ID.String()
\t\tnewPrefix := newAnc + "," + existing.ID.String()
\t\treturn db.Tx(ctx, func(tx *gorm.DB) error {
\t\t\tif err := tx.Model(&model.${entity}{}).Where("id = ?", id).Updates(updates).Error; err != nil {
\t\t\t\treturn err
\t\t\t}
\t\t\tvar children []model.${entity}
\t\t\tif err := tx.Select("id", "ancestors").Where("ancestors = ? OR ancestors LIKE ?", oldPrefix, oldPrefix+",%").Find(&children).Error; err != nil {
\t\t\t\treturn err
\t\t\t}
\t\t\tfor _, ch := range children {
\t\t\t\treplaced := newPrefix + strings.TrimPrefix(ch.Ancestors, oldPrefix)
\t\t\t\tif err := tx.Model(&model.${entity}{}).Where("id = ?", ch.ID).Update("ancestors", replaced).Error; err != nil {
\t\t\t\t\treturn err
\t\t\t\t}
\t\t\t}
\t\t\treturn nil
\t\t})
\t}
`
    : ''
}	return db.From(ctx).Model(&model.${entity}{}).Where("id = ?", id).Updates(updates).Error
}

func (s *Service) Delete(ctx context.Context, id types.ID) error {
${platformGuard.replace('%RET%', '')}	var existing model.${entity}
	if err := scoped(ctx).Where("${spec.table}.id = ?", id).First(&existing).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errs.NotFound(${goStr(spec.titleZh)})
		}
		return err
	}
${
  isTree
    ? `\tvar childCnt int64
\tif err := db.From(ctx).Model(&model.${entity}{}).Where("parent_id = ?", id).Count(&childCnt).Error; err != nil {
\t\treturn err
\t}
\tif childCnt > 0 {
\t\treturn errs.Biz("存在下级节点，请先删除子节点")
\t}
`
    : ''
}	return db.From(ctx).Delete(&model.${entity}{}, id).Error
}
${
  eqDateFields.length > 0
    ? `
func parseQueryTime(field, raw string) (time.Time, bool, error) {
	if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return t.UTC(), false, nil
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t.UTC(), false, nil
	}
	if t, err := time.Parse("2006-01-02", raw); err == nil {
		return t.UTC(), true, nil
	}
	return time.Time{}, false, errs.Validation(errs.FieldError{Field: field, Message: "时间格式不正确，请使用 RFC3339 或 YYYY-MM-DD"})
}
`
    : ''
}${
  spec.dataScope
    ? `
func currentDeptID(ctx context.Context) types.ID {
	if snap := perm.SnapshotFrom(ctx); snap != nil {
		return snap.DeptID
	}
	return 0
}
`
    : ''
}${
  hasText
    ? `
func strPtr(s string) *string { return &s }
func derefStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
`
    : ''
}
// ---------------- Handler ----------------

type Handler struct{ svc *Service }

func NewHandler(a *app.App) *Handler { return &Handler{svc: NewService(a)} }

func (h *Handler) List(c *gin.Context) {
${
  isTree
    ? `\tq, ok := httpx.Query[ListQuery](c)
\tif !ok {
\t\treturn
\t}
\titems, err := h.svc.List(c.Request.Context(), q)
\thttpx.Data(c, items, err)`
    : `\tq, ok := httpx.PageQuery[ListQuery](c)
\tif !ok {
\t\treturn
\t}
\titems, total, err := h.svc.List(c.Request.Context(), q)
\thttpx.Page(c, q.PageQuery, items, total, err)`
}
}

func (h *Handler) Get(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	out, err := h.svc.Get(c.Request.Context(), id)
	httpx.Data(c, out, err)
}

func (h *Handler) Create(c *gin.Context) {
	req, ok := httpx.JSON[SaveRequest](c)
	if !ok {
		return
	}
	id, err := h.svc.Create(c.Request.Context(), req)
	httpx.Created(c, id, err)
}

func (h *Handler) Update(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	req, ok := httpx.JSON[SaveRequest](c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.Update(c.Request.Context(), id, req))
}

func (h *Handler) Delete(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.Delete(c.Request.Context(), id))
}
`
}

function renderGoIntegrationTest(spec, entity) {
  const sampleEntries = spec.fields.map((f) => {
    switch (f.type) {
      case 'int':
        return `"${f.name}": 1`
      case 'bigint':
      case 'ref':
        return f.required ? `"${f.name}": "1"` : `"${f.name}": "0"`
      case 'decimal':
        return `"${f.name}": 12.5`
      case 'bool':
        return `"${f.name}": true`
      case 'date':
      case 'datetime':
        return f.required ? `"${f.name}": "2026-01-02T00:00:00Z"` : `"${f.name}": nil`
      default:
        return `"${f.name}": "sample_${f.name}"`
    }
  })
  if (spec.template === 'tree') {
    sampleEntries.unshift(`"parentId": "0"`, `"sort": 1`)
  }
  if (spec.hasStatus) sampleEntries.push(`"status": 1`)
  const featSetup = spec.feature ? `\n\t\tcfg.Features["${spec.feature}"] = true` : ''

  return `package integration

import (
	"testing"

	"rbac/server/internal/config"
)

// TestGenerated${entity} 由代码生成器自动生成的端到端 CRUD 测试骨架。
func TestGenerated${entity}(t *testing.T) {
	srv := newServerWith(t, func(cfg *config.Config) {
		cfg.Tenant.Enabled = false${featSetup}
	})
	admin := newClient(t, srv)
	admin.login("", "admin", "admin123")

	payload := map[string]any{${sampleEntries.join(', ')}}
	var created idResult
	admin.ok("POST", "${spec.apiBase}", payload, &created)
	if created.ID == "" {
		t.Fatal("expected created ID")
	}
	admin.ok("GET", "${spec.apiBase}/"+created.ID, nil, nil)
	admin.ok("PUT", "${spec.apiBase}/"+created.ID, payload, nil)
	admin.ok("DELETE", "${spec.apiBase}/"+created.ID, nil, nil)
}
`
}

function renderWebFormDialog(spec, entity, apiVar, opCreate, opUpdate, opList) {
  const isTree = spec.template === 'tree'
  const dictFields = spec.fields.filter((f) => f.type === 'dict')
  const hasDict = dictFields.length > 0
  const hasDate = spec.fields.some((f) => f.type === 'date')
  const hasDateTime = spec.fields.some((f) => f.type === 'datetime')
  const formFields = []
  const zodFields = []
  const defaultVals = []
  const bodyAssign = []
  const controlImports = new Set()

  if (isTree) {
    formFields.push('  parentId: string')
    formFields.push('  sort: number')
    zodFields.push('        parentId: z.string(),')
    zodFields.push('        sort: z.number().int(),')
    defaultVals.push("      parentId: item?.parentId || '0',")
    defaultVals.push('      sort: item?.sort ?? 0,')
    bodyAssign.push("        parentId: v.parentId || '0',")
    bodyAssign.push('        sort: v.sort,')
    controlImports.add('TreeSelectField')
    controlImports.add('NumberField')
  }

  for (const f of spec.fields) {
    switch (f.type) {
      case 'int': {
        const n = Number(f.defaultValue)
        const def = String(f.defaultValue ?? '').trim() !== '' && Number.isFinite(n) ? Math.trunc(n) : 0
        formFields.push(`  ${f.name}: number`)
        zodFields.push(`        ${f.name}: z.number().int(),`)
        defaultVals.push(`      ${f.name}: item?.${f.name} ?? ${def},`)
        bodyAssign.push(`        ${f.name}: v.${f.name},`)
        controlImports.add('NumberField')
        break
      }
      case 'decimal':
        formFields.push(`  ${f.name}: number`)
        zodFields.push(`        ${f.name}: z.number(),`)
        defaultVals.push(`      ${f.name}: item?.${f.name} ?? 0,`)
        bodyAssign.push(`        ${f.name}: v.${f.name},`)
        controlImports.add('NumberField')
        break
      case 'bigint':
      case 'ref':
        formFields.push(`  ${f.name}: string`)
        zodFields.push(
          f.required
            ? `        ${f.name}: z.string().trim().min(1, t('validation.requiredName')).regex(/^\\d+$/, t('validation.requiredName')).refine((val) => val !== '0', t('validation.requiredName')),`
            : `        ${f.name}: z.string().trim().refine((val) => val === '' || /^\\d+$/.test(val), t('validation.requiredName')),`
        )
        defaultVals.push(
          `      ${f.name}: item?.${f.name} && item.${f.name} !== '0' ? item.${f.name} : '',`
        )
        bodyAssign.push(`        ${f.name}: v.${f.name}.trim() || '0',`)
        controlImports.add('TextField')
        break
      case 'bool':
        formFields.push(`  ${f.name}: boolean`)
        zodFields.push(`        ${f.name}: z.boolean(),`)
        defaultVals.push(`      ${f.name}: item?.${f.name} ?? false,`)
        bodyAssign.push(`        ${f.name}: v.${f.name},`)
        controlImports.add('SwitchField')
        break
      case 'text':
        formFields.push(`  ${f.name}: string`)
        zodFields.push(f.required ? `        ${f.name}: z.string().min(1, t('validation.requiredName')),` : `        ${f.name}: z.string(),`)
        defaultVals.push(`      ${f.name}: item?.${f.name} ?? '',`)
        bodyAssign.push(`        ${f.name}: v.${f.name},`)
        controlImports.add('TextareaField')
        break
      case 'date':
        formFields.push(`  ${f.name}: string`)
        zodFields.push(
          f.required
            ? `        ${f.name}: z.string().min(1, t('validation.requiredName')),`
            : `        ${f.name}: z.string(),`
        )
        defaultVals.push(`      ${f.name}: toDateInputValue(item?.${f.name}, 'UTC'),`)
        bodyAssign.push(
          `        ${f.name}: v.${f.name}.trim() ? \`\${v.${f.name}.trim()}T00:00:00Z\` : null,`
        )
        controlImports.add('TextField')
        break
      case 'datetime':
        formFields.push(`  ${f.name}: string`)
        zodFields.push(
          f.required
            ? `        ${f.name}: z.string().min(1, t('validation.requiredName')),`
            : `        ${f.name}: z.string(),`
        )
        defaultVals.push(`      ${f.name}: toDateTimeLocalValue(item?.${f.name}),`)
        bodyAssign.push(`        ${f.name}: toISOOrNull(v.${f.name}),`)
        controlImports.add('TextField')
        break
      case 'dict': {
        const def = escJs(f.defaultValue || '')
        formFields.push(`  ${f.name}: string`)
        zodFields.push(
          f.required
            ? `        ${f.name}: z.string().min(1, t('validation.requiredName')),`
            : `        ${f.name}: z.string(),`
        )
        defaultVals.push(
          f.required
            ? `      ${f.name}: item?.${f.name} ?? '${def}',`
            : `      ${f.name}: item ? (item.${f.name} || '__none__') : '${def || '__none__'}',`
        )
        bodyAssign.push(
          f.required
            ? `        ${f.name}: v.${f.name}.trim(),`
            : `        ${f.name}: v.${f.name} === '__none__' ? '' : v.${f.name}.trim(),`
        )
        controlImports.add('SelectField')
        break
      }
      default:
        formFields.push(`  ${f.name}: string`)
        zodFields.push(
          f.required
            ? `        ${f.name}: z.string().min(1, t('validation.requiredName')).max(${f.length || 128}),`
            : `        ${f.name}: z.string().max(${f.length || 128}),`
        )
        defaultVals.push(`      ${f.name}: item?.${f.name} ?? '${escJs(f.defaultValue || '')}',`)
        bodyAssign.push(`        ${f.name}: v.${f.name}.trim(),`)
        controlImports.add('TextField')
        break
    }
  }
  if (spec.hasStatus) {
    formFields.push('  status: number')
    zodFields.push('        status: z.number(),')
    defaultVals.push('      status: item?.status ?? 1,')
    bodyAssign.push('        status: v.status as Status,')
    controlImports.add('StatusField')
  }

  const dictHookLines = dictFields
    .map((f) => `  const ${f.name}Dict = useDict('${f.dictType}')`)
    .join('\n')

  const fieldElements = []
  if (isTree) {
    fieldElements.push(
      `          <TreeSelectField control={form.control} name='parentId' label={t('${spec.module}.parent')} options={toTreeOptions(treeItems, item?.id)} allowRoot={t('${spec.module}.rootOption')} />`
    )
    fieldElements.push(`          <NumberField control={form.control} name='sort' label={t('common.sort')} />`)
  }
  for (const f of spec.fields) {
    const req = f.required ? ' required' : ''
    if (f.type === 'int' || f.type === 'decimal') {
      fieldElements.push(`          <NumberField control={form.control} name='${f.name}' label={t('${spec.module}.fields.${f.name}')}${req} />`)
    } else if (f.type === 'bool') {
      fieldElements.push(`          <SwitchField control={form.control} name='${f.name}' label={t('${spec.module}.fields.${f.name}')} />`)
    } else if (f.type === 'text') {
      fieldElements.push(`          <TextareaField control={form.control} name='${f.name}' label={t('${spec.module}.fields.${f.name}')}${req} />`)
    } else if (f.type === 'date') {
      fieldElements.push(`          <TextField control={form.control} name='${f.name}' label={t('${spec.module}.fields.${f.name}')} type='date'${req} />`)
    } else if (f.type === 'datetime') {
      fieldElements.push(`          <TextField control={form.control} name='${f.name}' label={t('${spec.module}.fields.${f.name}')} type='datetime-local'${req} />`)
    } else if (f.type === 'dict') {
      const optsExpr = f.required
        ? `${f.name}Dict.map((o) => ({ label: translateDict(o.label, o.i18nKey), value: o.value }))`
        : `[{ label: t('common.none'), value: '__none__' }, ...${f.name}Dict.map((o) => ({ label: translateDict(o.label, o.i18nKey), value: o.value }))]`
      fieldElements.push(
        `          <SelectField control={form.control} name='${f.name}' label={t('${spec.module}.fields.${f.name}')}${req} options={${optsExpr}} />`
      )
    } else {
      fieldElements.push(`          <TextField control={form.control} name='${f.name}' label={t('${spec.module}.fields.${f.name}')}${req} />`)
    }
  }
  if (spec.hasStatus) {
    fieldElements.push(`          <StatusField control={form.control} name='status' />`)
  }

  const labelField = spec.fields.find((f) => f.type === 'string')?.name || spec.fields[0].name
  const usesTInSchema = zodFields.some((z) => z.includes('t('))

  return `import { useMemo } from 'react'
import { z } from 'zod'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation${isTree ? ', useQuery' : ''} } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { ${apiVar} } from '@/api'
import type { ${entity}${spec.hasStatus ? ', Status' : ''} } from '@/api/types'
${hasDict ? "import { translateDict } from '@/i18n'\nimport { useDict } from '@/hooks/use-dict'\n" : ''}${hasDate ? "import { toDateInputValue } from '@/lib/format'\n" : ''}import { handleServerError } from '@/lib/handle-server-error'
import { Form } from '@/components/ui/form'
import { FormDialog } from '@/components/pro/dialogs'
import { ${[...controlImports].sort().join(', ')} } from '@/components/pro/form-fields'
${isTree ? "import type { TreeOption } from '@/components/pro/tree-select'\n" : ''}${
  hasDateTime
    ? `
function toDateTimeLocalValue(value?: string | null): string {
  if (!value) return ''
  const d = new Date(value)
  if (Number.isNaN(d.getTime())) return ''
  const pad = (n: number) => String(n).padStart(2, '0')
  return \`\${d.getFullYear()}-\${pad(d.getMonth() + 1)}-\${pad(d.getDate())}T\${pad(d.getHours())}:\${pad(d.getMinutes())}\`
}

function toISOOrNull(value: string): string | null {
  const trimmed = value.trim()
  if (!trimmed) return null
  const d = new Date(trimmed)
  return Number.isNaN(d.getTime()) ? null : d.toISOString()
}
`
    : ''
}${
  isTree
    ? `
function toTreeOptions(items: ${entity}[], excludeId?: string): TreeOption[] {
  const out: TreeOption[] = []
  for (const x of items) {
    if (excludeId && x.id === excludeId) continue
    out.push({
      id: x.id,
      label: String(x.${labelField}),
      children: x.children?.length ? toTreeOptions(x.children, excludeId) : undefined,
    })
  }
  return out
}
`
    : ''
}
interface FormValues {
${formFields.join('\n')}
}

export function ${entity}FormDialog({
  item,
  onClose,
  onSaved,
}: {
  item: ${entity} | null
  onClose: () => void
  onSaved: () => void
}) {
  const { t } = useTranslation()
  const isEdit = !!item
${isTree ? `  const { data: treeItems = [] } = useQuery({ queryKey: ['${spec.module}', 'tree-options'], queryFn: () => ${apiVar}.${opList}() })\n` : ''}${dictHookLines ? `${dictHookLines}\n` : ''}
  const schema = useMemo(
    () =>
      z.object({
${zodFields.join('\n')}
      }),
    [${usesTInSchema ? 't' : ''}]
  )

  const form = useForm<FormValues>({
    resolver: zodResolver(schema),
    defaultValues: {
${defaultVals.join('\n')}
    },
  })

  const mut = useMutation({
    meta: { silent: true },
    mutationFn: (v: FormValues) => {
      const body = {
${bodyAssign.join('\n')}
      }
      return isEdit ? ${apiVar}.${opUpdate}(item.id, body) : ${apiVar}.${opCreate}(body)
    },
    onSuccess: () => {
      toast.success(isEdit ? t('common.saved') : t('common.created'))
      onSaved()
    },
    onError: (e) => handleServerError(e, form),
  })

  return (
    <FormDialog
      open
      onOpenChange={(o) => !o && onClose()}
      title={isEdit ? t('${spec.module}.edit') : t('${spec.module}.create')}
      formId='${spec.module}-form'
      submitting={mut.isPending}
    >
      <Form {...form}>
        <form
          id='${spec.module}-form'
          onSubmit={form.handleSubmit((v) => mut.mutate(v))}
          className='grid gap-4'
        >
${fieldElements.join('\n')}
        </form>
      </Form>
    </FormDialog>
  )
}
`
}

function renderWebPage(spec, entity, slug, apiVar, opList, opDelete, permCreate, permUpdate, permDelete) {
  const isTree = spec.template === 'tree'
  const entityPlural = toPascal(pluralize(toCamel(entity)))
  const visibleFields = spec.fields.filter((f) => f.listVisible)
  const eqFields = spec.fields.filter((f) => f.queryMode === 'eq')
  const eqDictFields = eqFields.filter((f) => f.type === 'dict')
  const hasVisibleDict = visibleFields.some((f) => f.type === 'dict')
  const hasVisibleDate = visibleFields.some((f) => f.type === 'date')
  const formatImports = hasVisibleDate ? 'formatDate, formatDateTime' : 'formatDateTime'
  const needsSelect = spec.hasStatus || eqFields.some((f) => f.type === 'dict' || f.type === 'bool')
  const badgeImports = [
    ...(hasVisibleDict ? ['DictBadge'] : []),
    ...(spec.hasStatus ? ['StatusBadge'] : []),
  ]

  const colDefs = visibleFields.map((f) => {
    if (f.type === 'bool') {
      return `    { key: '${f.name}', title: t('${spec.module}.fields.${f.name}'), render: (r) => (r.${f.name} ? t('common.yes') : t('common.no')) },`
    }
    if (f.type === 'date') {
      return `    { key: '${f.name}', title: t('${spec.module}.fields.${f.name}'), render: (r) => (r.${f.name} ? formatDate(r.${f.name}, 'UTC') : '-') },`
    }
    if (f.type === 'datetime') {
      return `    { key: '${f.name}', title: t('${spec.module}.fields.${f.name}'), render: (r) => (r.${f.name} ? formatDateTime(r.${f.name}) : '-') },`
    }
    if (f.type === 'dict') {
      return `    { key: '${f.name}', title: t('${spec.module}.fields.${f.name}'), render: (r) => <DictBadge type='${f.dictType}' value={r.${f.name}} /> },`
    }
    return `    { key: '${f.name}', title: t('${spec.module}.fields.${f.name}') },`
  })
  if (isTree) {
    colDefs.push(`    { key: 'sort', title: t('common.sort') },`)
  }
  if (spec.hasStatus) {
    colDefs.push(`    { key: 'status', title: t('common.status'), render: (r) => <StatusBadge status={r.status} /> },`)
  }
  colDefs.push(`    { key: 'createdAt', title: t('common.createdAt'), render: (r) => formatDateTime(r.createdAt) },`)

  const eqStateLines = eqFields
    .map((f) => {
      const fn = toPascal(f.name)
      const init = f.type === 'dict' || f.type === 'bool' ? "'all'" : "''"
      return `  const [${f.name}Filter, set${fn}Filter] = useState(${init})`
    })
    .join('\n')

  const eqAppliedStateLines = isTree
    ? eqFields
        .map((f) => {
          const fn = toPascal(f.name)
          const init = f.type === 'dict' || f.type === 'bool' ? "'all'" : "''"
          return `  const [applied${fn}, setApplied${fn}] = useState(${init})`
        })
        .join('\n')
    : ''

  const eqDictHookLines = eqDictFields
    .map((f) => `  const ${f.name}Dict = useDict('${f.dictType}')`)
    .join('\n')

  const eqQueryParamExpr = (f, varName) => {
    if (f.type === 'dict') return `${varName} === 'all' ? undefined : ${varName}`
    if (f.type === 'bool') return `${varName} === 'all' ? undefined : ${varName} === 'true'`
    if (f.type === 'int' || f.type === 'decimal') return `${varName}.trim() === '' ? undefined : Number(${varName})`
    return `${varName}.trim() || undefined`
  }

  const eqSearchEntries = eqFields
    .map((f) => `\n      ${f.name}: ${eqQueryParamExpr(f, `${f.name}Filter`)},`)
    .join('')

  const eqTreeKeyDeps = eqFields.map((f) => `, applied${toPascal(f.name)}`).join('')
  const eqTreeQueryEntries = eqFields
    .map((f) => `\n        ${f.name}: ${eqQueryParamExpr(f, `applied${toPascal(f.name)}`)},`)
    .join('')

  const eqTreeApplyLines = eqFields
    .map((f) => `    setApplied${toPascal(f.name)}(${f.name}Filter)`)
    .join('\n')

  const eqResetStateLines = eqFields
    .map((f) => {
      const fn = toPascal(f.name)
      const val = f.type === 'dict' || f.type === 'bool' ? "'all'" : "''"
      return `            set${fn}Filter(${val})${isTree ? `\n            setApplied${fn}(${val})` : ''}`
    })
    .join('\n')

  const eqResetSearchEntries = eqFields.map((f) => `, ${f.name}: undefined`).join('')

  const eqFilterElements = eqFields
    .map((f) => {
      const fn = toPascal(f.name)
      if (f.type === 'dict') {
        return `        <Select value={${f.name}Filter} onValueChange={set${fn}Filter}>
          <SelectTrigger className='w-36'>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value='all'>{t('${spec.module}.fields.${f.name}')}: {t('common.all')}</SelectItem>
            {${f.name}Dict.map((o) => (
              <SelectItem key={o.value} value={o.value}>
                {translateDict(o.label, o.i18nKey)}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>`
      }
      if (f.type === 'bool') {
        return `        <Select value={${f.name}Filter} onValueChange={set${fn}Filter}>
          <SelectTrigger className='w-36'>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value='all'>{t('${spec.module}.fields.${f.name}')}: {t('common.all')}</SelectItem>
            <SelectItem value='true'>{t('common.yes')}</SelectItem>
            <SelectItem value='false'>{t('common.no')}</SelectItem>
          </SelectContent>
        </Select>`
      }
      return `        <Input
          className='w-40'
          type='${f.type === 'int' || f.type === 'decimal' ? 'number' : f.type === 'date' ? 'date' : 'text'}'
          placeholder={t('${spec.module}.fields.${f.name}')}
          value={${f.name}Filter}
          onChange={(e) => set${fn}Filter(e.target.value)}
          onKeyDown={(e) => e.key === 'Enter' && apply()}
        />`
    })
    .join('\n')

  return `import { useState } from 'react'
import { useMutation, ${isTree ? 'useQuery, ' : ''}useQueryClient } from '@tanstack/react-query'
import { Pencil, Plus, Search, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { ${apiVar}${isTree ? '' : `, type ${entity}Query`} } from '@/api'
import type { ${entity}${spec.hasStatus ? ', Status' : ''} } from '@/api/types'
${eqDictFields.length > 0 ? "import { translateDict } from '@/i18n'\nimport { useDict } from '@/hooks/use-dict'\n" : ''}${isTree ? '' : "import { useListQuery } from '@/hooks/use-list-query'\n"}import { ${formatImports} } from '@/lib/format'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
${
  needsSelect
    ? `import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
`
    : ''
}import { Can } from '@/components/auth/can'
import { Main } from '@/components/layout/main'
${badgeImports.length ? `import { ${badgeImports.join(', ')} } from '@/components/pro/badges'\n` : ''}import { DataTable, type Column } from '@/components/pro/data-table'
import { ConfirmButton } from '@/components/pro/dialogs'
import { FilterBar, PageHeader } from '@/components/pro/page-header'
import { ${entity}FormDialog } from './${slug}-form-dialog'

const QUERY_KEY = '${spec.module}'

export function ${entityPlural}Page() {
  const { t } = useTranslation()
  const qc = useQueryClient()
  const [keyword, setKeyword] = useState('')
${spec.hasStatus ? "  const [status, setStatus] = useState('all')\n" : ''}${eqStateLines ? `${eqStateLines}\n` : ''}${isTree ? "  const [appliedKeyword, setAppliedKeyword] = useState('')\n" : ''}${eqAppliedStateLines ? `${eqAppliedStateLines}\n` : ''}${eqDictHookLines ? `${eqDictHookLines}\n` : ''}  const [editing, setEditing] = useState<${entity} | null | undefined>(undefined)

${
  isTree
    ? `  const { data = [], isFetching } = useQuery({
    queryKey: [QUERY_KEY, appliedKeyword${spec.hasStatus ? ', status' : ''}${eqTreeKeyDeps}],
    queryFn: () =>
      ${apiVar}.${opList}({
        keyword: appliedKeyword || undefined,${spec.hasStatus ? "\n        status: status === 'all' ? undefined : (Number(status) as Status)," : ''}${eqTreeQueryEntries}
      }),
  })
  const refresh = () => void qc.invalidateQueries({ queryKey: [QUERY_KEY] })
  const apply = () => {
    setAppliedKeyword(keyword.trim())${eqTreeApplyLines ? `\n${eqTreeApplyLines}` : ''}
  }`
    : `  const list = useListQuery<${entity}Query, ${entity}>(QUERY_KEY, ${apiVar}.${opList}, {})
  const refresh = () => void qc.invalidateQueries({ queryKey: [QUERY_KEY] })
  const apply = () =>
    list.search({
      keyword: keyword.trim() || undefined,${spec.hasStatus ? "\n      status: status === 'all' ? undefined : (Number(status) as Status)," : ''}${eqSearchEntries}
    })`
}

  const deleteMut = useMutation({
    mutationFn: ${apiVar}.${opDelete},
    onSuccess: () => {
      toast.success(t('common.deleted'))
      refresh()
    },
  })

  const columns: Column<${entity}>[] = [
${colDefs.join('\n')}
    {
      key: 'actions',
      title: t('common.actions'),
      className: 'text-end',
      render: (r) => (
        <div className='flex justify-end gap-1'>
          <Can perm='${permUpdate}'>
            <Button size='icon' variant='ghost' title={t('common.edit')} onClick={() => setEditing(r)}>
              <Pencil className='size-4' />
            </Button>
          </Can>
          <Can perm='${permDelete}'>
            <ConfirmButton
              title={t('common.delete')}
              description={t('${spec.module}.deleteConfirm')}
              destructive
              onConfirm={() => deleteMut.mutateAsync(r.id)}
            >
              <Button size='icon' variant='ghost' title={t('common.delete')}>
                <Trash2 className='size-4 text-destructive' />
              </Button>
            </ConfirmButton>
          </Can>
        </div>
      ),
    },
  ]

  return (
    <Main className='flex flex-1 flex-col gap-4'>
      <PageHeader
        title={t('${spec.module}.title')}
        description={t('${spec.module}.description')}
        actions={
          <Can perm='${permCreate}'>
            <Button onClick={() => setEditing(null)}>
              <Plus className='size-4' />
              {t('${spec.module}.create')}
            </Button>
          </Can>
        }
      />

      <FilterBar>
        <div className='relative'>
          <Search className='pointer-events-none absolute top-2.5 start-2.5 size-4 text-muted-foreground' />
          <Input
            className='w-64 ps-8'
            placeholder={t('common.searchPlaceholder')}
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            onKeyDown={(e) => e.key === 'Enter' && apply()}
          />
        </div>
${
  spec.hasStatus
    ? `        <Select value={status} onValueChange={setStatus}>
          <SelectTrigger className='w-32'>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value='all'>{t('common.allStatus')}</SelectItem>
            <SelectItem value='1'>{t('common.enabled')}</SelectItem>
            <SelectItem value='2'>{t('common.disabled')}</SelectItem>
          </SelectContent>
        </Select>
`
    : ''
}${eqFilterElements ? `${eqFilterElements}\n` : ''}        <Button onClick={apply}>{t('common.search')}</Button>
        <Button
          variant='outline'
          onClick={() => {
            setKeyword('')
${spec.hasStatus ? "            setStatus('all')\n" : ''}${eqResetStateLines ? `${eqResetStateLines}\n` : ''}${isTree ? "            setAppliedKeyword('')" : `            list.search({ keyword: undefined${spec.hasStatus ? ', status: undefined' : ''}${eqResetSearchEntries} })`}
          }}
        >
          {t('common.reset')}
        </Button>
      </FilterBar>

      <DataTable
        columns={columns}
        data={${isTree ? 'data' : 'list.data?.items ?? []'}}
        rowKey={(r) => r.id}
        loading={${isTree ? 'isFetching' : 'list.isFetching'}}
        ${isTree ? 'getChildren={(r) => r.children}' : 'pagination={list.pagination}'}
      />

      {editing !== undefined && (
        <${entity}FormDialog
          item={editing}
          onClose={() => setEditing(undefined)}
          onSaved={() => {
            setEditing(undefined)
            refresh()
          }}
        />
      )}
    </Main>
  )
}
`
}

function renderLocales(spec) {
  const m = spec.module
  const zhFieldLines = spec.fields.map((f) => `      ${f.name}: '${escJs(f.labelZh)}',`).join('\n')
  const enFieldLines = spec.fields.map((f) => `      ${f.name}: '${escJs(f.labelEn)}',`).join('\n')
  const zhMenu = `    ${m}: {\n      _self: '${escJs(spec.dirTitleZh)}',\n      list: '${escJs(spec.titleZh)}',\n    },\n`
  const enMenu = `    ${m}: {\n      _self: '${escJs(spec.dirTitleEn)}',\n      list: '${escJs(spec.titleEn)}',\n    },\n`
  const zhPerm = `    ${m}: {\n      query: '${escJs(spec.titleZh)}详情',\n      create: '新增${escJs(spec.titleZh)}',\n      update: '修改${escJs(spec.titleZh)}',\n      delete: '删除${escJs(spec.titleZh)}',\n    },\n`
  const enPerm = `    ${m}: {\n      query: 'View ${escJs(spec.titleEn)}',\n      create: 'Create ${escJs(spec.titleEn)}',\n      update: 'Update ${escJs(spec.titleEn)}',\n      delete: 'Delete ${escJs(spec.titleEn)}',\n    },\n`
  const zhLoc = `  ${m}: {\n    title: '${escJs(spec.titleZh)}',\n    description: '管理${escJs(spec.titleZh)}数据',\n    create: '新增${escJs(spec.titleZh)}',\n    edit: '编辑${escJs(spec.titleZh)}',\n    parent: '上级节点',\n    rootOption: '根节点',\n    deleteConfirm: '确定删除该条记录吗？',\n    fields: {\n${zhFieldLines}\n    },\n  },\n`
  const enLoc = `  ${m}: {\n    title: '${escJs(spec.titleEn)}',\n    description: 'Manage ${escJs(spec.titleEn)} records',\n    create: 'Create ${escJs(spec.titleEn)}',\n    edit: 'Edit ${escJs(spec.titleEn)}',\n    parent: 'Parent Node',\n    rootOption: 'Root',\n    deleteConfirm: 'Are you sure you want to delete this record?',\n    fields: {\n${enFieldLines}\n    },\n  },\n`
  return { zhMenu, enMenu, zhPerm, enPerm, zhLoc, enLoc }
}

function yamlStr(s) {
  return JSON.stringify(String(s ?? ''))
}

function goStr(s) {
  return JSON.stringify(String(s ?? ''))
}

function escSqlComment(s) {
  return String(s ?? '').replace(/[\r\n]+/g, ' ')
}

function escSql(s, dialect = 'mysql') {
  const clean = String(s ?? '').replace(/\0/g, '').replace(/[\r\n]+/g, ' ')
  if (dialect === 'mysql') {
    return clean.replace(/\\/g, '\\\\').replace(/'/g, "''")
  }
  return clean.replace(/'/g, "''")
}

function escJs(s) {
  return String(s ?? '')
    .replace(/\\/g, '\\\\')
    .replace(/'/g, "\\'")
    .replace(/\r/g, '\\r')
    .replace(/\n/g, '\\n')
    .replace(/\u2028/g, '\\u2028')
    .replace(/\u2029/g, '\\u2029')
}
