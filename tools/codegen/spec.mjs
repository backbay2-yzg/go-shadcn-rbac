/**
 * 规格解析、序列化、命名转换与严格校验（零外部依赖）。
 */

export const FIELD_TYPES = [
  'string',
  'text',
  'int',
  'bigint',
  'decimal',
  'bool',
  'date',
  'datetime',
  'dict',
  'ref',
]

export const QUERY_MODES = ['none', 'eq', 'like']

const SQL_RESERVED = new Set([
  'select', 'from', 'where', 'insert', 'update', 'delete', 'create', 'drop', 'alter',
  'table', 'index', 'order', 'group', 'by', 'limit', 'offset', 'join', 'user', 'role',
  'default', 'null', 'true', 'false', 'primary', 'key', 'values', 'set', 'and', 'or',
  'not', 'in', 'is', 'like', 'as', 'on', 'desc', 'asc', 'case', 'when', 'then', 'end',
  'check', 'constraint', 'foreign', 'references', 'unique', 'grant', 'revoke', 'union',
  'all', 'distinct', 'having', 'exists', 'between', 'into', 'like', 'type', 'status',
  'id', 'tenant_id', 'dept_id', 'created_by', 'created_at', 'updated_at', 'deleted_at',
  'parent_id', 'ancestors', 'sort',
])

const BUILTIN_COLUMNS = new Set([
  'id', 'tenant_id', 'dept_id', 'created_by', 'created_at', 'updated_at', 'deleted_at',
  'status', 'parent_id', 'ancestors', 'sort',
])

const UNIQUE_ALLOWED_TYPES = new Set(['string', 'int', 'bigint', 'dict', 'ref'])

const GO_RESERVED = new Set([
  'break', 'case', 'chan', 'const', 'continue', 'default', 'defer', 'else', 'fallthrough',
  'for', 'func', 'go', 'goto', 'if', 'import', 'interface', 'map', 'package', 'range',
  'return', 'select', 'struct', 'switch', 'type', 'var',
  'any', 'bool', 'byte', 'comparable', 'complex64', 'complex128', 'error', 'false',
  'float32', 'float64', 'int', 'int8', 'int16', 'int32', 'int64', 'iota', 'nil', 'rune',
  'string', 'true', 'uint', 'uint8', 'uint16', 'uint32', 'uint64', 'uintptr',
])

const JS_RESERVED = new Set([
  'arguments', 'await', 'break', 'case', 'catch', 'class', 'const', 'constructor',
  'continue', 'debugger', 'default', 'delete', 'do', 'else', 'enum', 'eval', 'export',
  'extends', 'false', 'finally', 'for', 'function', 'if', 'implements', 'import', 'in',
  'instanceof', 'interface', 'let', 'new', 'null', 'package', 'private', 'protected',
  'prototype', 'public', 'return', 'static', 'super', 'switch', 'this', 'throw', 'true',
  'try', 'typeof', 'undefined', 'var', 'void', 'while', 'with', 'yield', '__proto__',
])

const RESERVED_ENTITY_NAMES = new Set([
  'Base', 'SoftDelete', 'TenantScoped', 'Service', 'Handler', 'ListQuery', 'SaveRequest',
  'ID', 'Status', 'Error', 'Object', 'Function', 'Array', 'String', 'Number', 'Boolean',
  'Date', 'Promise', 'Record', 'Map', 'Set',
])

const RESERVED_GO_FIELD_NAMES = new Set([
  'Base', 'SoftDelete', 'TenantScoped', 'TableName', 'BeforeCreate', 'Children',
  'NodeID', 'NodeParentID', 'NodeSort', 'AddChild',
])

function isCodeReserved(name) {
  const lower = String(name || '').toLowerCase()
  return GO_RESERVED.has(lower) || JS_RESERVED.has(lower)
}

export function toSnake(str) {
  return String(str || '')
    .trim()
    .replace(/([a-z0-9])([A-Z])/g, '$1_$2')
    .replace(/[-\s]+/g, '_')
    .toLowerCase()
}

