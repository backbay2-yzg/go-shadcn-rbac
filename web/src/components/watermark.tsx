import { useMemo } from 'react'
import { useAuthStore } from '@/stores/auth-store'
import { useUIPrefsStore } from '@/stores/ui-prefs-store'

/**
 * 轻量 Canvas 平铺水印覆盖层（用户名 + 租户 + 日期），不拦截任何交互事件。
 */
export function WatermarkOverlay() {
  const enabled = useUIPrefsStore((s) => s.watermark)
  const me = useAuthStore((s) => s.me)

  const dataUrl = useMemo(() => {
    if (!enabled || !me || typeof document === 'undefined') return ''
    const canvas = document.createElement('canvas')
    canvas.width = 280
    canvas.height = 180
    const ctx = canvas.getContext('2d')
    if (!ctx) return ''
    const today = new Date().toISOString().slice(0, 10)
    const line1 = `${me.user.nickname || me.user.username} (${me.user.username})`
    const line2 = `${me.tenant.name} · ${today}`
    ctx.translate(140, 90)
    ctx.rotate((-24 * Math.PI) / 180)
    ctx.font = '13px system-ui, -apple-system, sans-serif'
    ctx.fillStyle = 'rgba(128, 128, 128, 0.14)'
    ctx.textAlign = 'center'
    ctx.fillText(line1, 0, -6, 256)
    ctx.fillText(line2, 0, 14, 256)
    return canvas.toDataURL('image/png')
  }, [enabled, me])

  if (!enabled || !dataUrl) return null

  return (
    <div
      aria-hidden='true'
      className='pointer-events-none fixed inset-0 z-[60]'
      style={{ backgroundImage: `url(${dataUrl})`, backgroundRepeat: 'repeat' }}
    />
  )
}
