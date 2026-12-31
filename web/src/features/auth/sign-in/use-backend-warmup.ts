import { useCallback, useEffect, useState } from 'react'

export type WarmupPhase = 'idle' | 'waking' | 'ready' | 'error'

export interface UseBackendWarmupOptions {
  /** 是否已成功拿到后端公开配置 */
  hasData: boolean
  /** 公开配置请求是否仍在加载/重试中 */
  isFetching: boolean
  /** 公开配置请求是否已全部重试失败 */
  isError: boolean
  /** 重试连接回调 */
  refetch: () => Promise<unknown>
  /** 超过该毫秒数仍未收到响应时进入 waking 提示，避免本地/热实例闪烁（默认 1200ms） */
  slowThresholdMs?: number
}

export interface BackendWarmupState {
  phase: WarmupPhase
  elapsedSeconds: number
  retry: () => void
}

/**
 * 监控登录页首次连接后端（GET /public/config 同时唤醒云实例与 Neon PostgreSQL）：
 * - 正常热服务（< 1.2s）保持 idle，零界面打扰；
 * - 免费云实例休眠冷启动（> 1.2s）切为 waking 并展示等待秒数；
 * - 唤醒成功后切为 ready；连接失败则展示 error 与手动重试按钮。
 */
export function useBackendWarmup({
  hasData,
  isFetching,
  isError,
  refetch,
  slowThresholdMs = 1_200,
}: UseBackendWarmupOptions): BackendWarmupState {
  const [experiencedDelay, setExperiencedDelay] = useState(false)
  const [elapsedSeconds, setElapsedSeconds] = useState(0)

  useEffect(() => {
    if (hasData || !isFetching) return

    const startedAt = Date.now()
    let intervalId: number | undefined

    const markWaking = () => {
      setExperiencedDelay(true)
      setElapsedSeconds(
        Math.max(1, Math.round((Date.now() - startedAt) / 1_000))
      )
      intervalId = window.setInterval(() => {
        setElapsedSeconds(
          Math.max(1, Math.round((Date.now() - startedAt) / 1_000))
        )
      }, 1_000)
    }

    const timeoutId = window.setTimeout(
      markWaking,
      Math.max(0, slowThresholdMs)
    )

    return () => {
      window.clearTimeout(timeoutId)
      if (intervalId !== undefined) window.clearInterval(intervalId)
    }
  }, [hasData, isFetching, slowThresholdMs])

  const retry = useCallback(() => {
    setExperiencedDelay(true)
    setElapsedSeconds(0)
    void refetch()
  }, [refetch])

  let phase: WarmupPhase = 'idle'
  if (hasData) {
    phase = experiencedDelay ? 'ready' : 'idle'
  } else if (isError && !isFetching) {
    phase = 'error'
  } else if (experiencedDelay) {
    phase = 'waking'
  }

  return { phase, elapsedSeconds, retry }
}
