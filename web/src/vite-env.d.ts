/// <reference types="vite/client" />

interface ImportMetaEnv {
  readonly VITE_API_BASE_URL?: string
  readonly VITE_API_TIMEOUT_MS?: string
  readonly VITE_DEMO_MODE?: string
  readonly VITE_DEMO_USERNAME?: string
  readonly VITE_DEMO_PASSWORD?: string
  readonly VITE_DEMO_TENANT_CODE?: string
}

interface ImportMeta {
  readonly env: ImportMetaEnv
}
