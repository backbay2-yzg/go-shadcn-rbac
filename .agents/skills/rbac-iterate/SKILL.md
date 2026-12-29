---
name: rbac-iterate
description: >-
  Orchestrates feature iterations, bug fixes, S/M/L task scoping, and cross-session
  resume via docs/changes/ in this RBAC base project. Use when starting, planning,
  continuing, or archiving a multi-step feature or bug iteration. Do not use for
  standalone verification runs (use rbac-verify) or for cloning/rebranding the
  repository or adding a new backend language (use rbac-derive-project).
---

# RBAC Iteration Orchestrator (`rbac-iterate`)

Standard entry workflow for planning, executing, resuming, and archiving iterations in this contract-first RBAC repository.

## Step 1: Load Layered Rules, Inspect Preflight & Resume Active Changes

1. **Load subdirectory `AGENTS.md` on demand**:
   - When the working directory is the repository root, subdirectory rule files are **not** preloaded into initial context.
   - Before modifying `db/`, `backends/go/`, or `web/`, read `db/AGENTS.md`, `backends/go/AGENTS.md`, or `web/AGENTS.md` if not already in context.
2. **Run static preflight**:
   ```bash
   node .agents/skills/rbac-verify/scripts/preflight.mjs
   ```
   Review active `docs/changes/` directories, migration parity, next 6-digit migration version, occupied `sys_permission` IDs, and any contract/type drift.
3. **Check for cross-session resume (`docs/changes/`)**:
   - Inspect `docs/changes/` (ignoring `archive/` and `README.md`).
   - If the user's request continues an active change folder `docs/changes/YYYY-MM-DD-<slug>/`, read its `plan.md` (M-tier) or `proposal.md` + `design.md` + `tasks.md` (L-tier), plus any related `docs/specs/<domain>.md`, and resume from the first unchecked `- [ ]` task rather than re-planning from scratch.

## Step 2: Clarify Scope, Coordinate Superpowers & Assign S/M/L Tier

### Conditional Superpowers Synergy & Plan-Directory Override

- **Graceful synergy**: If `superpowers` skills (such as brainstorming, writing-plans, test-driven-development, systematic-debugging, or verification-before-completion) are present in available skills, combine their engineering discipline with this workflow (especially for ambiguous L-tier requirements or root-cause debugging). If `superpowers` is not installed, execute this workflow standalone with no external plugin dependencies.
- **Mandatory directory override**: All change artifacts, plans, and domain specifications in this repository **must** be written to `docs/changes/YYYY-MM-DD-<slug>/` and `docs/specs/` — **never** write to `docs/superpowers/specs/` or `docs/superpowers/plans/`.

### S / M / L Grading Matrix

| Tier | Criteria | Artifact Action (`docs/changes/`) | Verification & Completion Gate |
| :--- | :--- | :--- | :--- |
| **S (Fast Track)** | Single-layer tweak, copy/style fix, isolated bug fix; **no** DB schema change and **no** new/changed OpenAPI endpoints | **Do not create** a `docs/changes/` folder; implement directly | Run S-tier checks for touched layer(s) via [rbac-verify](../rbac-verify/SKILL.md) |
| **M (Medium)** | Adding fields to an existing module, adding/updating a few endpoints, single-table incremental migration, business rule change | Create `docs/changes/YYYY-MM-DD-<slug>/plan.md` using [templates.md](./references/templates.md) | Run M-tier checks via [rbac-verify](../rbac-verify/SKILL.md) (escalate to embedded PG integration tests if SQL migrations or auth/perm/tenant logic changed), then move folder to `docs/changes/archive/` |
| **L (Large)** | Brand-new full-stack business module, cross-module refactor, base architecture evolution | Create `docs/changes/YYYY-MM-DD-<slug>/` triad (`proposal.md`, `design.md`, `tasks.md`) using [templates.md](./references/templates.md) | Run full L-tier suite via [rbac-verify](../rbac-verify/SKILL.md), create/update `docs/specs/<domain>.md`, then move folder to `docs/changes/archive/` |

- Use lowercase kebab-case slugs (e.g., `docs/changes/2026-04-15-notice-module/`).
- Read existing `docs/specs/core-rbac.md` (and any affected `docs/specs/<domain>.md`) before finalizing M/L designs.

## Step 3: Route Implementation Slices to Specialist Skills

Always execute full-stack changes in **contract-first order** (`contracts/openapi.yaml` -> paired `db/migrations/{postgres,mysql}/` -> `backends/go/` -> `pnpm gen:api` & `web/`):

- **Brand-new full-stack business module** -> Follow [rbac-new-module](../rbac-new-module/SKILL.md).
- **OpenAPI contract, paired PG/MySQL migrations, or `sys_permission` / package seeds** -> Follow [rbac-contract-migration](../rbac-contract-migration/SKILL.md).
- **React pages, Pro components, CRUD tables/dialogs, TanStack routes, `<Can>`, or `web/src/api/`** -> Follow [rbac-frontend-page](../rbac-frontend-page/SKILL.md).
- **Cloning/rebranding this base repo or adding `backends/<lang>/`** -> Switch to [rbac-derive-project](../rbac-derive-project/SKILL.md).

For M-tier and L-tier work, check off completed `- [x]` items in `plan.md` or `tasks.md` at each phase boundary so progress remains resumable across sessions.

## Step 4: Mandatory `rbac-verify` Gate & Archiving

1. **Execute verification gate**:
   - Activate [rbac-verify](../rbac-verify/SKILL.md) and run all required checks for the assigned S/M/L tier and touched paths.
   - **Hard rule**: Never mark an iteration complete and never move a `docs/changes/` folder into `archive/` until every required verification command passes with fresh output.
2. **Sync living specs (L-tier & architectural M-tier)**:
   - Create or update `docs/specs/<domain>.md` (following the living spec template in [templates.md](./references/templates.md)) so `docs/specs/` reflects the current production truth.
3. **Archive completed M/L change folder**:
   - Confirm zero unchecked `- [ ]` tasks remain in `plan.md` / `tasks.md` and record verification summary in the file.
   - Move `docs/changes/YYYY-MM-DD-<slug>` to `docs/changes/archive/YYYY-MM-DD-<slug>`.
4. **Commit convention**:
   - Follow repository Conventional Commits style (`feat(contract): ...`, `feat(go): ...`, `feat(web): ...`, `fix(go): ...`, `docs(specs): ...`).
