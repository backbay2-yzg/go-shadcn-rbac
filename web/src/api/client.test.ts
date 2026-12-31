import axios, { AxiosError, type InternalAxiosRequestConfig } from 'axios'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { tokenStorage } from '@/lib/token'
import {
  ApiError,
  ErrorCode,
  isSessionExpiredError,
  onAccessRestriction,
  onUnauthorized,
  refreshAccessTokenSingleFlight,
  request,
} from './client'

function makeAxiosError(
  config: InternalAxiosRequestConfig,
  status: number,
  code: number,
  message = 'error'
) {
  return new AxiosError(message, 'ERR_BAD_REQUEST', config, null, {
    status,
    statusText: 'Unauthorized',
    headers: {},
    config,
    data: {
      code,
      message,
      data: null,
      requestId: 'req-test',
    },
  })
}

describe('api client unauthorized handling', () => {
  const unauthorizedSpy = vi.fn()

  beforeEach(() => {
    unauthorizedSpy.mockReset()
    tokenStorage.clear()
    onUnauthorized(unauthorizedSpy)
  })

  afterEach(() => {
    onUnauthorized(() => {})
    onAccessRestriction(() => {})
    tokenStorage.clear()
    vi.restoreAllMocks()
  })

  it('triggers onUnauthorized only once for concurrent 40102 responses', async () => {
    tokenStorage.set('kicked-token', 'kicked-refresh')
    const adapter = vi.fn(
      (config: InternalAxiosRequestConfig) =>
        new Promise<never>((_resolve, reject) => {
          setTimeout(() => {
            reject(
              makeAxiosError(
                config,
                401,
                ErrorCode.SessionInvalid,
                '登录状态已失效'
              )
            )
          }, 10)
        })
    )

    const results = await Promise.allSettled([
      request({ method: 'GET', url: '/auth/me', adapter }),
      request({ method: 'GET', url: '/auth/menus', adapter }),
      request({ method: 'GET', url: '/system/users', adapter }),
    ])

    expect(results.every((r) => r.status === 'rejected')).toBe(true)
    expect(unauthorizedSpy).toHaveBeenCalledTimes(1)
    expect(tokenStorage.getAccess()).toBe('')
  })

  it('ignores a delayed 40102 from a stale token after the user signs in again', async () => {
    tokenStorage.set('old-token', 'old-refresh')
    let rejectSlow!: (err: unknown) => void
    const adapter = vi.fn(
      (config: InternalAxiosRequestConfig) =>
        new Promise<never>((_resolve, reject) => {
          rejectSlow = () =>
            reject(
              makeAxiosError(
                config,
                401,
                ErrorCode.SessionInvalid,
                '登录状态已失效'
              )
            )
        })
    )

    const slowReq = request({ method: 'GET', url: '/system/users', adapter })
    // 等待请求拦截器已把 old-token 写入 config 并进入 adapter
    await vi.waitFor(() => expect(adapter).toHaveBeenCalledTimes(1))

    // 模拟用户在旧请求返回前完成了重新登录
    tokenStorage.set('fresh-token', 'fresh-refresh')
    rejectSlow(null)

    await expect(slowReq).rejects.toBeInstanceOf(ApiError)
    expect(unauthorizedSpy).not.toHaveBeenCalled()
    expect(tokenStorage.getAccess()).toBe('fresh-token')
  })

  it('skips global unauthorized handler when skipUnauthorized is true', async () => {
    tokenStorage.set('active-token', 'active-refresh')
    const adapter = vi.fn((config: InternalAxiosRequestConfig) =>
      Promise.reject(
        makeAxiosError(config, 401, ErrorCode.SessionInvalid, '登录状态已失效')
      )
    )

    let caught: unknown
    try {
      await request({
        method: 'POST',
        url: '/auth/logout',
        skipUnauthorized: true,
        adapter,
      })
    } catch (err) {
      caught = err
    }

    expect(isSessionExpiredError(caught)).toBe(true)
    expect(unauthorizedSpy).not.toHaveBeenCalled()
    expect(tokenStorage.getAccess()).toBe('active-token')
  })

  it('does not treat BadCredentials (40103) as session expiry', async () => {
    tokenStorage.set('active-token', 'active-refresh')
    const adapter = vi.fn((config: InternalAxiosRequestConfig) =>
      Promise.reject(
        makeAxiosError(config, 401, ErrorCode.BadCredentials, '密码错误')
      )
    )

    let caught: unknown
    try {
      await request({ method: 'POST', url: '/auth/verify-password', adapter })
    } catch (err) {
      caught = err
    }

    expect(caught).toBeInstanceOf(ApiError)
    expect(isSessionExpiredError(caught)).toBe(false)
    expect(unauthorizedSpy).not.toHaveBeenCalled()
    expect(tokenStorage.getAccess()).toBe('active-token')
  })

  it('deduplicates onUnauthorized when concurrent 40101 token refreshes fail', async () => {
    tokenStorage.set('expired-token', 'expired-refresh')
    vi.spyOn(axios, 'post').mockRejectedValue(new Error('refresh invalid'))
    const adapter = vi.fn((config: InternalAxiosRequestConfig) =>
      Promise.reject(
        makeAxiosError(config, 401, ErrorCode.TokenExpired, '令牌已过期')
      )
    )

    const results = await Promise.allSettled([
      request({ method: 'GET', url: '/system/users', adapter }),
      request({ method: 'GET', url: '/system/roles', adapter }),
    ])

    expect(results.every((r) => r.status === 'rejected')).toBe(true)
    expect(unauthorizedSpy).toHaveBeenCalledTimes(1)
    expect(tokenStorage.getAccess()).toBe('')
  })

  it('aborts refresh write-back if session changed while refresh was in flight', async () => {
    tokenStorage.set('old-access', 'old-refresh')
    let resolveRefresh!: (val: unknown) => void
    const postSpy = vi.spyOn(axios, 'post').mockImplementation(
      () =>
        new Promise((resolve) => {
          resolveRefresh = resolve
        })
    )

    const refreshPromise = refreshAccessTokenSingleFlight()
    await vi.waitFor(() => expect(postSpy).toHaveBeenCalledTimes(1))
    // Verify timeout and Accept-Language options are passed
    expect(postSpy.mock.calls[0]?.[2]).toMatchObject({
      timeout: 20_000,
      headers: expect.objectContaining({
        'Accept-Language': expect.any(String),
      }),
    })

    // User switches account while refresh is in flight
    tokenStorage.set('new-user-access', 'new-user-refresh')
    resolveRefresh({
      data: {
        code: 0,
        message: 'ok',
        requestId: 'r1',
        data: {
          accessToken: 'stale-refreshed-access',
          refreshToken: 'stale-refreshed-refresh',
        },
      },
    })

    await expect(refreshPromise).rejects.toThrow(
      'session changed during refresh'
    )
    expect(tokenStorage.getAccess()).toBe('new-user-access')
    expect(tokenStorage.getRefresh()).toBe('new-user-refresh')
  })

  it('notifies access restriction callback on runtime 40304 MFASetupRequired', async () => {
    const restrictionSpy = vi.fn()
    onAccessRestriction(restrictionSpy)
    tokenStorage.set('active-token', 'active-refresh')

    const adapter = vi.fn((config: InternalAxiosRequestConfig) =>
      Promise.reject(
        makeAxiosError(config, 403, ErrorCode.MFASetupRequired, '请先绑定 MFA')
      )
    )

    await expect(
      request({ method: 'GET', url: '/system/users', adapter })
    ).rejects.toMatchObject({ code: ErrorCode.MFASetupRequired })
    expect(restrictionSpy).toHaveBeenCalledWith(ErrorCode.MFASetupRequired)
    expect(unauthorizedSpy).not.toHaveBeenCalled()
  })

  it('surfaces 40305 DemoMode error without triggering unauthorized or access restriction callbacks', async () => {
    const restrictionSpy = vi.fn()
    onAccessRestriction(restrictionSpy)
    tokenStorage.set('active-token', 'active-refresh')

    const adapter = vi.fn((config: InternalAxiosRequestConfig) =>
      Promise.reject(
        makeAxiosError(
          config,
          403,
          ErrorCode.DemoMode,
          '演示模式已开启，禁止修改或删除数据'
        )
      )
    )

    await expect(
      request({ method: 'DELETE', url: '/system/users/1', adapter })
    ).rejects.toMatchObject({
      code: ErrorCode.DemoMode,
      status: 403,
    })
    expect(restrictionSpy).not.toHaveBeenCalled()
    expect(unauthorizedSpy).not.toHaveBeenCalled()
  })
})
