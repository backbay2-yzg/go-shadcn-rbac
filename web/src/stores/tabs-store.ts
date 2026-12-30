import { create } from 'zustand'
import { createJSONStorage, persist } from 'zustand/middleware'

export interface Tab {
  path: string
  title: string
  /** 首页等固定标签不可关闭 */
  fixed?: boolean
}

export const HOME_TAB: Tab = { path: '/', title: '首页', fixed: true }

interface TabsState {
  tabs: Tab[]
  /** 每个标签的刷新计数，变化时页面重新挂载 */
  refreshKeys: Record<string, number>
  open: (tab: Tab) => void
  /** 关闭标签，返回关闭后应跳转的路径（若关闭的是当前标签） */
  close: (path: string, activePath: string) => string | null
  closeOthers: (path: string) => void
  closeLeft: (path: string) => void
  closeRight: (path: string) => void
  closeAll: () => void
  togglePin: (path: string) => void
  refresh: (path: string) => void
  reset: () => void
}

export const useTabsStore = create<TabsState>()(
  persist(
    (set, get) => ({
      tabs: [HOME_TAB],
      refreshKeys: {},

      open(tab) {
        const tabs = get().tabs
        const idx = tabs.findIndex((t) => t.path === tab.path)
        if (idx === -1) {
          set({ tabs: [...tabs, tab] })
        } else if (tabs[idx].title !== tab.title) {
          const next = [...tabs]
          next[idx] = { ...next[idx], title: tab.title }
          set({ tabs: next })
        }
      },

      close(path, activePath) {
        const tabs = get().tabs
        const idx = tabs.findIndex((t) => t.path === path)
        if (idx === -1 || tabs[idx].fixed) return null
        const next = tabs.filter((t) => t.path !== path)
        set({ tabs: next })
        if (path !== activePath) return null
        return (next[idx] ?? next[idx - 1] ?? HOME_TAB).path
      },

      closeOthers(path) {
        set({ tabs: get().tabs.filter((t) => t.fixed || t.path === path) })
      },

      closeLeft(path) {
        const tabs = get().tabs
        const idx = tabs.findIndex((t) => t.path === path)
        if (idx === -1) return
        set({ tabs: tabs.filter((t, i) => t.fixed || i >= idx) })
      },

      closeRight(path) {
        const tabs = get().tabs
        const idx = tabs.findIndex((t) => t.path === path)
        if (idx === -1) return
        set({ tabs: tabs.filter((t, i) => t.fixed || i <= idx) })
      },

      closeAll() {
        set({ tabs: get().tabs.filter((t) => t.fixed) })
      },

      togglePin(path) {
        if (path === HOME_TAB.path) return
        const next = get().tabs.map((t) =>
          t.path === path ? { ...t, fixed: !t.fixed } : t
        )
        const pinned = next.filter((t) => t.fixed)
        const unpinned = next.filter((t) => !t.fixed)
        set({ tabs: [...pinned, ...unpinned] })
      },

      refresh(path) {
        const keys = get().refreshKeys
        set({ refreshKeys: { ...keys, [path]: (keys[path] ?? 0) + 1 } })
      },

      reset() {
        set({ tabs: [HOME_TAB], refreshKeys: {} })
      },
    }),
    {
      name: 'rbac.tabs',
      storage: createJSONStorage(() => sessionStorage),
      partialize: (s) => ({ tabs: s.tabs }),
    }
  )
)
