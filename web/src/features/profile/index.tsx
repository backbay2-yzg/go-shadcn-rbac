import { useMemo, useRef } from 'react'
import { z } from 'zod'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { authApi } from '@/api'
import { isSupportedLocale, setAppLocale } from '@/i18n'
import { AlertTriangle, LogOut, Upload } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import type { LoginLog, OnlineSession, PageParams } from '@/api/types'
import { useAuthStore } from '@/stores/auth-store'
import { formatDateTime } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'
import { useListQuery } from '@/hooks/use-list-query'
import { Avatar, AvatarFallback, AvatarImage } from '@/components/ui/avatar'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Form } from '@/components/ui/form'
import { Main } from '@/components/layout/main'
import { DataTable, type Column } from '@/components/pro/data-table'
import { ConfirmButton } from '@/components/pro/dialogs'
import {
  PasswordField,
  SelectField,
  TextField,
} from '@/components/pro/form-fields'
import { PageHeader } from '@/components/pro/page-header'
import { MFACard } from './mfa-card'
import { SocialBindingsCard } from './social-card'

interface ProfileValues {
  nickname: string
  email: string
  phone: string
  avatar: string
  gender: number
  locale: string
  timezone: string
}

interface PasswordValues {
  oldPassword: string
  newPassword: string
  confirm: string
}