export function toCamel(str) {
  return toSnake(str).replace(/_([a-z0-9])/g, (_, c) => c.toUpperCase())
}

export function toPascal(str) {
  const c = toCamel(str)
  return c ? c[0].toUpperCase() + c.slice(1) : ''
}

export function toKebab(str) {
  return toSnake(str).replace(/_/g, '-')
}

function pluralizeSegment(seg) {
  if (!seg) return ''
  const lower = seg.toLowerCase()
  if (lower.endsWith('s') || lower.endsWith('x') || lower.endsWith('z') || lower.endsWith('ch') || lower.endsWith('sh')) {
    return `${seg}es`
  }
  if (lower.endsWith('y') && !/[aeiou]y$/.test(lower)) {
    return `${seg.slice(0, -1)}ies`
  }
  return `${seg}s`
}

export function pluralize(word) {
  const raw = String(word || '').trim()
  if (!raw) return ''
  const m = /^(.*?)([A-Za-z][a-z]*|[A-Z]+)$/.exec(raw)
  if (!m) return pluralizeSegment(raw)
  return `${m[1]}${pluralizeSegment(m[2])}`
}

/**
 * 将用户传入的原始 spec 补全默认值并标准化。
 */
export function normalizeSpec(raw, meta) {
  const mod = toSnake(raw.module || '')
  const entity = toPascal(raw.entity || mod)
  const parentDirId =
    raw.parentDirId === undefined || raw.parentDirId === null || raw.parentDirId === ''
      ? 0
      : Number(raw.parentDirId)
  let inferredDirKey = ''
  if (parentDirId > 0) {
    const matchedDir = meta?.dirs?.find((d) => d.id === parentDirId)
    if (matchedDir?.path) {
      inferredDirKey = matchedDir.path.replace(/^\/+/, '').split('/')[0] || ''
    } else if (parentDirId === 1000) {
      inferredDirKey = 'system'
    }
  }
  const dirKey = toSnake(raw.dirKey || inferredDirKey || mod)
  const template = raw.template === 'tree' ? 'tree' : 'single'
  const pluralSlug = toKebab(raw.plural || pluralize(toCamel(mod)))
  const permPrefix = String(raw.permPrefix || `${dirKey}:${toCamel(mod)}`).trim()
  const apiBase = String(raw.apiBase || `/${toKebab(dirKey)}/${pluralSlug}`).trim()
  const menuPath = String(raw.menuPath || `/${toKebab(dirKey)}/${pluralSlug}`).trim()
  const menuId =
    raw.menuId === undefined || raw.menuId === null || raw.menuId === ''
      ? 0
      : Number(raw.menuId)

  const fields = (Array.isArray(raw.fields) ? raw.fields : []).map((f) => {
    const name = toCamel(f.name || f.column || '')
    const column = toSnake(f.column || name)
    const type = FIELD_TYPES.includes(f.type) ? f.type : 'string'
    const hasRawLength = f.length !== undefined && f.length !== null && f.length !== ''
    const length = hasRawLength ? Number(f.length) : type === 'string' ? 128 : 0
    return {
      name,
      column,
      type,
      length,
      required: Boolean(f.required),
      unique: Boolean(f.unique),
      defaultValue: f.defaultValue ?? '',
      listVisible: f.listVisible !== false,
      queryMode: QUERY_MODES.includes(f.queryMode) ? f.queryMode : 'none',
      dictType: String(f.dictType || '').trim(),
      labelZh: String(f.labelZh || name).trim(),
      labelEn: String(f.labelEn || toPascal(name)).trim(),
    }
  })

  return {
    module: mod,
    entity,
    table: toSnake(raw.table || `biz_${mod}`),
    template,
    titleZh: String(raw.titleZh || entity).trim(),
    titleEn: String(raw.titleEn || entity).trim(),
    tenantScoped: raw.tenantScoped !== false,
    dataScope: raw.tenantScoped !== false && Boolean(raw.dataScope),
    hasStatus: raw.hasStatus !== false,
    platformOnly: raw.tenantScoped === false && Boolean(raw.platformOnly),
    feature: String(raw.feature || '').trim().toLowerCase(),
    parentDirId,
    dirKey,
    dirTitleZh: String(raw.dirTitleZh || raw.titleZh || entity).trim(),
    dirTitleEn: String(raw.dirTitleEn || raw.titleEn || entity).trim(),
    menuId,
    icon: String(raw.icon || 'Layers').trim(),
    permPrefix,
    apiBase,
    menuPath,
    fields,
  }
}

