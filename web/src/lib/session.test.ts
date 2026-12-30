import { describe, expect, it } from 'vitest'
import { isSafeDownloadUrl } from './download'
import { endOfDayToUTCISO, formatBytes, toDateInputValue } from './format'
import { buildSignInSearch, isAuthRoutePath, sanitizeRedirect } from './session'

describe('session redirect helpers', () => {
  describe('isAuthRoutePath', () => {
    it('matches auth routes and their nested paths', () => {
      expect(isAuthRoutePath('/sign-in')).toBe(true)
      expect(isAuthRoutePath('/sign-in/')).toBe(true)
      expect(isAuthRoutePath('/sign-up')).toBe(true)
      expect(isAuthRoutePath('/forgot-password')).toBe(true)
      expect(isAuthRoutePath('/oauth/callback')).toBe(true)
      expect(isAuthRoutePath('/oauth/callback/github')).toBe(true)
    })

    it('does not match normal app paths or similar prefixes', () => {
      expect(isAuthRoutePath('/')).toBe(false)
      expect(isAuthRoutePath('/system/users')).toBe(false)
      expect(isAuthRoutePath('/sign-in-logs')).toBe(false)
      expect(isAuthRoutePath('/profile')).toBe(false)
    })
  })

  describe('sanitizeRedirect', () => {
    it('keeps valid same-origin relative paths including query and hash', () => {
      expect(sanitizeRedirect('/')).toBe('/')
      expect(sanitizeRedirect('/system/users')).toBe('/system/users')
      expect(sanitizeRedirect('/system/users?page=2&keyword=admin#top')).toBe(
        '/system/users?page=2&keyword=admin#top'
      )
    })

    it('rejects external URLs, protocol-relative URLs, backslash bypasses, and non-relative inputs', () => {
      expect(sanitizeRedirect(undefined)).toBeUndefined()
      expect(sanitizeRedirect('')).toBeUndefined()
      expect(sanitizeRedirect('   ')).toBeUndefined()
      expect(sanitizeRedirect('https://evil.example/phish')).toBeUndefined()
      expect(sanitizeRedirect('//evil.example/phish')).toBeUndefined()
      expect(sanitizeRedirect('/\\evil.example/phish')).toBeUndefined()
      expect(sanitizeRedirect('javascript:alert(1)')).toBeUndefined()
      expect(sanitizeRedirect('system/users')).toBeUndefined()
    })

    it('rejects auth routes and 401 page', () => {
      expect(sanitizeRedirect('/sign-in')).toBeUndefined()
      expect(sanitizeRedirect('/sign-in/')).toBeUndefined()
      expect(sanitizeRedirect('/sign-up')).toBeUndefined()
      expect(sanitizeRedirect('/forgot-password')).toBeUndefined()
      expect(sanitizeRedirect('/oauth/callback?code=123')).toBeUndefined()
      expect(sanitizeRedirect('/401')).toBeUndefined()
    })

    it('unwraps nested /sign-in?redirect=... chains back to the inner app path', () => {
      expect(sanitizeRedirect('/sign-in?redirect=%2Fsystem%2Fusers')).toBe(
        '/system/users'
      )
      expect(
        sanitizeRedirect(
          '/sign-in?redirect=%2Fsign-in%3Fredirect%3D%252Fsign-in%253Fredirect%253D%25252Fsystem%25252Fusers'
        )
      ).toBe('/system/users')
      expect(
        sanitizeRedirect('/sign-in?redirect=%2Fsystem%2Fusers%3Fpage%3D2')
      ).toBe('/system/users?page=2')
    })

    it('returns undefined when nested redirect points to an auth route or exceeds max depth', () => {
      expect(sanitizeRedirect('/sign-in?redirect=%2Fsign-up')).toBeUndefined()
      expect(
        sanitizeRedirect(
          '/sign-in?redirect=%2Fsign-in%3Fredirect%3D%252Fsystem%252Fusers',
          1
        )
      ).toBeUndefined()
    })
  })

  describe('buildSignInSearch', () => {
    it('omits redirect for root or invalid targets and preserves valid paths', () => {
      expect(buildSignInSearch('/')).toEqual({})
      expect(buildSignInSearch('/sign-in')).toEqual({})
      expect(buildSignInSearch('/sign-in?redirect=%2F')).toEqual({})
      expect(buildSignInSearch('/?tab=1')).toEqual({ redirect: '/?tab=1' })
      expect(buildSignInSearch('/system/users?page=2')).toEqual({
        redirect: '/system/users?page=2',
      })
      expect(buildSignInSearch('/sign-in?redirect=%2Fsystem%2Fusers')).toEqual({
        redirect: '/system/users',
      })
    })
  })

  describe('download URL validation & timezone date round-trip', () => {
    it('allows safe relative ticket paths and http(s) URLs while rejecting unsafe schemes', () => {
      expect(isSafeDownloadUrl('/api/v1/public/files/ticket/abc123')).toBe(true)
      expect(
        isSafeDownloadUrl(
          'https://s3.example.com/bucket/a.pdf?X-Amz-Signature=1'
        )
      ).toBe(true)
      expect(isSafeDownloadUrl('http://localhost:9000/test.txt')).toBe(true)
      expect(isSafeDownloadUrl('//evil.example/a.exe')).toBe(false)
      expect(isSafeDownloadUrl('/\\evil.example/a.exe')).toBe(false)
      expect(isSafeDownloadUrl('javascript:alert(1)')).toBe(false)
      expect(
        isSafeDownloadUrl('data:text/html,<script>alert(1)</script>')
      ).toBe(false)
      expect(isSafeDownloadUrl('')).toBe(false)
    })

    it('round-trips tenant expireDate across timezones without +1 day drift', () => {
      const shanghaiISO = endOfDayToUTCISO('2026-12-31', 'Asia/Shanghai')
      expect(shanghaiISO).toBe('2026-12-31T15:59:59.000Z')
      expect(toDateInputValue(shanghaiISO, 'Asia/Shanghai')).toBe('2026-12-31')

      const utcISO = endOfDayToUTCISO('2026-12-31', 'UTC')
      expect(utcISO).toBe('2026-12-31T23:59:59.000Z')
      expect(toDateInputValue(utcISO, 'UTC')).toBe('2026-12-31')

      const nyISO = endOfDayToUTCISO('2026-12-31', 'America/New_York')
      expect(nyISO).toBe('2027-01-01T04:59:59.000Z')
      expect(toDateInputValue(nyISO, 'America/New_York')).toBe('2026-12-31')
    })

    it('formats byte counts cleanly', () => {
      expect(formatBytes(0)).toBe('0 B')
      expect(formatBytes(512)).toBe('512 B')
      expect(formatBytes(1536)).toBe('1.5 KB')
      expect(formatBytes(2 * 1024 * 1024)).toBe('2.00 MB')
    })
  })
})
