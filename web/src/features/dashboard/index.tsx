import { Link } from '@tanstack/react-router'
import { Building2, KeyRound, ShieldCheck, UserRound } from 'lucide-react'
import type { MenuItem } from '@/api/types'
import { useAuthStore } from '@/stores/auth-store'
import { getIcon } from '@/lib/icons'
import { Badge } from '@/components/ui/badge'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Main } from '@/components/layout/main'

function collectMenus(items: MenuItem[], out: MenuItem[] = []) {
  for (const m of items) {
    if (m.type === 'menu' && m.visible) out.push(m)
    if (m.children?.length) collectMenus(m.children, out)
  }
  return out
}

export function Dashboard() {
  const me = useAuthStore((s) => s.me)
  const menus = useAuthStore((s) => s.menus)
  if (!me) return null
  const quick = collectMenus(menus)
  const hour = new Date().getHours()
  const greet = hour < 12 ? '上午好' : hour < 18 ? '下午好' : '晚上好'

  const stats = [
    { icon: UserRound, label: '当前用户', value: me.user.nickname || me.user.username, sub: me.user.deptName || '未分配部门' },
    { icon: Building2, label: '所属租户', value: me.tenant.name, sub: me.tenant.isPlatform ? '平台租户' : me.tenant.code },
    { icon: ShieldCheck, label: '角色', value: me.roles.length, sub: me.roles.join('、') || '无' },
    { icon: KeyRound, label: '权限', value: me.isSuperAdmin ? '全部' : me.permissions.length, sub: me.isSuperAdmin ? '超级管理员' : '已授权权限码' },
  ]

  return (
    <Main className='flex flex-1 flex-col gap-4'>
      <div>
        <h2 className='text-2xl font-bold tracking-tight'>
          {greet}，{me.user.nickname || me.user.username}
        </h2>
        <p className='text-muted-foreground'>欢迎使用 RBAC 管理系统</p>
      </div>
      <div className='grid gap-4 sm:grid-cols-2 lg:grid-cols-4'>
        {stats.map((s) => (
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
      <Card>
        <CardHeader>
          <CardTitle>快捷入口</CardTitle>
          <CardDescription>你有权访问的功能</CardDescription>
        </CardHeader>
        <CardContent className='grid gap-3 sm:grid-cols-3 lg:grid-cols-6'>
          {quick.map((m) => {
            const Icon = getIcon(m.icon)
            return (
              <Link
                key={m.id}
                to={m.path}
                className='flex flex-col items-center gap-2 rounded-lg border p-4 text-sm transition-colors hover:bg-muted'
              >
                {Icon && <Icon className='size-5 text-primary' />}
                {m.title}
              </Link>
            )
          })}
          {quick.length === 0 && <p className='text-sm text-muted-foreground'>暂无可访问的菜单，请联系管理员分配权限</p>}
        </CardContent>
      </Card>
      {me.isSuperAdmin && (
        <p className='text-xs text-muted-foreground'>
          <Badge variant='outline'>提示</Badge> 当前为超级管理员，拥有全部权限。
        </p>
      )}
    </Main>
  )
}