/**
 * 实时校验 spec；返回错误数组 { field, message }。
 */
export function validateSpec(raw, meta) {
  const s = normalizeSpec(raw, meta)
  const errors = []
  const pkg = s.module.replace(/[^a-z0-9]/g, '')

  if (!/^[a-z][a-z0-9_]{1,31}$/.test(s.module)) {
    errors.push({ field: 'module', message: 'Module name must match ^[a-z][a-z0-9_]{1,31}$' })
  } else if (isCodeReserved(s.module) || isCodeReserved(pkg)) {
    errors.push({ field: 'module', message: `Module name "${s.module}" is a reserved Go/JS keyword` })
  }
  if (!/^[A-Z][a-zA-Z0-9]{1,31}$/.test(s.entity)) {
    errors.push({ field: 'entity', message: 'Entity name must be PascalCase (e.g. Customer)' })
  } else if (isCodeReserved(s.entity) || RESERVED_ENTITY_NAMES.has(s.entity)) {
    errors.push({ field: 'entity', message: `Entity name "${s.entity}" is a reserved Go/JS identifier` })
  }
  if (!/^[a-z][a-z0-9_]{2,62}$/.test(s.table)) {
    errors.push({ field: 'table', message: 'Table name must match ^[a-z][a-z0-9_]{2,62}$' })
  }
  if (!/^[a-z][a-z0-9_]{1,31}$/.test(s.dirKey)) {
    errors.push({ field: 'dirKey', message: 'Directory key must match ^[a-z][a-z0-9_]{1,31}$' })
  }
  if (!/^[a-z][a-z0-9_-]*(?::[a-zA-Z][a-zA-Z0-9_-]*)+$/.test(s.permPrefix)) {
    errors.push({ field: 'permPrefix', message: 'Permission prefix must follow domain:resource format' })
  }
  if (s.feature && !/^[a-z][a-z0-9-]{1,31}$/.test(s.feature)) {
    errors.push({ field: 'feature', message: 'Feature flag must match ^[a-z][a-z0-9-]{1,31}$' })
  }
  if (
    !/^\/[a-z0-9][a-z0-9/_-]{1,95}$/.test(s.apiBase) ||
    s.apiBase.includes('..') ||
    s.apiBase.includes('//') ||
    s.apiBase.endsWith('/')
  ) {
    errors.push({
      field: 'apiBase',
      message: 'API base path must match ^/[a-z0-9][a-z0-9/_-]{1,95}$ without .. or trailing /',
    })
  }
  if (
    !/^\/[a-z0-9][a-z0-9/_-]{1,95}$/.test(s.menuPath) ||
    s.menuPath.includes('..') ||
    s.menuPath.includes('//') ||
    s.menuPath.endsWith('/')
  ) {
    errors.push({
      field: 'menuPath',
      message: 'Menu path must match ^/[a-z0-9][a-z0-9/_-]{1,95}$ without .. or trailing /',
    })
  }
  if (!Number.isInteger(s.parentDirId) || s.parentDirId < 0) {
    errors.push({ field: 'parentDirId', message: 'parentDirId must be 0 or a positive integer' })
  }
  if (s.menuId !== 0 && (!Number.isInteger(s.menuId) || s.menuId < 10000)) {
    errors.push({
      field: 'menuId',
      message: 'Explicit menuId must be an integer >= 10000 (1000..9999 is reserved for base modules)',
    })
  }
  if (meta) {
    if (s.parentDirId > 0) {
      if (!(meta.dirs || []).some((d) => d.id === s.parentDirId)) {
        errors.push({
          field: 'parentDirId',
          message: `Parent directory ID ${s.parentDirId} does not exist in sys_permission`,
        })
      }
    } else if (s.parentDirId === 0) {
      const newDirPath = `/${toKebab(s.dirKey)}`
      if (
        (meta.existingMenuPaths || []).includes(newDirPath) ||
        (meta.dirs || []).some((d) => d.path === newDirPath)
      ) {
        errors.push({
          field: 'dirKey',
          message: `Directory path "${newDirPath}" already exists in sys_permission`,
        })
      }
    }
    if (Number.isInteger(s.menuId) && s.menuId >= 10000) {
      const occupied = new Set(meta.occupiedPermIds || [])
      const block = [s.menuId, s.menuId + 1, s.menuId + 2, s.menuId + 3, s.menuId + 4]
      const taken = block.filter((id) => occupied.has(id))
      if (taken.length > 0) {
        errors.push({
          field: 'menuId',
          message: `Menu/button permission IDs already occupied: ${taken.join(', ')}`,
        })
      }
    }
    if ((meta.existingTables || []).includes(s.table)) {
      errors.push({ field: 'table', message: `Table "${s.table}" already exists in migrations` })
    }
    if (pkg && (meta.existingGoModules || []).includes(pkg)) {
      errors.push({
        field: 'module',
        message: `Go module package "${pkg}" already exists in backends/go/internal/module`,
      })
    }
    const existingLocales = new Set(meta.existingLocaleKeys || [])
    for (const lk of [s.module, `menu.${s.module}`, `perm.${s.module}`]) {
      if (existingLocales.has(lk)) {
        errors.push({
          field: 'module',
          message: `Locale key "${lk}" already exists in web/src/i18n/locales/zh-CN.ts`,
        })
      }
    }
    for (const apiPath of [s.apiBase, `${s.apiBase}/{id}`]) {
      if ((meta.existingApiPaths || []).includes(apiPath)) {
        errors.push({ field: 'apiBase', message: `API path "${apiPath}" already exists in openapi.yaml` })
      }
    }
    if ((meta.existingMenuPaths || []).includes(s.menuPath)) {
      errors.push({ field: 'menuPath', message: `Menu path "${s.menuPath}" already exists in sys_permission` })
    }
    if ((meta.existingRoutePaths || []).includes(s.menuPath)) {
      errors.push({
        field: 'menuPath',
        message: `Route "${s.menuPath}" already exists in web/src/routes/_authenticated`,
      })
    }
    const entityPlural = toPascal(pluralize(s.entity))
    const opIds = [
      `list${entityPlural}`,
      `get${s.entity}`,
      `create${s.entity}`,
      `update${s.entity}`,
      `delete${s.entity}`,
    ]
    for (const opId of opIds) {
      if ((meta.existingOperationIds || []).includes(opId)) {
        errors.push({ field: 'entity', message: `OperationId "${opId}" already exists in openapi.yaml` })
      }
    }
    const permCodes = [
      `${s.permPrefix}:list`,
      `${s.permPrefix}:query`,
      `${s.permPrefix}:create`,
      `${s.permPrefix}:update`,
      `${s.permPrefix}:delete`,
    ]
    for (const pc of permCodes) {
      if ((meta.existingPermCodes || []).includes(pc)) {
        errors.push({ field: 'permPrefix', message: `Permission code "${pc}" already exists` })
      }
    }
    if ((meta.icons || []).length > 0 && !meta.icons.includes(s.icon)) {
      errors.push({ field: 'icon', message: `Icon "${s.icon}" is not registered in web/src/lib/icons.ts` })
    }
  }

  if (s.fields.length === 0) {
    errors.push({ field: 'fields', message: 'At least one business field is required' })
  }
  const seenNames = new Set()
  const seenCols = new Set()
  for (let i = 0; i < s.fields.length; i++) {
    const f = s.fields[i]
    if (!/^[a-z][a-zA-Z0-9]{0,47}$/.test(f.name)) {
      errors.push({ field: `fields.${i}.name`, message: `Field #${i + 1} name "${f.name}" must be camelCase` })
    } else if (isCodeReserved(f.name) || RESERVED_GO_FIELD_NAMES.has(toPascal(f.name))) {
      errors.push({
        field: `fields.${i}.name`,
        message: `Field "${f.name}" is a reserved Go/JS identifier`,
      })
    }
    if (seenNames.has(f.name)) {
      errors.push({ field: `fields.${i}.name`, message: `Duplicate field name "${f.name}"` })
    }
    seenNames.add(f.name)
    if (seenCols.has(f.column)) {
      errors.push({ field: `fields.${i}.column`, message: `Duplicate column "${f.column}"` })
    }
    seenCols.add(f.column)
    if (BUILTIN_COLUMNS.has(f.column)) {
      errors.push({ field: `fields.${i}.name`, message: `Column "${f.column}" is managed automatically by base template` })
    } else if (SQL_RESERVED.has(f.column)) {
      errors.push({ field: `fields.${i}.name`, message: `Column "${f.column}" is a reserved SQL keyword` })
    }
    if (f.type === 'string') {
      if (!Number.isInteger(f.length) || f.length < 1 || f.length > 4096) {
        errors.push({
          field: `fields.${i}.length`,
          message: `Field "${f.name}" length must be an integer between 1 and 4096`,
        })
      }
    } else if (f.length !== 0 && (!Number.isInteger(f.length) || f.length < 1 || f.length > 4096)) {
      errors.push({
        field: `fields.${i}.length`,
        message: `Field "${f.name}" length must be an integer between 1 and 4096`,
      })
    }
    if (f.type === 'int' && f.defaultValue !== '' && f.defaultValue !== undefined && f.defaultValue !== null) {
      const rawDef = String(f.defaultValue).trim()
      if (rawDef !== '') {
        const num = Number(rawDef)
        if (!/^-?\d+$/.test(rawDef) || !Number.isSafeInteger(num) || num < -2147483648 || num > 2147483647) {
          errors.push({
            field: `fields.${i}.defaultValue`,
            message: `Field "${f.name}" defaultValue "${rawDef}" must be a 32-bit integer`,
          })
        }
      }
    }
    if (
      (f.type === 'string' || f.type === 'dict') &&
      f.length > 0 &&
      f.defaultValue !== '' &&
      f.defaultValue !== undefined &&
      f.defaultValue !== null
    ) {
      const defLen = Array.from(String(f.defaultValue)).length
      if (defLen > f.length) {
        errors.push({
          field: `fields.${i}.defaultValue`,
          message: `Field "${f.name}" defaultValue length (${defLen}) exceeds column length (${f.length})`,
        })
      }
    }
    if (f.unique) {
      if (!UNIQUE_ALLOWED_TYPES.has(f.type)) {
        errors.push({
          field: `fields.${i}.unique`,
          message: `Field "${f.name}" of type "${f.type}" cannot be unique (allowed: string, int, bigint, dict, ref)`,
        })
      }
      if (!f.required) {
        errors.push({
          field: `fields.${i}.unique`,
          message: `Unique field "${f.name}" must also be required`,
        })
      }
    }
    if (f.type === 'dict') {
      if (!f.dictType) {
        errors.push({ field: `fields.${i}.dictType`, message: `Field "${f.name}" of type dict requires dictType` })
      } else if (!/^[a-z][a-z0-9_]{1,63}$/.test(f.dictType)) {
        errors.push({
          field: `fields.${i}.dictType`,
          message: `Field "${f.name}" dictType "${f.dictType}" must match ^[a-z][a-z0-9_]{1,63}$`,
        })
      }
    }
  }

  if (s.template === 'tree' && !s.fields.some((f) => f.name === 'name')) {
    errors.push({ field: 'fields', message: 'Tree template requires a string field named "name"' })
  }

  return { valid: errors.length === 0, errors, spec: s }
}

