import i18next from 'i18next'
import { initReactI18next } from 'react-i18next'
import { enUS } from './locales/en-US'
import { zhCN } from './locales/zh-CN'

export type AppLocale = 'zh-CN' | 'en-US'

const DEFAULT_LOCALE: AppLocale = 'zh-CN'
const LOCALE_STORAGE_KEY = 'rbac.locale'

export function normalizeLocale(raw?: string | null): AppLocale {
  const s = (raw ?? '').trim().toLowerCase()
  if (s === 'en' || s.startsWith('en-') || s.startsWith('en_')) return 'en-US'
  return 'zh-CN'
}

export function isSupportedLocale(raw?: string | null): raw is AppLocale {
  return raw === 'zh-CN' || raw === 'en-US'
}

function detectInitialLocale(): AppLocale {
  try {
    const saved = window.localStorage.getItem(LOCALE_STORAGE_KEY)
    if (saved) return normalizeLocale(saved)
  } catch {
    // 隐私模式或无 storage 环境忽略
  }
  if (typeof navigator !== 'undefined' && navigator.language) {
    return normalizeLocale(navigator.language)
  }
  return DEFAULT_LOCALE
}

const initialLocale = detectInitialLocale()

void i18next.use(initReactI18next).init({
  lng: initialLocale,
  fallbackLng: DEFAULT_LOCALE,
  resources: {
    'zh-CN': { translation: zhCN },
    'en-US': { translation: enUS },
  },
  interpolation: { escapeValue: false },
})

function syncDocumentLang(loc: AppLocale) {
  if (typeof document !== 'undefined') {
    document.documentElement.lang = loc
  }
}

syncDocumentLang(initialLocale)
i18next.on('languageChanged', (lng) => syncDocumentLang(normalizeLocale(lng)))

export function getAppLocale(): AppLocale {
  return normalizeLocale(i18next.resolvedLanguage || i18next.language)
}

export async function setAppLocale(locale: AppLocale) {
  const next = normalizeLocale(locale)
  try {
    window.localStorage.setItem(LOCALE_STORAGE_KEY, next)
  } catch {
    // 忽略 storage 限制
  }
  await i18next.changeLanguage(next)
}

/**
 * 翻译菜单 / 权限标题：优先使用 i18nKey（支持目录键如 menu.system 自动解析为 menu.system._self），回退原始 title。
 */
export function translateMenu(title: string, i18nKey?: string | null): string {
  const key = (i18nKey ?? '').trim()
  if (!key) return title
  const selfKey = `${key}._self`
  if (i18next.exists(selfKey)) {
    const v = i18next.t(selfKey)
    if (typeof v === 'string') return v
  }
  if (i18next.exists(key)) {
    const v = i18next.t(key)
    if (typeof v === 'string') return v
  }
  return title
}

/**
 * 翻译字典项标签：优先使用 i18nKey，回退原始 label。
 */
export function translateDict(label: string, i18nKey?: string | null): string {
  const key = (i18nKey ?? '').trim()
  if (key && i18next.exists(key)) {
    const v = i18next.t(key)
    if (typeof v === 'string') return v
  }
  return label
}

export const i18n = i18next
