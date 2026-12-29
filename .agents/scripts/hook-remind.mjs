#!/usr/bin/env node
/**
 * Gentle non-blocking lifecycle hook reminders for Antigravity (.agents/hooks.json).
 *
 * Modes:
 *   - session-start  : Reminds once at session startup if active unarchived folders exist in docs/changes/.
 *   - pre-invocation : Checks migration parity/pairing/duplicates and openapi.yaml -> schema.d.ts drift
 *                      on turn start (invocationNum === 0), debounced per conversationId via
 *                      scratch/.rbac_hook_state.json.
 *
 * Contract:
 *   - Always emits strict protojson on stdout ({} when clean, debounced, or on any error — fail-open).
 *   - Note: hook process.cwd() is .agents/, so repoRoot is resolved relative to import.meta.url (../..).
 */

import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

function emit(obj) {
  process.stdout.write(`${JSON.stringify(obj)}\n`);
}

async function readStdinJson() {
  if (process.stdin.isTTY) {
    return {};
  }
  return new Promise((resolve) => {
    const chunks = [];
    let settled = false;
    const finish = (raw) => {
      if (settled) return;
      settled = true;
      clearTimeout(timer);
      process.stdin.removeAllListeners('data');
      process.stdin.removeAllListeners('end');
      process.stdin.removeAllListeners('error');
      process.stdin.pause();
      if (typeof process.stdin.unref === 'function') {
        process.stdin.unref();
      }
      if (!raw || !raw.trim()) {
        resolve({});
        return;
      }
      try {
        const parsed = JSON.parse(raw);
        resolve(parsed && typeof parsed === 'object' ? parsed : {});
      } catch {
        resolve({});
      }
    };

    const timer = setTimeout(() => {
      finish(Buffer.concat(chunks).toString('utf8'));
    }, 1500);
    timer.unref();

    process.stdin.on('data', (chunk) => {
      chunks.push(Buffer.isBuffer(chunk) ? chunk : Buffer.from(String(chunk)));
    });
    process.stdin.on('end', () => {
      finish(Buffer.concat(chunks).toString('utf8'));
    });
    process.stdin.on('error', () => {
      finish('');
    });
  });
}

function resolveRepoRoot(payload) {
  const scriptDir = path.dirname(fileURLToPath(import.meta.url));
  const fromScript = path.resolve(scriptDir, '../..');
  if (
    fs.existsSync(path.join(fromScript, 'contracts')) ||
    fs.existsSync(path.join(fromScript, '.git'))
  ) {
    return fromScript;
  }
  const fallback =
    (Array.isArray(payload.workspacePaths) && payload.workspacePaths[0]) ||
    payload.cwd ||
    fromScript;
  return path.resolve(fallback);
}

function scanActiveChanges(repoRoot) {
  const changesDir = path.join(repoRoot, 'docs', 'changes');
  if (!fs.existsSync(changesDir)) {
    return [];
  }
  let entries;
  try {
    entries = fs.readdirSync(changesDir, { withFileTypes: true });
  } catch {
    return [];
  }

  const active = [];
  for (const entry of entries) {
    if (!entry.isDirectory()) continue;
    if (entry.name === 'archive' || entry.name.startsWith('.')) continue;

    const dirPath = path.join(changesDir, entry.name);
    let unchecked = 0;
    let total = 0;
    for (const taskFile of ['tasks.md', 'plan.md']) {
      const fullPath = path.join(dirPath, taskFile);
      if (!fs.existsSync(fullPath)) continue;
      try {
        const lines = fs.readFileSync(fullPath, 'utf8').split(/\r?\n/);
        for (const line of lines) {
          if (/^\s*[-*]\s+\[\s\]\s+/.test(line)) {
            unchecked++;
            total++;
          } else if (/^\s*[-*]\s+\[[xX]\]\s+/.test(line)) {
            total++;
          }
        }
      } catch {
        // Ignore unreadable task file
      }
    }
    active.push({ name: entry.name, unchecked, total });
  }

  active.sort((a, b) => a.name.localeCompare(b.name));
  return active;
}

function listSqlFiles(dirPath) {
  if (!fs.existsSync(dirPath)) return [];
  try {
    return fs
      .readdirSync(dirPath, { withFileTypes: true })
      .filter((e) => e.isFile() && e.name.endsWith('.sql'))
      .map((e) => e.name)
      .sort();
  } catch {
    return [];
  }
}