/**
 * 将标准化 spec 序列化为可读 YAML（提交到 codegen/specs/<module>.yaml）。
 */
export function stringifySpecYaml(spec) {
  const s = normalizeSpec(spec)
  const lines = [
    `module: ${s.module}`,
    `entity: ${s.entity}`,
    `table: ${s.table}`,
    `template: ${s.template}`,
    `titleZh: ${yamlStr(s.titleZh)}`,
    `titleEn: ${yamlStr(s.titleEn)}`,
    `tenantScoped: ${s.tenantScoped}`,
    `dataScope: ${s.dataScope}`,
    `hasStatus: ${s.hasStatus}`,
    `platformOnly: ${s.platformOnly}`,
    `feature: ${yamlStr(s.feature)}`,
    `parentDirId: ${s.parentDirId}`,
    `dirKey: ${s.dirKey}`,
    `dirTitleZh: ${yamlStr(s.dirTitleZh)}`,
    `dirTitleEn: ${yamlStr(s.dirTitleEn)}`,
    `menuId: ${s.menuId}`,
    `icon: ${s.icon}`,
    `permPrefix: ${s.permPrefix}`,
    `apiBase: ${s.apiBase}`,
    `menuPath: ${s.menuPath}`,
    `fields:`,
  ]
  for (const f of s.fields) {
    lines.push(`  - name: ${f.name}`)
    lines.push(`    column: ${f.column}`)
    lines.push(`    type: ${f.type}`)
    if (f.length) lines.push(`    length: ${f.length}`)
    lines.push(`    required: ${f.required}`)
    lines.push(`    unique: ${f.unique}`)
    if (f.defaultValue !== '') lines.push(`    defaultValue: ${yamlStr(String(f.defaultValue))}`)
    lines.push(`    listVisible: ${f.listVisible}`)
    lines.push(`    queryMode: ${f.queryMode}`)
    if (f.dictType) lines.push(`    dictType: ${f.dictType}`)
    lines.push(`    labelZh: ${yamlStr(f.labelZh)}`)
    lines.push(`    labelEn: ${yamlStr(f.labelEn)}`)
  }
  return `${lines.join('\n')}\n`
}

