export interface DemoCredentials {
  tenantCode: string
  username: string
  password: string
}

/** 是否通过构建期环境变量提前声明为演示站点（后端冷启动唤醒前即可展示演示提示） */
export function isEnvDemoMode(): boolean {
  return String(import.meta.env.VITE_DEMO_MODE ?? '').toLowerCase() === 'true'
}

/** 返回演示账号默认值（可通过 VITE_DEMO_* 在构建期覆盖） */
export function getDemoCredentials(): DemoCredentials {
  return {
    tenantCode: (import.meta.env.VITE_DEMO_TENANT_CODE ?? '').trim(),
    username: (import.meta.env.VITE_DEMO_USERNAME ?? '').trim() || 'admin',
    password: import.meta.env.VITE_DEMO_PASSWORD || 'admin123',
  }
}
