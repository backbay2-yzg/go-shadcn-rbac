#!/usr/bin/env node
/**
 * RBAC Base Static Preflight Inspector (zero-dependency Node 22+ ESM, cross-platform).
 *
 * Usage:
 *   node .agents/skills/rbac-verify/scripts/preflight.mjs [--json] [--strict]
 *
 * Checks:
 *   (a) PostgreSQL vs MySQL migration filename parity, .up.sql/.down.sql pairing, 6-digit naming,
 *       duplicate numeric versions, and next 6-digit migration version number (e.g. 000003).
 *   (b) Occupied sys_permission IDs & domain blocks parsed sequentially across both
 *       db/migrations/{postgres,mysql}/*.up.sql (accounting for DELETE & ON CONFLICT/DUPLICATE KEY
 *       upserts and cross-dialect ID parity), plus next suggested 10000+ business block.
 *   (c) Git working-tree drift between contracts/openapi.yaml and web/src/api/schema.d.ts
 *       (handling metadata-only contract edits where pnpm gen:api touches mtime without diff).
 *   (d) Active unarchived iteration folders in docs/changes/ and unchecked `- [ ]` task counts.
 *   (e) Non-comment `.Table(` calls (including multiline Go chains) across
 *       backends/go/internal/<pkg>/*.go (excluding *_test.go) that bypass GORM tenant_id callbacks.
 *
 * Exit codes:
 *   - Default : 0 (diagnostic mode; prints structured status `clean` | `warn` | `drift`)
 *   - --strict: 1 when hard parity/drift errors exist (`status === 'drift'`), 0 when clean or warning-only.
 */

import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const args = new Set(process.argv.slice(2));
const jsonMode = args.has('--json');
const strictMode = args.has('--strict');

if (args.has('--help') || args.has('-h')) {
  console.log(
    'Usage: node .agents/skills/rbac-verify/scripts/preflight.mjs [--json] [--strict]\n' +
      '  --json    Emit machine-readable JSON summary\n' +
      '  --strict  Exit with code 1 if hard parity or contract drift errors are detected'
  );
  process.exit(0);
}

const scriptDir = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(scriptDir, '../../../..');

// ---------------------------------------------------------------------------
// (a) Migrations parity, .up.sql/.down.sql pairing & next 6-digit version
// ---------------------------------------------------------------------------
function listSqlFiles(dirPath) {
  if (!fs.existsSync(dirPath)) return [];
  return fs
    .readdirSync(dirPath, { withFileTypes: true })
    .filter((e) => e.isFile() && e.name.endsWith('.sql'))
    .map((e) => e.name)
    .sort();
}

function analyzeDialectMigrations(files) {
  const groups = new Map();
  const byNumericVersion = new Map();
  const invalidNames = [];

  for (const file of files) {
    const m = /^(\d{6,})_([a-zA-Z0-9_-]+)\.(up|down)\.sql$/.exec(file);
    if (!m) {
      invalidNames.push(file);
      continue;
    }
    const [, version, slug, direction] = m;
    const base = `${version}_${slug}`;
    const pair = groups.get(base) || { version, slug, up: false, down: false };
    pair[direction] = true;
    groups.set(base, pair);

    const numKey = BigInt(version).toString();
    const entry = byNumericVersion.get(numKey) || {
      version: version.padStart(6, '0'),
      bases: new Set(),
    };
    entry.bases.add(base);
    byNumericVersion.set(numKey, entry);
  }

  const unpaired = [];
  for (const [base, pair] of groups.entries()) {
    if (!pair.up || !pair.down) {
      unpaired.push({
        base,
        missing: !pair.up ? `${base}.up.sql` : `${base}.down.sql`,
      });
    }
  }

  const duplicateVersions = [];
  for (const { version, bases } of byNumericVersion.values()) {
    if (bases.size > 1) {
      duplicateVersions.push({ version, bases: [...bases].sort() });
    }
  }

  return { groups, invalidNames, unpaired, duplicateVersions };
}

