import { create } from 'zustand'
import { authApi } from '@/api'
import type { CurrentUser, MenuItem } from '@/api/types'
import { tokenStorage } from '@/lib/token'

/** 不需要菜单授权即可访问的页面 */
export const PUBLIC_AUTHED_PATHS = ['/', '/profile']

interface AuthState {
  me: CurrentUser | null
  menus: MenuItem[]
  /** path -> 菜单项（仅 type=menu） */
  menuByPath: Record<string, MenuItem>
  loaded: boolean
  /** 拉取当前用户与菜单（登录后 / 刷新页面时调用） */
  load: () => Promise<void>
  /** 清空登录状态 */
  reset: () => void
  /** 是否拥有权限码（超级管理员拥有全部） */
  hasPerm: (code: string) => boolean
  /** 当前用户是否可以访问某个路径 */
  canAccess: (path: string) => boolean
}

function indexMenus(items: MenuItem[], out: Record<string, MenuItem> = {}) {
  for (const m of items) {
    if (m.type === 'menu' && m.path) out[m.path] = m
    if (m.children?.length) indexMenus(m.children, out)
  }
  return out
}

export const useAuthStore = create<AuthState>()((set, get) => ({
  me: null,
  menus: [],
  menuByPath: {},
  loaded: false,

  async load() {
    const [me, menus] = await Promise.all([
      authApi.getCurrentUser(),
      authApi.getCurrentMenus(),
    ])
    set({ me, menus, menuByPath: indexMenus(menus), loaded: true })
  },

  reset() {
    tokenStorage.clear()
    set({ me: null, menus: [], menuByPath: {}, loaded: false })
  },

  hasPerm(code) {
    const me = get().me
    if (!me) return false
    if (!code || me.isSuperAdmin) return true
    return me.permissions.includes(code)
  },

  canAccess(path) {
    if (PUBLIC_AUTHED_PATHS.includes(path)) return true
    const byPath = get().menuByPath
    if (byPath[path]) return true
    // 允许菜单下的子路由，如 /system/users/123
    return Object.keys(byPath).some((p) => path.startsWith(p + '/'))
  },
}))