function analyzeDialectFiles(files) {
  const groups = new Map();
  const byNumericVersion = new Map();
  const invalid = [];

  for (const file of files) {
    const m = /^(\d{6,})_([a-zA-Z0-9_-]+)\.(up|down)\.sql$/.exec(file);
    if (!m) {
      invalid.push(file);
      continue;
    }
    const [, version, slug, dir] = m;
    const base = `${version}_${slug}`;
    const cur = groups.get(base) || { up: false, down: false };
    cur[dir] = true;
    groups.set(base, cur);

    const numKey = BigInt(version).toString();
    const entry = byNumericVersion.get(numKey) || {
      display: version.padStart(6, '0'),
      bases: new Set(),
    };
    entry.bases.add(base);
    byNumericVersion.set(numKey, entry);
  }

  const unpaired = [...invalid];
  for (const [base, pair] of groups.entries()) {
    if (!pair.up || !pair.down) {
      unpaired.push(`${base}(missing ${!pair.up ? 'up' : 'down'})`);
    }
  }

  const duplicates = [];
  for (const { display, bases } of byNumericVersion.values()) {
    if (bases.size > 1) {
      duplicates.push(`${display}(${[...bases].sort().join('/')})`);
    }
  }

  return {
    unpaired: unpaired.sort(),
    duplicates: duplicates.sort(),
  };
}

function checkMigrationDrift(repoRoot) {
  const pgDir = path.join(repoRoot, 'db', 'migrations', 'postgres');
  const myDir = path.join(repoRoot, 'db', 'migrations', 'mysql');
  if (!fs.existsSync(pgDir) && !fs.existsSync(myDir)) {
    return null;
  }

  const pgFiles = listSqlFiles(pgDir);
  const myFiles = listSqlFiles(myDir);
  const pgSet = new Set(pgFiles);
  const mySet = new Set(myFiles);

  const onlyPg = pgFiles.filter((f) => !mySet.has(f));
  const onlyMy = myFiles.filter((f) => !pgSet.has(f));

  const pgInfo = analyzeDialectFiles(pgFiles);
  const myInfo = analyzeDialectFiles(myFiles);

  if (
    onlyPg.length === 0 &&
    onlyMy.length === 0 &&
    pgInfo.unpaired.length === 0 &&
    myInfo.unpaired.length === 0 &&
    pgInfo.duplicates.length === 0 &&
    myInfo.duplicates.length === 0
  ) {
    return null;
  }

  const details = [];
  if (onlyPg.length > 0 || onlyMy.length > 0) {
    details.push(
      `PG/MySQL parity mismatch (onlyPG:[${onlyPg.join(',')}], onlyMySQL:[${onlyMy.join(',')}])`
    );
  }
  if (pgInfo.unpaired.length > 0 || myInfo.unpaired.length > 0) {
    const merged = [...new Set([...pgInfo.unpaired, ...myInfo.unpaired])];
    details.push(`missing .up/.down or invalid name (${merged.join(', ')})`);
  }
  if (pgInfo.duplicates.length > 0 || myInfo.duplicates.length > 0) {
    const mergedDups = [...new Set([...pgInfo.duplicates, ...myInfo.duplicates])];
    details.push(`duplicate version (${mergedDups.join(', ')})`);
  }

  const fingerprint = [
    `mig:pg=${onlyPg.join(',')}`,
    `my=${onlyMy.join(',')}`,
    `upg=${pgInfo.unpaired.join(',')}`,
    `umy=${myInfo.unpaired.join(',')}`,
    `dpg=${pgInfo.duplicates.join(',')}`,
    `dmy=${myInfo.duplicates.join(',')}`,
  ].join('|');

  return {
    fingerprint,
    summary: `db/migrations ${details.join('; ')}`,
  };
}

function checkOpenApiDrift(repoRoot) {
  const openapiRel = 'contracts/openapi.yaml';
  const schemaRel = 'web/src/api/schema.d.ts';
  const openapiPath = path.join(repoRoot, openapiRel);
  const schemaPath = path.join(repoRoot, schemaRel);

  if (!fs.existsSync(openapiPath) || !fs.existsSync(schemaPath)) {
    return null;
  }

  let stdout = '';
  try {
    stdout = execFileSync(
      'git',
      [
        '-C',
        repoRoot,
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
        timeout: 2500,
        windowsHide: true,
        stdio: ['ignore', 'pipe', 'ignore'],
      }
    );
  } catch {
    return null;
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
    return null;
  }

  let drifted = false;
  try {
    const openapiStat = fs.statSync(openapiPath);
    const schemaStat = fs.statSync(schemaPath);
    drifted = !schemaDirty
      ? openapiStat.mtimeMs > schemaStat.mtimeMs
      : openapiStat.mtimeMs > schemaStat.mtimeMs + 1000;
  } catch {
    drifted = true;
  }

  if (!drifted) {
    return null;
  }

  return {
    fingerprint: 'openapi:schema-unsynced',
    summary:
      'contracts/openapi.yaml modified without synced web/src/api/schema.d.ts (run: cd web && pnpm gen:api)',
  };
}

