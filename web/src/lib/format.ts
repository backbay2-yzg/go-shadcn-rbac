import { format } from 'date-fns'
import { getAppLocale, i18n } from '@/i18n'
import { toast } from 'sonner'
import { useAuthStore } from '@/stores/auth-store'

function resolveTimeZone(override?: string) {
  const tz = (
    override ??
    useAuthStore.getState().me?.user.timezone ??
    ''
  ).trim()
  return tz || undefined
}

function getTimeZoneOffsetMs(utcDate: Date, timeZone: string): number {
  const parts = new Intl.DateTimeFormat('en-US', {
    timeZone,
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hourCycle: 'h23',
  }).formatToParts(utcDate)
  const get = (type: string) =>
    Number(parts.find((p) => p.type === type)?.value ?? '0')
  const hour = get('hour') === 24 ? 0 : get('hour')
  const asUTC = Date.UTC(
    get('year'),
    get('month') - 1,
    get('day'),
    hour,
    get('minute'),
    get('second')
  )
  return asUTC - utcDate.getTime()
}

/** 按当前语言区域（及用户偏好时区）格式化 ISO 时间 */
export function formatDateTime(value?: string | null, timeZone?: string) {
  if (!value) return '-'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  const locale = getAppLocale()
  const tz = resolveTimeZone(timeZone)
  try {
    return new Intl.DateTimeFormat(locale, {
      year: 'numeric',
      month: '2-digit',
      day: '2-digit',
      hour: '2-digit',
      minute: '2-digit',
      second: '2-digit',
      hour12: false,
      ...(tz ? { timeZone: tz } : {}),
    }).format(date)
  } catch {
    return format(date, 'yyyy-MM-dd HH:mm:ss')
  }
}

/** 按当前语言区域（及用户偏好时区）格式化 ISO 日期 */
export function formatDate(value?: string | null, timeZone?: string) {
  if (!value) return '-'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  const locale = getAppLocale()
  const tz = resolveTimeZone(timeZone)
  try {
    return new Intl.DateTimeFormat(locale, {
      year: 'numeric',
      month: '2-digit',
      day: '2-digit',
      ...(tz ? { timeZone: tz } : {}),
    }).format(date)
  } catch {
    return format(date, 'yyyy-MM-dd')
  }
}

/** 转为 HTML `<input type="date">` 所需的固定 yyyy-MM-dd 格式（与 formatDate 保持同一时区语义） */
export function toDateInputValue(value?: string | null, timeZone?: string) {
  if (!value) return ''
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return ''
  const tz = resolveTimeZone(timeZone)
  try {
    const parts = new Intl.DateTimeFormat('en-CA', {
      year: 'numeric',
      month: '2-digit',
      day: '2-digit',
      ...(tz ? { timeZone: tz } : {}),
    }).formatToParts(date)
    const y = parts.find((p) => p.type === 'year')?.value
    const m = parts.find((p) => p.type === 'month')?.value
    const d = parts.find((p) => p.type === 'day')?.value
    if (y && m && d) return `${y}-${m}-${d}`
  } catch {
    // 忽略无效时区，回退浏览器本地日期
  }
  return format(date, 'yyyy-MM-dd')
}

/**
 * 将 `YYYY-MM-DD` 按有效时区（优先 `timeZone` / 用户偏好时区，回退浏览器本地时区）转换为当日 23:59:59 的 UTC ISO 字符串。
 * 与 `formatDate` / `toDateInputValue` 构成严格闭环，避免反复编辑产生跨天偏移。
 */
export function endOfDayToUTCISO(
  dateStr?: string | null,
  timeZone?: string
): string | null {
  if (!dateStr) return null
  const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(dateStr.trim())
  if (!match) return null
  const y = Number(match[1])
  const m = Number(match[2])
  const d = Number(match[3])
  const tz = resolveTimeZone(timeZone)
  if (!tz) {
    const localEnd = new Date(y, m - 1, d, 23, 59, 59, 0)
    return Number.isNaN(localEnd.getTime()) ? null : localEnd.toISOString()
  }
  try {
    const wallUTC = Date.UTC(y, m - 1, d, 23, 59, 59, 0)
    const off1 = getTimeZoneOffsetMs(new Date(wallUTC), tz)
    const guess1 = wallUTC - off1
    const off2 = getTimeZoneOffsetMs(new Date(guess1), tz)
    return new Date(wallUTC - off2).toISOString()
  } catch {
    const localEnd = new Date(y, m - 1, d, 23, 59, 59, 0)
    return Number.isNaN(localEnd.getTime()) ? null : localEnd.toISOString()
  }
}

/** 按当前语言区域格式化数字 */
export function formatNumber(value: number) {
  return new Intl.NumberFormat(getAppLocale()).format(value)
}

/** 字节大小人类可读格式化 */
export function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes < 0) return '0 B'
  if (bytes < 1024) return `${formatNumber(bytes)} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  if (bytes < 1024 * 1024 * 1024) {
    return `${(bytes / (1024 * 1024)).toFixed(2)} MB`
  }
  return `${(bytes / (1024 * 1024 * 1024)).toFixed(2)} GB`
}

/** 复制文本到剪贴板并给出统一成功/失败提示 */
export async function copyToClipboard(text: string): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(text)
    toast.success(i18n.t('common.copied'))
    return true
  } catch {
    toast.error(i18n.t('common.copyFailed'))
    return false
  }
}
