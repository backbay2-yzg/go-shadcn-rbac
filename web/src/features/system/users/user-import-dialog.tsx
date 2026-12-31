import { useRef, useState } from 'react'
import { useMutation, useQuery } from '@tanstack/react-query'
import { deptApi, userApi } from '@/api'
import { Download, Upload } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import type { UserImportReport } from '@/api/types'
import { handleServerError } from '@/lib/handle-server-error'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Label } from '@/components/ui/label'
import { ScrollArea } from '@/components/ui/scroll-area'
import { TreeSelect } from '@/components/pro/tree-select'
import { deptToOptions } from '@/components/pro/tree-utils'

export function UserImportDialog({
  onClose,
  onImported,
}: {
  onClose: () => void
  onImported: () => void
}) {
  const { t } = useTranslation()
  const inputRef = useRef<HTMLInputElement>(null)
  const [deptId, setDeptId] = useState('')
  const [report, setReport] = useState<UserImportReport | null>(null)

  const { data: depts = [] } = useQuery({
    queryKey: ['dept-options'],
    queryFn: deptApi.listDeptOptions,
  })

  const mut = useMutation({
    mutationFn: ({
      file,
      targetDeptId,
    }: {
      file: File
      targetDeptId?: string
    }) => userApi.importUsers(file, targetDeptId),
    onSuccess: (res) => {
      setReport(res)
      if (res.succeeded > 0) {
        toast.success(
          t('users.importDone', {
            succeeded: res.succeeded,
            failed: res.failed,
          })
        )
        onImported()
      }
    },
  })

  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent className='sm:max-w-xl'>
        <DialogHeader>
          <DialogTitle>{t('users.importTitle')}</DialogTitle>
          <DialogDescription>{t('users.importDesc')}</DialogDescription>
        </DialogHeader>
        <div className='grid gap-1.5'>
          <Label>{t('users.importDept')}</Label>
          <TreeSelect
            options={deptToOptions(depts)}
            value={deptId}
            onChange={setDeptId}
            allowRoot={t('users.importDeptPlaceholder')}
            placeholder={t('users.importDeptPlaceholder')}
          />
        </div>
        <div className='flex flex-wrap items-center gap-2'>
          <Button
            variant='outline'
            onClick={() =>
              void userApi
                .downloadUserImportTemplate()
                .catch((e) => handleServerError(e))
            }
          >
            <Download className='size-4' />
            {t('users.downloadTemplate')}
          </Button>
          <input
            ref={inputRef}
            type='file'
            accept='.csv,text/csv'
            className='hidden'
            onChange={(e) => {
              const f = e.target.files?.[0]
              if (f) {
                mut.mutate({
                  file: f,
                  targetDeptId: deptId && deptId !== '0' ? deptId : undefined,
                })
              }
              e.target.value = ''
            }}
          />
          <Button
            disabled={mut.isPending}
            onClick={() => inputRef.current?.click()}
          >
            <Upload className='size-4' />
            {t('users.selectCsv')}
          </Button>
        </div>

        {report && (
          <div className='grid gap-3 pt-2'>
            <div className='flex flex-wrap gap-2 text-sm'>
              <Badge variant='secondary'>
                {t('users.importTotal', { count: report.total })}
              </Badge>
              <Badge variant='default'>
                {t('users.importSucceeded', { count: report.succeeded })}
              </Badge>
              {report.failed > 0 && (
                <Badge variant='destructive'>
                  {t('users.importFailed', { count: report.failed })}
                </Badge>
              )}
            </div>
            {report.errors.length > 0 && (
              <ScrollArea className='max-h-56 rounded-md border p-3'>
                <div className='grid gap-1.5 text-xs'>
                  {report.errors.map((err, i) => (
                    <div key={i} className='flex gap-2 text-destructive'>
                      <span className='font-mono font-medium'>#{err.row}</span>
                      <span className='font-medium'>{err.username || '-'}</span>
                      <span>{err.message}</span>
                    </div>
                  ))}
                </div>
              </ScrollArea>
            )}
          </div>
        )}
      </DialogContent>
    </Dialog>
  )
}
