import { beforeEach, describe, expect, it } from 'vitest'
import { formatDate, formatNumber, toDateInputValue } from '@/lib/format'
import {
  getAppLocale,
  normalizeLocale,
  setAppLocale,
  translateDict,
  translateMenu,
} from './index'

describe('i18n utilities', () => {
  beforeEach(async () => {
    await setAppLocale('zh-CN')
  })

  it('normalizes locale codes cleanly', () => {
    expect(normalizeLocale('en')).toBe('en-US')
    expect(normalizeLocale('en-GB')).toBe('en-US')
    expect(normalizeLocale('zh-Hans')).toBe('zh-CN')
    expect(normalizeLocale('fr-FR')).toBe('zh-CN')
  })

  it('switches locale, updates <html lang>, and translates menu/dict keys with fallback', async () => {
    expect(getAppLocale()).toBe('zh-CN')
    expect(document.documentElement.lang).toBe('zh-CN')
    expect(translateMenu('系统管理', 'menu.system')).toBe('系统管理')
    expect(translateDict('启用', 'dict.sys_common_status.1')).toBe('启用')

    await setAppLocale('en-US')
    expect(getAppLocale()).toBe('en-US')
    expect(document.documentElement.lang).toBe('en-US')
    expect(translateMenu('系统管理', 'menu.system')).toBe('System')
    expect(translateMenu('用户管理', 'menu.system.users')).toBe('Users')
    expect(translateMenu('自定义菜单', 'menu.nonexistent')).toBe('自定义菜单')
    expect(translateDict('启用', 'dict.sys_common_status.1')).toBe('Enabled')
    expect(translateDict('自定义项', '')).toBe('自定义项')
  })

  it('formats dates and numbers according to active locale while keeping input date fixed ISO', async () => {
    expect(toDateInputValue('2026-04-15T10:30:00Z')).toBe('2026-04-15')
    await setAppLocale('en-US')
    expect(formatNumber(12345)).toBe('12,345')
    expect(formatDate('2026-04-15T10:30:00Z', 'UTC')).toContain('2026')
  })
})
