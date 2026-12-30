import { authApi } from '@/api'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { CurrentUser, MenuItem } from '@/api/types'
import { tokenStorage } from '@/lib/token'
import { useAuthStore } from './auth-store'
import { HOME_TAB, useTabsStore } from './tabs-store'

function makeUser(username: string): CurrentUser {
  return {
    user: {
      id: '1',
      username,
      nickname: username,
      email: '',
      phone: '',
      avatar: '',
      gender: 0,
      mustChangePwd: false,
      deptId: '1',
      deptName: 'Root',
      locale: 'zh-CN',
      timezone: 'Asia/Shanghai',
    },
    tenant: {
      id: '1',
      code: 'platform',
      name: 'Platform',
      isPlatform: true,
    },
    roles: ['super_admin'],
    permissions: ['*'],
    isSuperAdmin: true,
  }
}

const sampleMenus: MenuItem[] = [
  {
    id: '10',
    parentId: '0',
    type: 'menu',
    title: 'Users',
    i18nKey: '',
    path: '/system/users',
    icon: 'Users',
    sort: 1,
    visible: true,
    keepAlive: false,
    children: [],
  },
]

describe('useAuthStore.load single-flight & generation guard', () => {
  beforeEach(() => {
    useAuthStore.getState().reset()
    tokenStorage.clear()
  })

  afterEach(() => {
    useAuthStore.getState().reset()
    tokenStorage.clear()
    vi.restoreAllMocks()
  })

  it('deduplicates concurrent load() calls for the same access token', async () => {
    tokenStorage.set('tok-1', 'ref-1')
    const meSpy = vi
      .spyOn(authApi, 'getCurrentUser')
      .mockResolvedValue(makeUser('admin'))
    const menusSpy = vi
      .spyOn(authApi, 'getCurrentMenus')
      .mockResolvedValue(sampleMenus)

    await Promise.all([
      useAuthStore.getState().load(),
      useAuthStore.getState().load(),
      useAuthStore.getState().load(),
    ])

    expect(meSpy).toHaveBeenCalledTimes(1)
    expect(menusSpy).toHaveBeenCalledTimes(1)
    expect(useAuthStore.getState().loaded).toBe(true)
    expect(useAuthStore.getState().me?.user.username).toBe('admin')
  })

  it('discards stale load() response if reset() ran while request was in flight', async () => {
    tokenStorage.set('tok-1', 'ref-1')
    let resolveMe!: (u: CurrentUser) => void
    vi.spyOn(authApi, 'getCurrentUser').mockImplementation(
      () =>
        new Promise<CurrentUser>((resolve) => {
          resolveMe = resolve
        })
    )
    vi.spyOn(authApi, 'getCurrentMenus').mockResolvedValue(sampleMenus)

    const pending = useAuthStore.getState().load()
    useAuthStore.getState().reset()
    resolveMe(makeUser('stale-admin'))
    await pending

    expect(useAuthStore.getState().loaded).toBe(false)
    expect(useAuthStore.getState().me).toBeNull()
  })

  it('starts a new load() when access token changes and ignores the older token result', async () => {
    tokenStorage.set('tok-old', 'ref-old')
    let resolveOldMe!: (u: CurrentUser) => void
    let callCount = 0
    vi.spyOn(authApi, 'getCurrentUser').mockImplementation(() => {
      callCount += 1
      if (callCount === 1) {
        return new Promise<CurrentUser>((resolve) => {
          resolveOldMe = resolve
        })
      }
      return Promise.resolve(makeUser('new-user'))
    })
    vi.spyOn(authApi, 'getCurrentMenus').mockResolvedValue(sampleMenus)

    const firstLoad = useAuthStore.getState().load()
    tokenStorage.set('tok-new', 'ref-new')
    await useAuthStore.getState().load()

    expect(useAuthStore.getState().me?.user.username).toBe('new-user')

    resolveOldMe(makeUser('old-user'))
    await firstLoad

    expect(useAuthStore.getState().me?.user.username).toBe('new-user')
  })

  it('resetMemory clears memory session without wiping localStorage tokens', () => {
    tokenStorage.set('tab-b-access', 'tab-b-refresh')
    useAuthStore.setState({
      me: makeUser('tab-a-user'),
      menus: sampleMenus,
      menuByPath: { '/system/users': sampleMenus[0] },
      loaded: true,
    })

    useAuthStore.getState().resetMemory()

    expect(useAuthStore.getState().me).toBeNull()
    expect(useAuthStore.getState().loaded).toBe(false)
    expect(tokenStorage.getAccess()).toBe('tab-b-access')
    expect(tokenStorage.getRefresh()).toBe('tab-b-refresh')
  })

  it('TabsStore.closeLeft/closeRight ignores unknown paths without wiping tabs', () => {
    useTabsStore.getState().reset()
    useTabsStore.getState().open({ path: '/system/users', title: 'Users' })
    useTabsStore.getState().open({ path: '/system/roles', title: 'Roles' })

    useTabsStore.getState().closeLeft('/nonexistent')
    useTabsStore.getState().closeRight('/nonexistent')

    expect(useTabsStore.getState().tabs.map((t) => t.path)).toEqual([
      HOME_TAB.path,
      '/system/users',
      '/system/roles',
    ])
  })
})