function resolveStateFilePath(payload) {
  const artifactDir =
    typeof payload.artifactDirectoryPath === 'string' && payload.artifactDirectoryPath.trim()
      ? payload.artifactDirectoryPath.trim()
      : '';
  const scratchDir = artifactDir
    ? path.join(artifactDir, 'scratch')
    : path.join(os.tmpdir(), 'rbac-agy-hooks');
  return { scratchDir, stateFile: path.join(scratchDir, '.rbac_hook_state.json') };
}

function readStateFile(stateFile) {
  if (!fs.existsSync(stateFile)) return {};
  try {
    const parsed = JSON.parse(fs.readFileSync(stateFile, 'utf8'));
    return parsed && typeof parsed === 'object' ? parsed : {};
  } catch {
    return {};
  }
}

function writeStateFile(scratchDir, stateFile, state) {
  try {
    fs.mkdirSync(scratchDir, { recursive: true });
    const keys = Object.keys(state);
    if (keys.length > 64) {
      for (const key of keys.slice(0, keys.length - 64)) {
        delete state[key];
      }
    }
    fs.writeFileSync(stateFile, JSON.stringify(state, null, 2), 'utf8');
  } catch {
    // Best-effort state persistence; never swallow the reminder if scratch I/O fails.
  }
}

function handleSessionStart(payload) {
  const repoRoot = resolveRepoRoot(payload);
  const active = scanActiveChanges(repoRoot);
  if (active.length === 0) {
    emit({});
    return;
  }

  const items = active
    .map((c) => (c.total > 0 ? `${c.name} (${c.unchecked}/${c.total} unchecked)` : c.name))
    .join(', ');

  emit({
    injectSteps: [
      {
        systemMessage: {
          systemMessage: `[RBAC Iteration] Active unarchived change(s) in docs/changes/: ${items}. Read plan.md/tasks.md before resuming, or move completed folders to docs/changes/archive/.`,
        },
      },
    ],
  });
}

function handlePreInvocation(payload) {
  if (typeof payload.invocationNum === 'number' && payload.invocationNum !== 0) {
    emit({});
    return;
  }

  const repoRoot = resolveRepoRoot(payload);
  const drifts = [checkMigrationDrift(repoRoot), checkOpenApiDrift(repoRoot)].filter(Boolean);
  const fingerprint = drifts.map((d) => d.fingerprint).join('||');

  const convKey =
    typeof payload.conversationId === 'string' && payload.conversationId.trim()
      ? payload.conversationId.trim()
      : 'default';
  const { scratchDir, stateFile } = resolveStateFilePath(payload);

  if (!fingerprint) {
    if (fs.existsSync(stateFile)) {
      const state = readStateFile(stateFile);
      if (state[convKey]) {
        delete state[convKey];
        writeStateFile(scratchDir, stateFile, state);
      }
    }
    emit({});
    return;
  }

  const state = readStateFile(stateFile);
  if (state[convKey] && state[convKey].fingerprint === fingerprint) {
    emit({});
    return;
  }

  state[convKey] = {
    fingerprint,
    updatedAt: new Date().toISOString(),
  };
  writeStateFile(scratchDir, stateFile, state);

  const summary = drifts.map((d) => d.summary).join(' | ');
  emit({
    injectSteps: [
      {
        systemMessage: {
          systemMessage: `[RBAC Drift Reminder] ${summary}. Run \`node .agents/skills/rbac-verify/scripts/preflight.mjs --strict\` before finishing.`,
        },
      },
    ],
    terminationBehavior: '',
  });
}

async function main() {
  const mode = process.argv[2] || '';
  const payload = await readStdinJson();

  if (mode === 'session-start') {
    handleSessionStart(payload);
    return;
  }
  if (mode === 'pre-invocation') {
    handlePreInvocation(payload);
    return;
  }

  emit({});
}

try {
  await main();
} catch {
  emit({});
}
