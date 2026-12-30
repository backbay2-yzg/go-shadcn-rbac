import { i18n, translateMenu } from '@/i18n'
import { Home } from 'lucide-react'
import type { MenuItem } from '@/api/types'
import { getIcon } from '@/lib/icons'
import type { NavGroup, NavItem } from './types'

/**
 * 后端菜单树 -> 侧边栏结构。
 * 顶级目录渲染为可折叠项，其下的菜单（含嵌套目录中的菜单）平铺为子项；顶级菜单直接渲染为链接。
 */
export function menusToNavGroups(menus: MenuItem[]): NavGroup[] {
  const items: NavItem[] = [{ title: i18n.t('nav.home'), url: '/', icon: Home }]
  for (const m of menus.filter((x) => x.visible)) {
    const title = translateMenu(m.title, m.i18nKey)
    if (m.type === 'dir') {
      const subs = collectLinks(m.children ?? [])
      if (subs.length === 0) continue
      items.push({ title, icon: getIcon(m.icon), items: subs })
    } else {
      items.push({
        title,
        url: m.path,
        icon: getIcon(m.icon),
        external: m.type === 'link',
      })
    }
  }
  return [{ title: i18n.t('nav.navigation'), items }]
}

function collectLinks(nodes: MenuItem[]) {
  const out: {
    title: string
    url: string
    icon?: React.ElementType
    external?: boolean
  }[] = []
  for (const n of nodes) {
    if (!n.visible) continue
    if (n.type === 'dir') out.push(...collectLinks(n.children ?? []))
    else
      out.push({
        title: translateMenu(n.title, n.i18nKey),
        url: n.path,
        icon: getIcon(n.icon),
        external: n.type === 'link',
      })
  }
  return out
}

/** 校验 http/https 安全 URL（阻止 javascript:/data: 等协议） */
export function isSafeHttpUrl(url?: string): boolean {
  if (!url) return false
  try {
    const parsed = new URL(url)
    return parsed.protocol === 'http:' || parsed.protocol === 'https:'
  } catch {
    return false
  }
}

/** 判断 URL 是否与当前应用同源（嵌入同源页面会导致 sandbox 绕过或访问本地令牌） */
export function isSameOriginUrl(url: string): boolean {
  if (typeof window === 'undefined') return false
  try {
    return new URL(url).origin === window.location.origin
  } catch {
    return true
  }
}

/** 提取 `iframe:` 菜单前缀后的目标地址 */
export function extractEmbedUrl(path?: string): string | null {
  if (!path || !path.startsWith('iframe:')) return null
  return path.slice('iframe:'.length)
}

/** 在用户已授权的菜单树中查找与给定 embed URL 匹配的菜单项 */
export function findEmbedMenuByUrl(
  menus: MenuItem[],
  targetUrl: string
): MenuItem | undefined {
  if (!targetUrl) return undefined
  const expected = `iframe:${targetUrl}`
  const stack = [...menus]
  while (stack.length > 0) {
    const m = stack.shift()!
    if (m.path === expected && (m.type === 'menu' || m.type === 'link'))
      return m
    if (m.children?.length) stack.push(...m.children)
  }
  return undefined
}
