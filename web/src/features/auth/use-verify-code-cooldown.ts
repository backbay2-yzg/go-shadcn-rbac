import { useEffect, useState } from 'react'

/** 验证码发送倒计时 Hook（供自助注册与找回密码共用） */
export function useVerifyCodeCooldown(defaultSeconds = 60) {
  const [cooldown, setCooldown] = useState(0)

  useEffect(() => {
    if (cooldown <= 0) return
    const timer = setTimeout(() => setCooldown((c) => c - 1), 1000)
    return () => clearTimeout(timer)
  }, [cooldown])

  const start = (seconds = defaultSeconds) => setCooldown(seconds)
  return { cooldown, start }
}
