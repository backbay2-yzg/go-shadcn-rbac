import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { permissionApi, roleApi } from '@/api'
import { Loader2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import type { Role } from '@/api/types'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { CheckboxTree } from '@/components/pro/checkbox-tree'
import { permToCheckNodes } from '@/components/pro/tree-utils'

/** 分配功能权限：可选范围为当前租户可分配的权限（受租户套餐限制） */
export function RolePermissionDialog({
  role,
  onClose,
}: {
  role: Role
  onClose: () => void
}) {
  const { t } = useTranslation()
  const qc = useQueryClient()
  const {
    data: tree = [],
    isLoading: l1,
    isError: e1,
  } = useQuery({
    queryKey: ['assignable-permissions'],
    queryFn: permissionApi.listAssignablePermissions,
  })
  const {
    data: granted,
    isLoading: l2,
    isError: e2,
  } = useQuery({
    queryKey: ['role-permissions', role.id],
    queryFn: () => roleApi.getRolePermissions(role.id),
  })
  const [draft, setDraft] = useState<string[] | null>(null)
  const value = draft ?? granted ?? []
  const loading = l1 || l2
  const hasError = e1 || e2

  const mutation = useMutation({
    mutationFn: () => roleApi.updateRolePermissions(role.id, value),
    onSuccess: () => {
      toast.success(t('roles.permissionsSaved'))
      void qc.invalidateQueries({ queryKey: ['role-permissions', role.id] })
      onClose()
    },
  })

  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent className='sm:max-w-2xl'>
        <DialogHeader>
          <DialogTitle>
            {t('roles.assignTitle', { name: role.name })}
          </DialogTitle>
          <DialogDescription>{t('roles.assignDesc')}</DialogDescription>
        </DialogHeader>
        {loading ? (
          <div className='flex h-40 items-center justify-center'>
            <Loader2 className='animate-spin text-muted-foreground' />
          </div>
        ) : hasError ? (
          <div className='flex h-40 items-center justify-center text-sm text-destructive'>
            {t('common.loadFailed')}
          </div>
        ) : (
          <CheckboxTree
            nodes={permToCheckNodes(tree)}
            value={value}
            onChange={setDraft}
          />
        )}
        <DialogFooter>
          <Button variant='outline' onClick={onClose}>
            {t('common.cancel')}
          </Button>
          <Button
            onClick={() => mutation.mutate()}
            disabled={loading || hasError || mutation.isPending}
          >
            {mutation.isPending && <Loader2 className='animate-spin' />}
            {t('common.save')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
