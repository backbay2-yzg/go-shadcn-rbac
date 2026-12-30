import { create } from 'zustand'
import { persist } from 'zustand/middleware'

export const UI_PREFS_STORAGE_KEY = 'rbac.uiPrefs'

interface UIPrefsState {
  watermark: boolean
  locked: boolean
  setWatermark: (v: boolean) => void
  setLocked: (v: boolean) => void
  resetPrefs: () => void
}

export const useUIPrefsStore = create<UIPrefsState>()(
  persist(
    (set) => ({
      watermark: false,
      locked: false,
      setWatermark: (watermark) => set({ watermark }),
      setLocked: (locked) => set({ locked }),
      resetPrefs: () => set({ watermark: false }),
    }),
    {
      name: UI_PREFS_STORAGE_KEY,
      partialize: (s) => ({ watermark: s.watermark, locked: s.locked }),
    }
  )
)
