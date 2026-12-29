import { Home } from 'lucide-react'
import type { MenuItem } from '@/api/types'
import { getIcon } from '@/lib/icons'
import type { NavGroup, NavItem } from './types'

/**
 * 后端菜单树 -> 侧边栏结构。
 * 顶级目录渲染为可折叠项，其下的菜单（含嵌套目录中的菜单）平铺为子项；顶级菜单直接渲染为链接。
 */
export function menusToNavGroups(menus: MenuItem[]): NavGroup[] {
  const items: NavItem[] = [{ title: '首页', url: '/', icon: Home }]
  for (const m of menus.filter((x) => x.visible)) {
    if (m.type === 'dir') {
      const subs = collectLinks(m.children ?? [])
      if (subs.length === 0) continue
      items.push({ title: m.title, icon: getIcon(m.icon), items: subs })
    } else {
      items.push({ title: m.title, url: m.path, icon: getIcon(m.icon), external: m.type === 'link' })
    }
  }
  return [{ title: '导航', items }]
}

function collectLinks(nodes: MenuItem[]) {
  const out: { title: string; url: string; icon?: React.ElementType; external?: boolean }[] = []
  for (const n of nodes) {
    if (!n.visible) continue
    if (n.type === 'dir') out.push(...collectLinks(n.children ?? []))
    else out.push({ title: n.title, url: n.path, icon: getIcon(n.icon), external: n.type === 'link' })
  }
  return out
}

/** 外链判断 */
export function isExternal(url?: string) {
  return !!url && /^https?:\/\//.test(url)
}
