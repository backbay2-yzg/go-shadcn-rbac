import { i18n } from '@/i18n'
import { toast } from 'sonner'
import { isSafeHttpUrl } from '@/components/layout/menu-utils'

/**
 * 校验下载链接安全性：
 * - 允许站内相对路径（以单 `/` 开头，排除协议相对 `//` 与反斜杠 `/\`，兼容本地存储 `/api/v1/public/files/ticket/...`）；
 * - 或标准 `http://` / `https://` 绝对 URL（兼容 S3 预签名下载）。
 */
export function isSafeDownloadUrl(url?: string): boolean {
  if (!url) return false
  const trimmed = url.trim()
  if (!trimmed) return false
  if (
    trimmed.startsWith('/') &&
    !trimmed.startsWith('//') &&
    !trimmed.startsWith('/\\')
  ) {
    return true
  }
  return isSafeHttpUrl(trimmed)
}

/** 触发 Blob 对象本地下载并延后释放 Object URL */
export function triggerBlobDownload(blob: Blob, filename: string): void {
  const blobUrl = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = blobUrl
  a.download = filename
  document.body.appendChild(a)
  a.click()
  a.remove()
  setTimeout(() => URL.revokeObjectURL(blobUrl), 1000)
}

/** 触发安全 URL 下载（拒绝 javascript:/data: 等非法协议） */
export function triggerUrlDownload(url: string, filename?: string): boolean {
  if (!isSafeDownloadUrl(url)) {
    toast.error(i18n.t('common.invalidUrl'))
    return false
  }
  const a = document.createElement('a')
  a.href = url.trim()
  if (filename) a.download = filename
  a.rel = 'noopener noreferrer'
  document.body.appendChild(a)
  a.click()
  a.remove()
  return true
}
