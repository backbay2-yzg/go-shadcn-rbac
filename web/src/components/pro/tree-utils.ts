import type { Dept, Permission } from '@/api/types'
import type { CheckNode } from './checkbox-tree'
import type { TreeOption } from './tree-select'

/** 部门树 -> 下拉选项；exclude 用于排除自身及子孙（编辑时不能选自己为上级） */
export function deptToOptions(depts: Dept[], exclude?: string): TreeOption[] {
  return depts
    .filter((d) => d.id !== exclude)
    .map((d) => ({ id: d.id, label: d.name, children: deptToOptions(d.children ?? [], exclude) }))
}

export function deptToCheckNodes(depts: Dept[]): CheckNode[] {
  return depts.map((d) => ({ id: d.id, label: d.name, children: deptToCheckNodes(d.children ?? []) }))
}

const typeLabel: Record<string, string> = { dir: '目录', menu: '菜单', button: '按钮', link: '外链' }

export function permToCheckNodes(perms: Permission[]): CheckNode[] {
  return perms.map((p) => ({
    id: p.id,
    label: p.title,
    extra: p.code || typeLabel[p.type],
    children: permToCheckNodes(p.children ?? []),
  }))
}
