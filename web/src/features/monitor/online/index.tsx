import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { LogOut, Search } from 'lucide-react'
import { toast } from 'sonner'
import { monitorApi } from '@/api'
import type { OnlineSession } from '@/api/types'
import { useListQuery } from '@/hooks/use-list-query'
import { formatDateTime } from '@/lib/format'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Can } from '@/components/auth/can'
import { Main } from '@/components/layout/main'
import { DataTable, type Column } from '@/components/pro/data-table'
import { ConfirmButton } from '@/components/pro/dialogs'
import { FilterBar, PageHeader } from '@/components/pro/page-header'

const QUERY_KEY = 'online-sessions'

export function OnlineSessionsPage() {
  const qc = useQueryClient()
  const [username, setUsername] = useState('')
  const list = useListQuery(QUERY_KEY, monitorApi.listOnlineSessions, { username: '' })

  const kickMut = useMutation({
    mutationFn: monitorApi.kickSession,
    onSuccess: () => {
      toast.success('已强制下线')
      void qc.invalidateQueries({ queryKey: [QUERY_KEY] })
    },
  })

  const apply = () => list.search({ username: username.trim() })

  const columns: Column<OnlineSession>[] = [
    {
      key: 'username',
      title: '账号',
      render: (s) => (
        <div className='flex items-center gap-2'>
          <span className='font-medium'>{s.username}</span>
          {s.current && <Badge variant='secondary'>当前会话</Badge>}
        </div>
      ),
    },
    { key: 'ip', title: '登录 IP' },
    {
      key: 'userAgent',
      title: '客户端',
      render: (s) => (
        <span className='block max-w-64 truncate text-xs text-muted-foreground' title={s.userAgent}>
          {s.userAgent || '-'}
        </span>
      ),
    },
    { key: 'createdAt', title: '登录时间', render: (s) => formatDateTime(s.createdAt) },
    { key: 'lastActiveAt', title: '最近活跃', render: (s) => formatDateTime(s.lastActiveAt) },
    { key: 'expiresAt', title: '过期时间', render: (s) => formatDateTime(s.expiresAt) },
    {
      key: 'actions',
      title: '操作',
      className: 'text-end',
      render: (s) =>
        s.current ? (
          <span className='text-xs text-muted-foreground'>-</span>
        ) : (
          <Can perm='monitor:online:kick'>
            <ConfirmButton
              title='强制下线'
              description={`确定让账号「${s.username}」的该会话立即下线吗？`}
              onConfirm={() => kickMut.mutateAsync(s.id)}
            >
              <Button variant='ghost' size='sm' className='text-destructive'>
                <LogOut /> 强退
              </Button>
            </ConfirmButton>
          </Can>
        ),
    },
  ]

  return (
    <Main className='flex flex-1 flex-col gap-4'>
      <PageHeader title='在线用户' description='查看当前有效会话，支持将异常会话强制下线' />
      <FilterBar>
        <Input
          placeholder='账号'
          value={username}
          onChange={(e) => setUsername(e.target.value)}
          onKeyDown={(e) => e.key === 'Enter' && apply()}
          className='w-56'
        />
        <Button onClick={apply}>
          <Search /> 查询
        </Button>
        <Button
          variant='outline'
          onClick={() => {
            setUsername('')
            list.search({ username: '' })
          }}
        >
          重置
        </Button>
      </FilterBar>
      <DataTable
        columns={columns}
        data={list.data?.items}
        rowKey={(s) => s.id}
        loading={list.isFetching}
        pagination={list.pagination}
      />
    </Main>
  )
}
