import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { monitorApi } from '@/api'
import { translateMenu } from '@/i18n'
import { Activity, Building2, ShieldCheck, Users } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import {
  Bar,
  BarChart,
  CartesianGrid,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts'
import type { MenuItem } from '@/api/types'
import { useAuthStore } from '@/stores/auth-store'
import { formatNumber } from '@/lib/format'
import { getIcon } from '@/lib/icons'
import { Badge } from '@/components/ui/badge'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Main } from '@/components/layout/main'
import { extractEmbedUrl } from '@/components/layout/menu-utils'

function collectMenus(items: MenuItem[], out: MenuItem[] = []) {
  for (const m of items) {
    if (m.type === 'menu' && m.visible) out.push(m)
    if (m.children?.length) collectMenus(m.children, out)
  }
  return out
}

export function Dashboard() {
  const { t } = useTranslation()
  const me = useAuthStore((s) => s.me)
  const menus = useAuthStore((s) => s.menus)
  const { data: statsData } = useQuery({
    queryKey: ['dashboard-stats', me?.tenant.id ?? '', me?.user.id ?? ''],
    queryFn: monitorApi.getDashboardStats,
    enabled: !!me,
    staleTime: 30_000,
  })

  if (!me) return null
  const quick = collectMenus(menus)
  const hour = new Date().getHours()
  const greet =
    hour < 12
      ? t('dashboard.morning')
      : hour < 18
        ? t('dashboard.afternoon')
        : t('dashboard.evening')

  const kpis = [
    {
      icon: Users,
      label: t('dashboard.totalUsers'),
      value: statsData ? formatNumber(statsData.userCount) : '-',
      sub: me.tenant.name,
    },
    {
      icon: ShieldCheck,
      label: t('dashboard.totalRoles'),
      value: statsData
        ? formatNumber(statsData.roleCount)
        : formatNumber(me.roles.length),
      sub: me.roles.join(', ') || t('common.none'),
    },
    {
      icon: Building2,
      label: t('dashboard.totalDepts'),
      value: statsData ? formatNumber(statsData.deptCount) : '-',
      sub: me.user.deptName || t('dashboard.unassignedDept'),
    },
    {
      icon: Activity,
      label: t('dashboard.onlineSessions'),
      value: statsData ? formatNumber(statsData.onlineCount) : '-',
      sub: me.isSuperAdmin
        ? t('dashboard.superAdmin')
        : t('dashboard.grantedCodes'),
    },
  ]

  return (
    <Main className='flex flex-1 flex-col gap-4'>
      <div>
        <h2 className='text-2xl font-bold tracking-tight'>
          {t('dashboard.greeting', {
            greet,
            name: me.user.nickname || me.user.username,
          })}
        </h2>
        <p className='text-muted-foreground'>{t('dashboard.welcome')}</p>
      </div>
      <div className='grid gap-4 sm:grid-cols-2 lg:grid-cols-4'>
        {kpis.map((s) => (
          <Card key={s.label}>
            <CardHeader className='flex flex-row items-center justify-between space-y-0 pb-2'>
              <CardTitle className='text-sm font-medium'>{s.label}</CardTitle>
              <s.icon className='size-4 text-muted-foreground' />
            </CardHeader>
            <CardContent>
              <div className='truncate text-2xl font-bold'>{s.value}</div>
              <p className='truncate text-xs text-muted-foreground'>{s.sub}</p>
            </CardContent>
          </Card>
        ))}
      </div>

      {statsData && statsData.loginTrend.length > 0 && (
        <Card>
          <CardHeader>
            <CardTitle>{t('dashboard.loginTrendTitle')}</CardTitle>
            <CardDescription>{t('dashboard.loginTrendDesc')}</CardDescription>
          </CardHeader>
          <CardContent className='h-64'>
            <ResponsiveContainer width='100%' height='100%'>
              <BarChart data={statsData.loginTrend}>
                <CartesianGrid strokeDasharray='3 3' className='stroke-muted' />
                <XAxis dataKey='date' tick={{ fontSize: 12 }} />
                <YAxis allowDecimals={false} tick={{ fontSize: 12 }} />
                <Tooltip />
                <Bar
                  dataKey='success'
                  name={t('monitor.loginLogs.success')}
                  fill='var(--color-primary)'
                  radius={[4, 4, 0, 0]}
                />
                <Bar
                  dataKey='failed'
                  name={t('monitor.loginLogs.failed')}
                  fill='var(--color-destructive)'
                  radius={[4, 4, 0, 0]}
                />
              </BarChart>
            </ResponsiveContainer>
          </CardContent>
        </Card>
      )}

      <Card>
        <CardHeader>
          <CardTitle>{t('dashboard.quickAccess')}</CardTitle>
          <CardDescription>{t('dashboard.quickAccessDesc')}</CardDescription>
        </CardHeader>
        <CardContent className='grid gap-3 sm:grid-cols-3 lg:grid-cols-6'>
          {quick.map((m) => {
            const Icon = getIcon(m.icon)
            const embedTarget = extractEmbedUrl(m.path)
            if (embedTarget !== null) {
              return (
                <Link
                  key={m.id}
                  to='/embed'
                  search={{ url: embedTarget }}
                  className='flex flex-col items-center gap-2 rounded-lg border p-4 text-sm transition-colors hover:bg-muted'
                >
                  {Icon && <Icon className='size-5 text-primary' />}
                  {translateMenu(m.title, m.i18nKey)}
                </Link>
              )
            }
            return (
              <Link
                key={m.id}
                to={m.path}
                className='flex flex-col items-center gap-2 rounded-lg border p-4 text-sm transition-colors hover:bg-muted'
              >
                {Icon && <Icon className='size-5 text-primary' />}
                {translateMenu(m.title, m.i18nKey)}
              </Link>
            )
          })}
          {quick.length === 0 && (
            <p className='text-sm text-muted-foreground'>
              {t('dashboard.noMenus')}
            </p>
          )}
        </CardContent>
      </Card>
      {me.isSuperAdmin && (
        <p className='text-xs text-muted-foreground'>
          <Badge variant='outline'>{t('common.tip')}</Badge>{' '}
          {t('dashboard.superAdminTip')}
        </p>
      )}
    </Main>
  )
}
