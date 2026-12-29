import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Loader2 } from 'lucide-react'
import { toast } from 'sonner'
import { permissionApi, roleApi } from '@/api'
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
export function RolePermissionDialog({ role, onClose }: { role: Role; onClose: () => void }) {
  const qc = useQueryClient()
  const { data: tree = [], isLoading: l1 } = useQuery({
    queryKey: ['assignable-permissions'],
    queryFn: permissionApi.listAssignablePermissions,
  })
  const { data: granted, isLoading: l2 } = useQuery({
    queryKey: ['role-permissions', role.id],
    queryFn: () => roleApi.getRolePermissions(role.id),
  })
  const [draft, setDraft] = useState<string[] | null>(null)
  const value = draft ?? granted ?? []

  const mutation = useMutation({
    mutationFn: () => roleApi.updateRolePermissions(role.id, value),
    onSuccess: () => {
      toast.success('权限已保存，相关用户刷新后生效')
      void qc.invalidateQueries({ queryKey: ['role-permissions', role.id] })
      onClose()
    },
  })

  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent className='sm:max-w-2xl'>
        <DialogHeader>
          <DialogTitle>分配权限：{role.name}</DialogTitle>
          <DialogDescription>勾选菜单与按钮；勾选子项会自动包含上级目录</DialogDescription>
        </DialogHeader>
        {l1 || l2 ? (
          <div className='flex h-40 items-center justify-center'>
            <Loader2 className='animate-spin text-muted-foreground' />
          </div>
        ) : (
          <CheckboxTree nodes={permToCheckNodes(tree)} value={value} onChange={setDraft} />
        )}
        <DialogFooter>
          <Button variant='outline' onClick={onClose}>
            取消
          </Button>
          <Button onClick={() => mutation.mutate()} disabled={mutation.isPending}>
            {mutation.isPending && <Loader2 className='animate-spin' />}
            保存
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
