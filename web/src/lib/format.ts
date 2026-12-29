import { format } from 'date-fns'

/** 格式化 ISO 时间为本地时间 */
export function formatDateTime(value?: string | null) {
  if (!value) return '-'
  try {
    return format(new Date(value), 'yyyy-MM-dd HH:mm:ss')
  } catch {
    return value
  }
}

export function formatDate(value?: string | null) {
  if (!value) return '-'
  try {
    return format(new Date(value), 'yyyy-MM-dd')
  } catch {
    return value
  }
}
