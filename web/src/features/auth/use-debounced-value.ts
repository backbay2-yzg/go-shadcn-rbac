import { useEffect, useState } from 'react'

/** 轻量防抖值 Hook，用于输入租户编码时避免每次击键触发公开配置请求 */
export function useDebouncedValue<T>(value: T, delayMs = 250): T {
  const [debounced, setDebounced] = useState(value)

  useEffect(() => {
    const timer = window.setTimeout(() => setDebounced(value), delayMs)
    return () => window.clearTimeout(timer)
  }, [value, delayMs])

  return debounced
}