function checkMigrations(root) {
  const pgDir = path.join(root, 'db', 'migrations', 'postgres');
  const myDir = path.join(root, 'db', 'migrations', 'mysql');
  const pgFiles = listSqlFiles(pgDir);
  const myFiles = listSqlFiles(myDir);

  const pgSet = new Set(pgFiles);
  const mySet = new Set(myFiles);
  const onlyInPostgres = pgFiles.filter((f) => !mySet.has(f));
  const onlyInMysql = myFiles.filter((f) => !pgSet.has(f));

  const pgAnalysis = analyzeDialectMigrations(pgFiles);
  const myAnalysis = analyzeDialectMigrations(myFiles);

  let maxVersion = 0;
  for (const file of [...pgFiles, ...myFiles]) {
    const m = /^(\d+)_/.exec(file);
    if (m) {
      const num = Number.parseInt(m[1], 10);
      if (Number.isFinite(num) && num > maxVersion) {
        maxVersion = num;
      }
    }
  }
  const nextMigrationNumber = String(maxVersion + 1).padStart(6, '0');

  const parityOk = pgFiles.length > 0 && onlyInPostgres.length === 0 && onlyInMysql.length === 0;
  const pairingOk =
    pgAnalysis.invalidNames.length === 0 &&
    myAnalysis.invalidNames.length === 0 &&
    pgAnalysis.unpaired.length === 0 &&
    myAnalysis.unpaired.length === 0 &&
    pgAnalysis.duplicateVersions.length === 0 &&
    myAnalysis.duplicateVersions.length === 0;

  return {
    ok: parityOk && pairingOk,
    parityOk,
    pairingOk,
    postgresCount: pgFiles.length,
    mysqlCount: myFiles.length,
    onlyInPostgres,
    onlyInMysql,
    invalidNames: [...new Set([...pgAnalysis.invalidNames, ...myAnalysis.invalidNames])],
    unpairedInPostgres: pgAnalysis.unpaired,
    unpairedInMysql: myAnalysis.unpaired,
    duplicateVersionsInPostgres: pgAnalysis.duplicateVersions,
    duplicateVersionsInMysql: myAnalysis.duplicateVersions,
    nextMigrationNumber,
  };
}

// ---------------------------------------------------------------------------
// (b) Occupied sys_permission IDs & next suggested 10000+ block (1000..9999 reserved for base)
// ---------------------------------------------------------------------------
function splitSqlTopLevelStatements(sql, dialect = 'postgres') {
  const statements = [];
  let cur = '';
  let i = 0;
  const n = sql.length;

  while (i < n) {
    const ch = sql[i];
    const next = sql[i + 1];

    if (ch === '-' && next === '-') {
      i += 2;
      while (i < n && sql[i] !== '\n') i++;
      cur += ' ';
      continue;
    }
    if (ch === '/' && next === '*') {
      i += 2;
      while (i < n && !(sql[i] === '*' && sql[i + 1] === '/')) i++;
      i += 2;
      cur += ' ';
      continue;
    }
    // PostgreSQL dollar-quoted blocks: $$...$$ or $tag$...$tag$
    if (dialect === 'postgres' && ch === '$') {
      const dm = /^\$([a-zA-Z_][a-zA-Z0-9_]*)?\$/.exec(sql.slice(i));
      if (dm) {
        const tag = dm[0];
        cur += tag;
        i += tag.length;
        const closeIdx = sql.indexOf(tag, i);
        if (closeIdx === -1) {
          cur += sql.slice(i);
          i = n;
        } else {
          cur += sql.slice(i, closeIdx + tag.length);
          i = closeIdx + tag.length;
        }
        continue;
      }
    }
    if (ch === "'") {
      const prev = i > 0 ? sql[i - 1] : '';
      const allowBackslash = dialect === 'mysql' || prev === 'E' || prev === 'e';
      cur += ch;
      i++;
      while (i < n) {
        if (allowBackslash && sql[i] === '\\' && i + 1 < n) {
          cur += sql[i] + sql[i + 1];
          i += 2;
          continue;
        }
        cur += sql[i];
        if (sql[i] === "'" && sql[i + 1] === "'") {
          cur += sql[i + 1];
          i += 2;
          continue;
        }
        if (sql[i] === "'") {
          i++;
          break;
        }
        i++;
      }
      continue;
    }
    if (ch === '"' || ch === '`') {
      const quote = ch;
      cur += ch;
      i++;
      while (i < n) {
        cur += sql[i];
        if (sql[i] === quote && sql[i + 1] === quote) {
          cur += sql[i + 1];
          i += 2;
          continue;
        }
        if (sql[i] === quote) {
          i++;
          break;
        }
        i++;
      }
      continue;
    }
    if (ch === ';') {
      if (cur.trim()) statements.push(cur.trim());
      cur = '';
      i++;
      continue;
    }
    cur += ch;
    i++;
  }
  if (cur.trim()) statements.push(cur.trim());
  return statements;
}

