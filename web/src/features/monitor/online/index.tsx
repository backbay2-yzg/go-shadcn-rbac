import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { monitorApi } from '@/api'
import { LogOut, Search } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import type { OnlineSession } from '@/api/types'
import { formatDateTime } from '@/lib/format'
import { useListQuery } from '@/hooks/use-list-query'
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
  const { t } = useTranslation()
  const qc = useQueryClient()
  const [username, setUsername] = useState('')
  const list = useListQuery(QUERY_KEY, monitorApi.listOnlineSessions, {
    username: '',
  })

  const kickMut = useMutation({
    mutationFn: monitorApi.kickSession,
    onSuccess: () => {
      toast.success(t('monitor.online.kicked'))
      void qc.invalidateQueries({ queryKey: [QUERY_KEY] })
    },
  })

  const apply = () => list.search({ username: username.trim() })

  const columns: Column<OnlineSession>[] = [
    {
      key: 'username',
      title: t('monitor.online.username'),
      render: (s) => (
        <div className='flex items-center gap-2'>
          <span className='font-medium'>{s.username}</span>
          {s.current && (
            <Badge variant='secondary'>
              {t('monitor.online.currentSession')}
            </Badge>
          )}
        </div>
      ),
    },
    { key: 'ip', title: t('monitor.online.ip') },
    {
      key: 'userAgent',
      title: t('monitor.online.userAgent'),
      render: (s) => (
        <span
          className='block max-w-64 truncate text-xs text-muted-foreground'
          title={s.userAgent}
        >
          {s.userAgent || '-'}
        </span>
      ),
    },
    {
      key: 'createdAt',
      title: t('monitor.online.loginAt'),
      render: (s) => formatDateTime(s.createdAt),
    },
    {
      key: 'lastActiveAt',
      title: t('monitor.online.lastActiveAt'),
      render: (s) => formatDateTime(s.lastActiveAt),
    },
    {
      key: 'expiresAt',
      title: t('monitor.online.expiresAt'),
      render: (s) => formatDateTime(s.expiresAt),
    },
    {
      key: 'actions',
      title: t('common.actions'),
      className: 'text-end',
      render: (s) =>
        s.current ? (
          <span className='text-xs text-muted-foreground'>-</span>
        ) : (
          <Can perm='monitor:online:kick'>
            <ConfirmButton
              title={t('monitor.online.kickTitle')}
              description={t('monitor.online.kickConfirm', {
                username: s.username,
              })}
              onConfirm={() => kickMut.mutateAsync(s.id)}
            >
              <Button variant='ghost' size='sm' className='text-destructive'>
                <LogOut /> {t('monitor.online.kick')}
              </Button>
            </ConfirmButton>
          </Can>
        ),
    },
  ]

  return (
    <Main className='flex flex-1 flex-col gap-4'>
      <PageHeader
        title={t('monitor.online.title')}
        description={t('monitor.online.description')}
      />
      <FilterBar>
        <Input
          placeholder={t('monitor.online.username')}
          value={username}
          onChange={(e) => setUsername(e.target.value)}
          onKeyDown={(e) => e.key === 'Enter' && apply()}
          className='w-56'
        />
        <Button onClick={apply}>
          <Search /> {t('common.search')}
        </Button>
        <Button
          variant='outline'
          onClick={() => {
            setUsername('')
            list.search({ username: '' })
          }}
        >
          {t('common.reset')}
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
