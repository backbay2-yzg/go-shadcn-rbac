import { i18n, translateMenu } from '@/i18n'
import type { Dept, Permission } from '@/api/types'
import type { CheckNode } from './checkbox-tree'
import type { TreeOption } from './tree-select'

/** 部门树 -> 下拉选项；exclude 用于排除自身及子孙（编辑时不能选自己为上级） */
export function deptToOptions(depts: Dept[], exclude?: string): TreeOption[] {
  return depts
    .filter((d) => d.id !== exclude)
    .map((d) => ({
      id: d.id,
      label: d.name,
      children: deptToOptions(d.children ?? [], exclude),
    }))
}

export function deptToCheckNodes(depts: Dept[]): CheckNode[] {
  return depts.map((d) => ({
    id: d.id,
    label: d.name,
    children: deptToCheckNodes(d.children ?? []),
  }))
}

export function permToCheckNodes(perms: Permission[]): CheckNode[] {
  return perms.map((p) => ({
    id: p.id,
    label: translateMenu(p.title, p.i18nKey),
    extra: p.code || i18n.t(`menus.types.${p.type}`, { defaultValue: p.type }),
    children: permToCheckNodes(p.children ?? []),
  }))
}