function parseValuesTuples(valuesSql, dialect = 'postgres') {
  const tuples = [];
  let i = 0;
  const n = valuesSql.length;

  while (i < n) {
    while (i < n && /\s/.test(valuesSql[i])) i++;
    if (i >= n || valuesSql[i] !== '(') break;

    let depth = 0;
    let field = '';
    const fields = [];

    while (i < n) {
      const ch = valuesSql[i];
      if (ch === "'") {
        const prev = i > 0 ? valuesSql[i - 1] : '';
        const allowBackslash = dialect === 'mysql' || prev === 'E' || prev === 'e';
        field += ch;
        i++;
        while (i < n) {
          if (allowBackslash && valuesSql[i] === '\\' && i + 1 < n) {
            field += valuesSql[i] + valuesSql[i + 1];
            i += 2;
            continue;
          }
          field += valuesSql[i];
          if (valuesSql[i] === "'" && valuesSql[i + 1] === "'") {
            field += valuesSql[i + 1];
            i += 2;
            continue;
          }
          if (valuesSql[i] === "'") {
            i++;
            break;
          }
          i++;
        }
        continue;
      }
      if (ch === '"' || ch === '`') {
        const quote = ch;
        field += ch;
        i++;
        while (i < n) {
          field += valuesSql[i];
          if (valuesSql[i] === quote && valuesSql[i + 1] === quote) {
            field += valuesSql[i + 1];
            i += 2;
            continue;
          }
          if (valuesSql[i] === quote) {
            i++;
            break;
          }
          i++;
        }
        continue;
      }
      if (ch === '(') {
        if (depth > 0) field += ch;
        depth++;
        i++;
        continue;
      }
      if (ch === ')') {
        depth--;
        if (depth === 0) {
          fields.push(field.trim());
          i++;
          break;
        }
        field += ch;
        i++;
        continue;
      }
      if (ch === ',' && depth === 1) {
        fields.push(field.trim());
        field = '';
        i++;
        continue;
      }
      field += ch;
      i++;
    }

    tuples.push(fields);
    while (i < n && /\s/.test(valuesSql[i])) i++;
    if (valuesSql[i] === ',') {
      i++;
      continue;
    }
    break;
  }

  return {
    tuples,
    rest: valuesSql.slice(i).trim(),
  };
}