export function ProfilePage() {
  const { t } = useTranslation()
  const qc = useQueryClient()
  const me = useAuthStore((s) => s.me)!
  const load = useAuthStore((s) => s.load)
  const avatarInputRef = useRef<HTMLInputElement>(null)
  const mustChangePwd = Boolean(me.user.mustChangePwd)
  const mfaSetupRequired = Boolean(me.user.mfaSetupRequired)
  const restricted = mustChangePwd || mfaSetupRequired

  const profileSchema = useMemo(
    () =>
      z.object({
        nickname: z.string().min(1, t('validation.requiredNickname')).max(64),
        email: z.union([z.literal(''), z.email(t('validation.invalidEmail'))]),
        phone: z.string().max(32),
        avatar: z.string().max(512),
        gender: z.number(),
        locale: z.string(),
        timezone: z.string().max(64),
      }),
    [t]
  )

  const pwdSchema = useMemo(
    () =>
      z
        .object({
          oldPassword: z.string().min(1, t('validation.requiredOldPassword')),
          newPassword: z
            .string()
            .min(6, t('validation.minNewPassword'))
            .max(64),
          confirm: z.string(),
        })
        .refine((v) => v.newPassword === v.confirm, {
          path: ['confirm'],
          message: t('validation.passwordMismatch'),
        }),
    [t]
  )

  const profileForm = useForm<ProfileValues>({
    resolver: zodResolver(profileSchema),
    defaultValues: {
      nickname: me.user.nickname,
      email: me.user.email,
      phone: me.user.phone,
      avatar: me.user.avatar,
      gender: me.user.gender,
      locale: me.user.locale || '__default__',
      timezone: me.user.timezone,
    },
  })
  const pwdForm = useForm<PasswordValues>({
    resolver: zodResolver(pwdSchema),
    defaultValues: { oldPassword: '', newPassword: '', confirm: '' },
  })

  const { data: mySessions = [], isFetching: sessionsFetching } = useQuery({
    queryKey: ['my-sessions'],
    queryFn: authApi.listMySessions,
    enabled: !restricted,
  })

  const loginLogs = useListQuery<PageParams, LoginLog>(
    'my-login-logs',
    authApi.listMyLoginLogs,
    {},
    { enabled: !restricted }
  )

  const avatarMut = useMutation({
    mutationFn: authApi.uploadMyAvatar,
    onSuccess: async (res) => {
      profileForm.setValue('avatar', res.avatar)
      toast.success(t('profile.avatarUploaded'))
      await load()
    },
  })

  const profileMut = useMutation({
    meta: { silent: true },
    mutationFn: (v: ProfileValues) => {
      const locale =
        v.locale === '__default__' ? '' : (v.locale as '' | 'zh-CN' | 'en-US')
      return authApi.updateProfile({
        nickname: v.nickname,
        email: v.email,
        phone: v.phone,
        avatar: v.avatar,
        gender: v.gender as 0 | 1 | 2,
        locale,
        timezone: v.timezone.trim(),
      })
    },
    onSuccess: async (_res, v) => {
      if (v.locale !== '__default__' && isSupportedLocale(v.locale)) {
        await setAppLocale(v.locale)
      }
      toast.success(t('profile.profileUpdated'))
      await load()
    },
    onError: (e) => handleServerError(e, profileForm),
  })

  const pwdMut = useMutation({
    meta: { silent: true },
    mutationFn: (v: PasswordValues) =>
      authApi.changePassword({
        oldPassword: v.oldPassword,
        newPassword: v.newPassword,
      }),
    onSuccess: async () => {
      toast.success(t('profile.passwordChanged'))
      pwdForm.reset()
      await load()
      void qc.invalidateQueries({ queryKey: ['my-sessions'] })
    },
    onError: (e) => handleServerError(e, pwdForm),
  })

  const revokeMut = useMutation({
    mutationFn: authApi.revokeMySession,
    onSuccess: () => {
      toast.success(t('profile.sessionRevoked'))
      void qc.invalidateQueries({ queryKey: ['my-sessions'] })
    },
  })

  const initials = (me.user.nickname || me.user.username)
    .slice(0, 2)
    .toUpperCase()

  const sessionColumns: Column<OnlineSession>[] = [
    {
      key: 'ip',
      title: 'IP',
      render: (r) => (
        <div className='flex items-center gap-2'>
          <span className='font-mono text-xs'>{r.ip}</span>
          {r.current && <Badge>{t('profile.currentSession')}</Badge>}
        </div>
      ),
    },
    {
      key: 'userAgent',
      title: t('profile.device'),
      render: (r) => (
        <span
          className='block max-w-64 truncate text-xs text-muted-foreground'
          title={r.userAgent}
        >
          {r.userAgent || '-'}
        </span>
      ),
    },
    {
      key: 'lastActiveAt',
      title: t('profile.lastActiveAt'),
      render: (r) => formatDateTime(r.lastActiveAt),
    },
    {
      key: 'actions',
      title: t('common.actions'),
      className: 'text-end',
      render: (r) =>
        r.current ? null : (
          <ConfirmButton
            title={t('profile.revokeTitle')}
            description={t('profile.revokeDesc', { ip: r.ip })}
            destructive
            onConfirm={() => revokeMut.mutateAsync(r.id)}
          >
            <Button
              size='icon'
              variant='ghost'
              title={t('profile.revokeAction')}
            >
              <LogOut className='size-4 text-destructive' />
            </Button>
          </ConfirmButton>
        ),
    },
  ]

  const loginLogColumns: Column<LoginLog>[] = [
    {
      key: 'createdAt',
      title: t('profile.loginTime'),
      render: (r) => formatDateTime(r.createdAt),
    },
    {
      key: 'ip',
      title: 'IP',
      render: (r) => <span className='font-mono text-xs'>{r.ip}</span>,
    },
    {
      key: 'status',
      title: t('common.status'),
      render: (r) => (
        <Badge variant={r.status === 1 ? 'default' : 'destructive'}>
          {t(`dict.sys_login_status.${r.status}`)}
        </Badge>
      ),
    },
    {
      key: 'message',
      title: t('profile.loginMessage'),
      render: (r) => r.message || '-',
    },
  ]

  return (
    <Main className='flex flex-1 flex-col gap-4'>
      <PageHeader
        title={t('profile.title')}
        description={t('profile.description')}
      />
      {mustChangePwd && (
        <div
          role='alert'
          className='flex items-start gap-3 rounded-lg border border-amber-500/40 bg-amber-500/10 p-4 text-sm text-amber-900 dark:text-amber-200'
        >
          <AlertTriangle className='mt-0.5 size-4 shrink-0' />
          <div>
            <div className='font-medium'>{t('profile.mustChangePwdTitle')}</div>
            <p className='mt-0.5 opacity-90'>
              {t('profile.mustChangePwdDesc')}
            </p>
          </div>
        </div>
      )}
      {!mustChangePwd && mfaSetupRequired && (
        <div
          role='alert'
          className='flex items-start gap-3 rounded-lg border border-amber-500/40 bg-amber-500/10 p-4 text-sm text-amber-900 dark:text-amber-200'
        >
          <AlertTriangle className='mt-0.5 size-4 shrink-0' />
          <div>
            <div className='font-medium'>
              {t('profile.mfaSetupRequiredTitle')}
            </div>
            <p className='mt-0.5 opacity-90'>
              {t('profile.mfaSetupRequiredDesc')}
            </p>
          </div>
        </div>
      )}
      <div className='grid gap-4 lg:grid-cols-3'>
        <Card>
          <CardHeader>
            <CardTitle>{t('profile.accountInfo')}</CardTitle>
          </CardHeader>
          <CardContent className='grid gap-4 text-sm'>
            <div className='flex items-center gap-4'>
              <Avatar className='size-16'>
                <AvatarImage src={me.user.avatar} alt={me.user.nickname} />
                <AvatarFallback className='text-base font-medium'>
                  {initials}
                </AvatarFallback>
              </Avatar>
              <div className='grid gap-1.5'>
                <div className='font-medium'>{me.user.nickname}</div>
                <input
                  ref={avatarInputRef}
                  type='file'
                  accept='image/png,image/jpeg,image/gif,image/webp'
                  className='hidden'
                  onChange={(e) => {
                    const f = e.target.files?.[0]
                    if (f) avatarMut.mutate(f)
                    e.target.value = ''
                  }}
                />
                <Button
                  size='sm'
                  variant='outline'
                  disabled={restricted || avatarMut.isPending}
                  onClick={() => avatarInputRef.current?.click()}
                >
                  <Upload className='size-3.5' />
                  {t('profile.uploadAvatar')}
                </Button>
              </div>
            </div>
            <Row label={t('profile.username')} value={me.user.username} />
            <Row label={t('profile.tenant')} value={me.tenant.name} />
            <Row label={t('profile.dept')} value={me.user.deptName || '-'} />
            <div className='flex items-start justify-between gap-2'>
              <span className='text-muted-foreground'>
                {t('profile.roles')}
              </span>
              <div className='flex flex-wrap justify-end gap-1'>
                {me.roles.map((r) => (
                  <Badge key={r} variant='secondary'>
                    {r}
                  </Badge>
                ))}
              </div>
            </div>
          </CardContent>
        </Card>
        <Card>
          <CardHeader>
            <CardTitle>{t('profile.basicInfo')}</CardTitle>
            <CardDescription>{t('profile.basicInfoDesc')}</CardDescription>
          </CardHeader>
          <CardContent>
            <Form {...profileForm}>
              <form
                onSubmit={profileForm.handleSubmit((v) => profileMut.mutate(v))}
                className='grid gap-4'
              >
                <TextField
                  control={profileForm.control}
                  name='nickname'
                  label={t('profile.nickname')}
                  required
                  disabled={restricted}
                />
                <TextField
                  control={profileForm.control}
                  name='phone'
                  label={t('profile.phone')}
                  placeholder={t('profile.phonePlaceholder')}
                  disabled={restricted}
                />
                <TextField
                  control={profileForm.control}
                  name='email'
                  label={t('profile.email')}
                  disabled={restricted}
                />
                <SelectField
                  control={profileForm.control}
                  name='gender'
                  label={t('profile.gender')}
                  numeric
                  disabled={restricted}
                  options={[
                    { label: t('dict.sys_user_gender.0'), value: '0' },
                    { label: t('dict.sys_user_gender.1'), value: '1' },
                    { label: t('dict.sys_user_gender.2'), value: '2' },
                  ]}
                />
                <SelectField
                  control={profileForm.control}
                  name='locale'
                  label={t('profile.locale')}
                  disabled={restricted}
                  options={[
                    { label: t('common.followDefault'), value: '__default__' },
                    { label: t('common.zhCN'), value: 'zh-CN' },
                    { label: t('common.enUS'), value: 'en-US' },
                  ]}
                />
                <TextField
                  control={profileForm.control}
                  name='timezone'
                  label={t('profile.timezone')}
                  placeholder={t('profile.timezonePlaceholder')}
                  disabled={restricted}
                />
                <Button
                  type='submit'
                  disabled={restricted || profileMut.isPending}
                >
                  {t('common.save')}
                </Button>
              </form>
            </Form>
          </CardContent>
        </Card>
        <Card>
          <CardHeader>
            <CardTitle>{t('profile.changePassword')}</CardTitle>
            <CardDescription>{t('profile.changePasswordDesc')}</CardDescription>
          </CardHeader>
          <CardContent>
            <Form {...pwdForm}>
              <form
                onSubmit={pwdForm.handleSubmit((v) => pwdMut.mutate(v))}
                className='grid gap-4'
              >
                <PasswordField
                  control={pwdForm.control}
                  name='oldPassword'
                  label={t('profile.oldPassword')}
                  required
                />
                <PasswordField
                  control={pwdForm.control}
                  name='newPassword'
                  label={t('profile.newPassword')}
                  required
                />
                <PasswordField
                  control={pwdForm.control}
                  name='confirm'
                  label={t('profile.confirmPassword')}
                  required
                />
                <Button type='submit' disabled={pwdMut.isPending}>
                  {t('profile.changePassword')}
                </Button>
              </form>
            </Form>
          </CardContent>
        </Card>
      </div>

      {!mustChangePwd && (
        <div className='grid gap-4 lg:grid-cols-2'>
          <MFACard />
          {!restricted && <SocialBindingsCard />}
        </div>
      )}

      {!restricted && (
        <div className='grid gap-4 lg:grid-cols-2'>
          <Card>
            <CardHeader>
              <CardTitle>{t('profile.mySessions')}</CardTitle>
              <CardDescription>{t('profile.mySessionsDesc')}</CardDescription>
            </CardHeader>
            <CardContent>
              <DataTable
                columns={sessionColumns}
                data={mySessions}
                rowKey={(r) => r.id}
                loading={sessionsFetching}
              />
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle>{t('profile.myLoginLogs')}</CardTitle>
              <CardDescription>{t('profile.myLoginLogsDesc')}</CardDescription>
            </CardHeader>
            <CardContent>
              <DataTable
                columns={loginLogColumns}
                data={loginLogs.data?.items ?? []}
                rowKey={(r) => r.id}
                loading={loginLogs.isFetching}
                pagination={loginLogs.pagination}
              />
            </CardContent>
          </Card>
        </div>
      )}
    </Main>
  )
}

function Row({ label, value }: { label: string; value: string }) {
  return (
    <div className='flex justify-between gap-2'>
      <span className='text-muted-foreground'>{label}</span>
      <span className='truncate font-medium'>{value}</span>
    </div>
  )
}