/**
 * 解析 module.yaml 规格文件（支持顶层标量键 + `fields:` 对象列表）。
 */
export function parseSpecYaml(text) {
  const obj = { fields: [] }
  let inFields = false
  let cur = null
  for (const rawLine of String(text || '').split(/\r?\n/)) {
    const trimmed = rawLine.trim()
    if (!trimmed || trimmed.startsWith('#')) continue
    if (!rawLine.startsWith(' ')) {
      inFields = false
      const idx = trimmed.indexOf(':')
      if (idx === -1) continue
      const k = trimmed.slice(0, idx).trim()
      const v = trimmed.slice(idx + 1).trim()
      if (k === 'fields') {
        inFields = true
        continue
      }
      obj[k] = parseScalar(v)
      continue
    }
    if (inFields) {
      if (trimmed.startsWith('- ')) {
        cur = {}
        obj.fields.push(cur)
        const rest = trimmed.slice(2).trim()
        const idx = rest.indexOf(':')
        if (idx !== -1) cur[rest.slice(0, idx).trim()] = parseScalar(rest.slice(idx + 1).trim())
      } else if (cur) {
        const idx = trimmed.indexOf(':')
        if (idx !== -1) cur[trimmed.slice(0, idx).trim()] = parseScalar(trimmed.slice(idx + 1).trim())
      }
    }
  }
  return obj
}

function parseScalar(v) {
  if (v === 'true') return true
  if (v === 'false') return false
  if (v === '""' || v === "''") return ''
  if (/^-?\d+$/.test(v)) return Number(v)
  if (v.startsWith('"') && v.endsWith('"') && v.length >= 2) {
    try {
      return JSON.parse(v)
    } catch {
      return v.slice(1, -1).replace(/\\"/g, '"')
    }
  }
  if (v.startsWith("'") && v.endsWith("'") && v.length >= 2) {
    return v.slice(1, -1).replace(/''/g, "'")
  }
  return v
}

function yamlStr(s) {
  return JSON.stringify(String(s ?? ''))
}
