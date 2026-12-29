import { useState } from 'react'
import { useMutation, useQuery } from '@tanstack/react-query'
import { Loader2 } from 'lucide-react'
import { toast } from 'sonner'
import { deptApi, roleApi } from '@/api'
import type { DataScope, Role } from '@/api/types'
import { useDict } from '@/hooks/use-dict'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Label } from '@/components/ui/label'
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group'
import { CheckboxTree } from '@/components/pro/checkbox-tree'
import { deptToCheckNodes } from '@/components/pro/tree-utils'

/** 设置数据权限：全部 / 本部门及以下 / 本部门 / 仅本人 / 自定义部门 */
export function RoleDataScopeDialog({
  role,
  onClose,
  onSaved,
}: {
  role: Role
  onClose: () => void
  onSaved: () => void
}) {
  const scopes = useDict('sys_data_scope')
  const { data: current, isLoading } = useQuery({
    queryKey: ['role-data-scope', role.id],
    queryFn: () => roleApi.getRoleDataScope(role.id),
  })
  const { data: depts = [] } = useQuery({ queryKey: ['dept-options'], queryFn: deptApi.listDeptOptions })
  const [draftScope, setDraftScope] = useState<DataScope | null>(null)
  const [draftDeptIds, setDraftDeptIds] = useState<string[] | null>(null)

  const scope = draftScope ?? current?.dataScope ?? role.dataScope
  const deptIds = draftDeptIds ?? current?.deptIds ?? []

  const mutation = useMutation({
    mutationFn: () =>
      roleApi.updateRoleDataScope(role.id, {
        dataScope: scope,
        deptIds: scope === 'custom' ? deptIds : [],
      }),
    onSuccess: () => {
      toast.success('数据权限已保存')
      onSaved()
    },
  })

  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent className='sm:max-w-lg'>
        <DialogHeader>
          <DialogTitle>数据权限：{role.name}</DialogTitle>
          <DialogDescription>用户拥有多个角色时取并集（范围最大者生效）</DialogDescription>
        </DialogHeader>
        {isLoading ? (
          <div className='flex h-32 items-center justify-center'>
            <Loader2 className='animate-spin text-muted-foreground' />
          </div>
        ) : (
          <div className='grid gap-4'>
            <RadioGroup
              value={scope}
              onValueChange={(v) => setDraftScope(v as DataScope)}
              className='grid grid-cols-2 gap-2'
            >
              {scopes.map((s) => (
                <Label
                  key={s.value}
                  className='flex cursor-pointer items-center gap-2 rounded-md border px-3 py-2 font-normal'
                >
                  <RadioGroupItem value={s.value} />
                  {s.label}
                </Label>
              ))}
            </RadioGroup>
            {scope === 'custom' && (
              <CheckboxTree nodes={deptToCheckNodes(depts)} value={deptIds} onChange={setDraftDeptIds} />
            )}
          </div>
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