function applyPermissionDeleteWhere(liveMap, whereSql) {
  let matched = false;

  const betweenRe = /\b[`"]?id[`"]?\s+BETWEEN\s+(\d+)\s+AND\s+(\d+)/gi;
  let m;
  while ((m = betweenRe.exec(whereSql)) !== null) {
    matched = true;
    const lo = Number.parseInt(m[1], 10);
    const hi = Number.parseInt(m[2], 10);
    for (const id of [...liveMap.keys()]) {
      if (id >= lo && id <= hi) liveMap.delete(id);
    }
  }

  const rangeRe = /\b[`"]?id[`"]?\s*>=\s*(\d+)\s+AND\s+[`"]?id[`"]?\s*<=\s*(\d+)/gi;
  while ((m = rangeRe.exec(whereSql)) !== null) {
    matched = true;
    const lo = Number.parseInt(m[1], 10);
    const hi = Number.parseInt(m[2], 10);
    for (const id of [...liveMap.keys()]) {
      if (id >= lo && id <= hi) liveMap.delete(id);
    }
  }

  const inRe = /\b[`"]?id[`"]?\s+IN\s*\(([^)]+)\)/gi;
  while ((m = inRe.exec(whereSql)) !== null) {
    matched = true;
    for (const tok of m[1].split(',')) {
      const t = tok.trim();
      if (/^\d+$/.test(t)) {
        liveMap.delete(Number.parseInt(t, 10));
      }
    }
  }

  if (!matched) {
    const eqRe = /\b[`"]?id[`"]?\s*=\s*(\d+)\b/gi;
    while ((m = eqRe.exec(whereSql)) !== null) {
      liveMap.delete(Number.parseInt(m[1], 10));
    }
  }
}

function collectDialectPermissionIds(dirPath, dialect) {
  const upFiles = listSqlFiles(dirPath).filter((f) => f.endsWith('.up.sql'));
  const live = new Map();
  const duplicateIds = [];

  for (const file of upFiles) {
    const sql = fs.readFileSync(path.join(dirPath, file), 'utf8');
    const statements = splitSqlTopLevelStatements(sql, dialect);
    for (const stmt of statements) {
      const delMatch =
        /^DELETE\s+FROM\s+(?:[a-zA-Z0-9_"`]+\.)?[`"]?sys_permission[`"]?\s+WHERE\s+([\s\S]+)$/i.exec(
          stmt
        );
      if (delMatch) {
        applyPermissionDeleteWhere(live, delMatch[1]);
        continue;
      }

      const insMatch =
        /^INSERT\s+(?:IGNORE\s+)?INTO\s+(?:[a-zA-Z0-9_"`]+\.)?[`"]?sys_permission[`"]?\s*(?:\(([^)]+)\))?\s*VALUES\s*([\s\S]+)$/i.exec(
          stmt
        );
      if (!insMatch) continue;

      let idIdx = 0;
      if (insMatch[1]) {
        const cols = insMatch[1]
          .split(',')
          .map((c) => c.trim().replace(/^["`]|["`]$/g, '').toLowerCase());
        idIdx = cols.indexOf('id');
        if (idIdx === -1) continue;
      }

      const { tuples, rest } = parseValuesTuples(insMatch[2], dialect);
      const isUpsert =
        /^INSERT\s+IGNORE\b/i.test(stmt) ||
        /\bON\s+(?:CONFLICT|DUPLICATE\s+KEY)\b/i.test(rest);

      for (const fields of tuples) {
        const raw = fields[idIdx] || '';
        if (!/^\d+$/.test(raw)) continue;
        const id = Number.parseInt(raw, 10);
        if (live.has(id)) {
          if (!isUpsert) {
            duplicateIds.push({ dialect, id, files: [live.get(id), file] });
          } else {
            live.set(id, file);
          }
        } else {
          live.set(id, file);
        }
      }
    }
  }

  return { live, duplicateIds };
}

function formatContiguousRanges(sortedIds) {
  if (sortedIds.length === 0) return [];
  const ranges = [];
  let start = sortedIds[0];
  let prev = sortedIds[0];

  for (let i = 1; i < sortedIds.length; i++) {
    const id = sortedIds[i];
    if (id === prev + 1) {
      prev = id;
    } else {
      ranges.push(start === prev ? `${start}` : `${start}..${prev}`);
      start = id;
      prev = id;
    }
  }
  ranges.push(start === prev ? `${start}` : `${start}..${prev}`);
  return ranges;
}

function checkPermissionIds(root) {
  const pgDir = path.join(root, 'db', 'migrations', 'postgres');
  const myDir = path.join(root, 'db', 'migrations', 'mysql');

  const pg = collectDialectPermissionIds(pgDir, 'postgres');
  const hasMysqlDir = fs.existsSync(myDir);
  const my = hasMysqlDir
    ? collectDialectPermissionIds(myDir, 'mysql')
    : { live: new Map(pg.live), duplicateIds: [] };

  const pgIds = [...pg.live.keys()].sort((a, b) => a - b);
  const myIds = [...my.live.keys()].sort((a, b) => a - b);
  const pgSet = new Set(pgIds);
  const mySet = new Set(myIds);
  const onlyInPostgres = hasMysqlDir ? pgIds.filter((id) => !mySet.has(id)) : [];
  const onlyInMysql = hasMysqlDir ? myIds.filter((id) => !pgSet.has(id)) : [];
  const dialectParityOk = onlyInPostgres.length === 0 && onlyInMysql.length === 0;

  const duplicateIds = [...pg.duplicateIds, ...my.duplicateIds];
  const sortedIds = pgIds;

  const domainMap = new Map();
  for (const id of sortedIds) {
    const bucket = id >= 1000 ? Math.floor(id / 1000) * 1000 : 0;
    const list = domainMap.get(bucket) || [];
    list.push(id);
    domainMap.set(bucket, list);
  }

  const domainBlocks = [];
  for (const [block, ids] of [...domainMap.entries()].sort((a, b) => a[0] - b[0])) {
    const min = ids[0];
    const max = ids[ids.length - 1];
    domainBlocks.push({
      block,
      range: min === max ? `${min}` : `${min}..${max}`,
      count: ids.length,
      subRanges: formatContiguousRanges(ids),
    });
  }

  const bizIds = sortedIds.filter((id) => id >= 10000);
  const nextHundredBlock =
    bizIds.length === 0 ? 10000 : (Math.floor(bizIds[bizIds.length - 1] / 100) + 1) * 100;
  const nextThousandBlock =
    bizIds.length === 0 ? 10000 : (Math.floor(bizIds[bizIds.length - 1] / 1000) + 1) * 1000;

  return {
    ok: duplicateIds.length === 0 && dialectParityOk,
    dialectParityOk,
    onlyInPostgres,
    onlyInMysql,
    totalCount: sortedIds.length,
    domainBlocks,
    contiguousRanges: formatContiguousRanges(sortedIds),
    duplicateIds,
    nextSuggestedHundredBlock: nextHundredBlock,
    nextSuggestedThousandBlock: nextThousandBlock,
    recommendation:
      bizIds.length === 0
        ? '10000 (use 10000 for first business dir + 10100..10199 for its first menu/buttons, or 10000..10099 for standalone)'
        : `next hundred block ${nextHundredBlock} (within current domain) or next thousand block ${nextThousandBlock} (new top-level dir)`,
  };
}

// ---------------------------------------------------------------------------
// (c) OpenAPI contract vs web/src/api/schema.d.ts git-dirty drift
// ---------------------------------------------------------------------------
function checkContractSync(root) {
  const openapiRel = 'contracts/openapi.yaml';
  const schemaRel = 'web/src/api/schema.d.ts';
  const openapiPath = path.join(root, openapiRel);
  const schemaPath = path.join(root, schemaRel);

  const openapiExists = fs.existsSync(openapiPath);
  const schemaExists = fs.existsSync(schemaPath);

  if (!openapiExists || !schemaExists) {
    return {
      ok: false,
      gitAvailable: false,
      openapiDirty: false,
      schemaDirty: false,
      drifted: true,
      reason: !openapiExists
        ? 'Missing contracts/openapi.yaml'
        : 'Missing web/src/api/schema.d.ts (run: cd web && pnpm gen:api)',
    };
  }

  let stdout = '';
  try {
    stdout = execFileSync(
      'git',
      [
        '-C',
        root,
        '-c',
        'core.quotepath=false',
        'status',
        '--porcelain=v1',
        '-z',
        '-uall',
        '--',
        openapiRel,
        schemaRel,
      ],
      {
        encoding: 'utf8',
        timeout: 3000,
        windowsHide: true,
        stdio: ['ignore', 'pipe', 'ignore'],
      }
    );
  } catch {
    return {
      ok: true,
      gitAvailable: false,
      openapiDirty: false,
      schemaDirty: false,
      drifted: false,
      reason: 'git status unavailable; skipped working-tree drift comparison',
    };
  }

  const tokens = stdout.split('\0');
  let openapiDirty = false;
  let schemaDirty = false;
  for (let i = 0; i < tokens.length; i++) {
    const entry = tokens[i];
    if (entry.length < 4) continue;
    const status = entry.slice(0, 2);
    const filePath = entry.slice(3).replace(/\\/g, '/');
    if (status[0] === 'R' || status[0] === 'C') i++;
    if (!status.trim() || status === '!!') continue;
    if (filePath === openapiRel || filePath.endsWith(`/${openapiRel}`)) openapiDirty = true;
    if (filePath === schemaRel || filePath.endsWith(`/${schemaRel}`)) schemaDirty = true;
  }

  if (!openapiDirty) {
    return {
      ok: true,
      gitAvailable: true,
      openapiDirty: false,
      schemaDirty,
      drifted: false,
      reason: 'contracts/openapi.yaml is clean in git',
    };
  }

  const openapiStat = fs.statSync(openapiPath);
  const schemaStat = fs.statSync(schemaPath);

  if (!schemaDirty) {
    if (openapiStat.mtimeMs > schemaStat.mtimeMs) {
      return {
        ok: false,
        gitAvailable: true,
        openapiDirty: true,
        schemaDirty: false,
        drifted: true,
        reason:
          'contracts/openapi.yaml is modified/untracked in git, while web/src/api/schema.d.ts has not been regenerated (run: cd web && pnpm gen:api)',
      };
    }
    return {
      ok: true,
      gitAvailable: true,
      openapiDirty: true,
      schemaDirty: false,
      drifted: false,
      reason:
        'contracts/openapi.yaml is modified and web/src/api/schema.d.ts was regenerated (no schema type diff)',
    };
  }

  if (openapiStat.mtimeMs > schemaStat.mtimeMs + 1000) {
    return {
      ok: false,
      gitAvailable: true,
      openapiDirty: true,
      schemaDirty: true,
      drifted: true,
      reason:
        'contracts/openapi.yaml is newer than web/src/api/schema.d.ts by >1s (re-run: cd web && pnpm gen:api)',
    };
  }

  return {
    ok: true,
    gitAvailable: true,
    openapiDirty: true,
    schemaDirty: true,
    drifted: false,
    reason: 'Both contracts/openapi.yaml and web/src/api/schema.d.ts are updated and synced',
  };
}

// ---------------------------------------------------------------------------
// (d) Active unarchived changes in docs/changes/
// ---------------------------------------------------------------------------
function checkActiveChanges(root) {
  const changesDir = path.join(root, 'docs', 'changes');
  if (!fs.existsSync(changesDir)) {
    return {
      directoryExists: false,
      activeCount: 0,
      items: [],
    };
  }

  const entries = fs.readdirSync(changesDir, { withFileTypes: true });
  const items = [];

  for (const entry of entries) {
    if (!entry.isDirectory()) continue;
    if (entry.name === 'archive' || entry.name.startsWith('.')) continue;

    const dirPath = path.join(changesDir, entry.name);
    const mdFiles = fs
      .readdirSync(dirPath, { withFileTypes: true })
      .filter((e) => e.isFile() && e.name.endsWith('.md'))
      .map((e) => e.name)
      .sort();

    const tier =
      mdFiles.includes('tasks.md') || mdFiles.includes('proposal.md') || mdFiles.includes('design.md')
        ? 'L'
        : mdFiles.includes('plan.md')
          ? 'M'
          : 'unknown';

    let uncheckedTasks = 0;
    let completedTasks = 0;
    for (const taskFile of ['plan.md', 'tasks.md']) {
      if (!mdFiles.includes(taskFile)) continue;
      const lines = fs.readFileSync(path.join(dirPath, taskFile), 'utf8').split(/\r?\n/);
      for (const line of lines) {
        if (/^\s*[-*]\s+\[\s\]\s+/.test(line)) {
          uncheckedTasks++;
        } else if (/^\s*[-*]\s+\[[xX]\]\s+/.test(line)) {
          completedTasks++;
        }
      }
    }

    items.push({
      name: entry.name,
      tier,
      files: mdFiles,
      uncheckedTasks,
      completedTasks,
      totalTasks: uncheckedTasks + completedTasks,
    });
  }

  items.sort((a, b) => a.name.localeCompare(b.name));
  return {
    directoryExists: true,
    activeCount: items.length,
    items,
  };
}

// ---------------------------------------------------------------------------
// (e) Non-comment `.Table(` scan in backends/go/internal/**/*.go
// ---------------------------------------------------------------------------
function stripGoCommentsAndStrings(src) {
  let out = '';
  let i = 0;
  const n = src.length;

  while (i < n) {
    const ch = src[i];
    const next = src[i + 1];

    // Single-line comment //
    if (ch === '/' && next === '/') {
      i += 2;
      while (i < n && src[i] !== '\n') i++;
      continue;
    }
    // Multi-line block comment /* ... */
    if (ch === '/' && next === '*') {
      i += 2;
      while (i < n && !(src[i] === '*' && src[i + 1] === '/')) {
        if (src[i] === '\n') out += '\n';
        i++;
      }
      i += 2;
      out += ' ';
      continue;
    }
    // Interpreted string literal "..."
    if (ch === '"') {
      out += '""';
      i++;
      while (i < n) {
        if (src[i] === '\\') {
          i += 2;
          continue;
        }
        if (src[i] === '"') {
          i++;
          break;
        }
        if (src[i] === '\n') out += '\n';
        i++;
      }
      continue;
    }
    // Raw string literal `...`
    if (ch === '`') {
      out += '""';
      i++;
      while (i < n) {
        if (src[i] === '`') {
          i++;
          break;
        }
        if (src[i] === '\n') out += '\n';
        i++;
      }
      continue;
    }
    // Rune literal '...'
    if (ch === "'") {
      out += "''";
      i++;
      while (i < n) {
        if (src[i] === '\\') {
          i += 2;
          continue;
        }
        if (src[i] === "'") {
          i++;
          break;
        }
        if (src[i] === '\n') out += '\n';
        i++;
      }
      continue;
    }

    out += ch;
    i++;
  }

  return out;
}

function walkGoFiles(dirPath, acc = []) {
  if (!fs.existsSync(dirPath)) return acc;
  for (const entry of fs.readdirSync(dirPath, { withFileTypes: true })) {
    const full = path.join(dirPath, entry.name);
    if (entry.isDirectory()) {
      walkGoFiles(full, acc);
    } else if (entry.isFile() && entry.name.endsWith('.go') && !entry.name.endsWith('_test.go')) {
      acc.push(full);
    }
  }
  return acc;
}

function checkGoTableCalls(root) {
  const internalDir = path.join(root, 'backends', 'go', 'internal');
  const goFiles = walkGoFiles(internalDir).sort();
  const occurrences = [];

  for (const fullPath of goFiles) {
    const raw = fs.readFileSync(fullPath, 'utf8');
    const stripped = stripGoCommentsAndStrings(raw);
    const rawLines = raw.split(/\r?\n/);

    const lineStarts = [0];
    for (let i = 0; i < stripped.length; i++) {
      if (stripped[i] === '\n') lineStarts.push(i + 1);
    }
    const lineOfOffset = (offset) => {
      let lo = 0;
      let hi = lineStarts.length - 1;
      while (lo <= hi) {
        const mid = (lo + hi) >> 1;
        if (lineStarts[mid] <= offset) lo = mid + 1;
        else hi = mid - 1;
      }
      return hi;
    };

    const re = /\.\s*(Table)\s*\(/g;
    const seenLines = new Set();
    let m;
    while ((m = re.exec(stripped)) !== null) {
      const tableOffset = m.index + m[0].indexOf('Table');
      const idx = lineOfOffset(tableOffset);
      if (seenLines.has(idx)) continue;
      seenLines.add(idx);
      occurrences.push({
        file: path.relative(root, fullPath).replace(/\\/g, '/'),
        line: idx + 1,
        code: (rawLines[idx] || '').trim(),
      });
    }
  }

  return {
    scannedFiles: goFiles.length,
    count: occurrences.length,
    occurrences,
  };
}

// ---------------------------------------------------------------------------
// Aggregate & Report
// ---------------------------------------------------------------------------
const migrations = checkMigrations(repoRoot);
const permissions = checkPermissionIds(repoRoot);
const contractSync = checkContractSync(repoRoot);
const activeChanges = checkActiveChanges(repoRoot);
const goTableScan = checkGoTableCalls(repoRoot);

const errors = [];
const warnings = [];

if (!migrations.parityOk) {
  errors.push(
    `Migration parity mismatch — onlyInPostgres: [${migrations.onlyInPostgres.join(', ')}], onlyInMysql: [${migrations.onlyInMysql.join(', ')}]`
  );
}
if (!migrations.pairingOk) {
  const parts = [];
  if (migrations.invalidNames.length > 0) {
    parts.push(`invalid filenames: [${migrations.invalidNames.join(', ')}]`);
  }
  if (migrations.unpairedInPostgres.length > 0) {
    parts.push(`postgres missing: [${migrations.unpairedInPostgres.map((u) => u.missing).join(', ')}]`);
  }
  if (migrations.unpairedInMysql.length > 0) {
    parts.push(`mysql missing: [${migrations.unpairedInMysql.map((u) => u.missing).join(', ')}]`);
  }
  if (
    migrations.duplicateVersionsInPostgres.length > 0 ||
    migrations.duplicateVersionsInMysql.length > 0
  ) {
    const dups = [
      ...migrations.duplicateVersionsInPostgres,
      ...migrations.duplicateVersionsInMysql,
    ].map((d) => `${d.version}(${d.bases.join('/')})`);
    parts.push(`duplicate versions: [${[...new Set(dups)].join(', ')}]`);
  }
  errors.push(`Migration .up.sql/.down.sql pairing error — ${parts.join('; ')}`);
}
if (permissions.duplicateIds.length > 0) {
  errors.push(
    `Duplicate sys_permission ID(s): ${permissions.duplicateIds.map((d) => `[${d.dialect}] ${d.id} (${d.files.join(' & ')})`).join(', ')}`
  );
}
if (!permissions.dialectParityOk) {
  errors.push(
    `sys_permission ID parity mismatch between postgres and mysql — onlyInPostgres: [${permissions.onlyInPostgres.join(', ')}], onlyInMysql: [${permissions.onlyInMysql.join(', ')}]`
  );
}
if (contractSync.drifted) {
  errors.push(`Contract/schema drift — ${contractSync.reason}`);
}

if (goTableScan.count > 0) {
  warnings.push(
    `Found ${goTableScan.count} non-comment .Table( call(s) in backends/go/internal/ — verify they do not touch tenant-scoped tables (db.Table bypasses tenant_plugin.go callbacks)`
  );
}
if (activeChanges.activeCount > 0) {
  const withPending = activeChanges.items.filter((i) => i.uncheckedTasks > 0);
  if (withPending.length > 0) {
    warnings.push(
      `Active change(s) in docs/changes/ have unchecked tasks: ${withPending.map((i) => `${i.name} (${i.uncheckedTasks}/${i.totalTasks} remaining)`).join(', ')}`
    );
  }
}

const status = errors.length > 0 ? 'drift' : warnings.length > 0 ? 'warn' : 'clean';
const report = {
  repoRoot: repoRoot.replace(/\\/g, '/'),
  status,
  ok: errors.length === 0,
  errors,
  warnings,
  migrations,
  permissions,
  contractSync,
  activeChanges,
  goTableScan,
};

if (jsonMode) {
  console.log(JSON.stringify(report, null, 2));
} else {
  const badge = status === 'clean' ? '[CLEAN]' : status === 'warn' ? '[WARN]' : '[DRIFT]';
  console.log(`${badge} RBAC Preflight Report (${report.repoRoot})`);
  console.log('');

  console.log(
    `1. Migrations      : ${migrations.ok ? 'OK' : 'DRIFT'} ` +
      `(postgres=${migrations.postgresCount}, mysql=${migrations.mysqlCount}, next=${migrations.nextMigrationNumber})`
  );
  if (!migrations.parityOk) {
    if (migrations.onlyInPostgres.length > 0) {
      console.log(`   - Only in postgres: ${migrations.onlyInPostgres.join(', ')}`);
    }
    if (migrations.onlyInMysql.length > 0) {
      console.log(`   - Only in mysql   : ${migrations.onlyInMysql.join(', ')}`);
    }
  }
  if (!migrations.pairingOk) {
    for (const u of migrations.unpairedInPostgres) {
      console.log(`   - Postgres unpaired: missing ${u.missing}`);
    }
    for (const u of migrations.unpairedInMysql) {
      console.log(`   - MySQL unpaired   : missing ${u.missing}`);
    }
    for (const d of migrations.duplicateVersionsInPostgres) {
      console.log(`   - Postgres duplicate version ${d.version}: ${d.bases.join(', ')}`);
    }
    for (const d of migrations.duplicateVersionsInMysql) {
      console.log(`   - MySQL duplicate version ${d.version}   : ${d.bases.join(', ')}`);
    }
    if (migrations.invalidNames.length > 0) {
      console.log(`   - Invalid SQL names: ${migrations.invalidNames.join(', ')}`);
    }
  }

  const domainSummary =
    permissions.domainBlocks.length > 0
      ? permissions.domainBlocks.map((b) => `${b.range} (${b.count})`).join(', ')
      : 'none';
  console.log(
    `2. sys_permission  : ${permissions.ok ? 'OK' : 'DRIFT'} — occupied blocks: ${domainSummary} [total=${permissions.totalCount}]`
  );
  if (!permissions.dialectParityOk) {
    if (permissions.onlyInPostgres.length > 0) {
      console.log(`   - IDs only in postgres: ${permissions.onlyInPostgres.join(', ')}`);
    }
    if (permissions.onlyInMysql.length > 0) {
      console.log(`   - IDs only in mysql   : ${permissions.onlyInMysql.join(', ')}`);
    }
  }
  console.log(`   - Next 10000+ block: ${permissions.recommendation}`);

  console.log(
    `3. Contract Sync   : ${contractSync.drifted ? 'DRIFT' : 'OK'} — ${contractSync.reason}`
  );

  if (!activeChanges.directoryExists) {
    console.log('4. docs/changes/   : none (directory not created yet)');
  } else if (activeChanges.activeCount === 0) {
    console.log('4. docs/changes/   : clean (0 active unarchived changes)');
  } else {
    console.log(`4. docs/changes/   : ${activeChanges.activeCount} active unarchived change(s)`);
    for (const item of activeChanges.items) {
      const progress =
        item.totalTasks > 0
          ? `${item.completedTasks}/${item.totalTasks} checked (${item.uncheckedTasks} remaining)`
          : 'no task checkboxes';
      console.log(`   - [${item.tier}] ${item.name}: ${progress} (${item.files.join(', ')})`);
    }
  }

  console.log(
    `5. Go .Table( Scan : ${goTableScan.count === 0 ? 'OK' : 'WARN'} ` +
      `(${goTableScan.count} non-comment occurrence(s) across ${goTableScan.scannedFiles} files)`
  );
  for (const occ of goTableScan.occurrences) {
    console.log(`   - ${occ.file}:${occ.line}: ${occ.code}`);
  }

  if (errors.length > 0) {
    console.log('\nHard Drift / Parity Errors:');
    for (const err of errors) console.log(`  [!] ${err}`);
  }
  if (warnings.length > 0) {
    console.log('\nWarnings:');
    for (const warn of warnings) console.log(`  [*] ${warn}`);
  }
}

if (strictMode && errors.length > 0) {
  process.exit(1);
}
process.exit(0);
