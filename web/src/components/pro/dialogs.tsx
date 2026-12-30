import type { ReactNode } from 'react'
import { Loader2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { cn } from '@/lib/utils'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
} from '@/components/ui/alert-dialog'
import { Button, buttonVariants } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'

interface FormDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  title: ReactNode
  description?: ReactNode
  /** 表单 id，提交按钮通过 form 属性触发表单提交 */
  formId: string
  submitting?: boolean
  submitText?: string
  className?: string
  children: ReactNode
}

/** 表单弹窗：内容区放 <form id={formId}>，底部自带取消 / 提交按钮 */
export function FormDialog({
  open,
  onOpenChange,
  title,
  description,
  formId,
  submitting,
  submitText,
  className,
  children,
}: FormDialogProps) {
  const { t } = useTranslation()
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className={cn('sm:max-w-lg', className)}>
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
          {description && <DialogDescription>{description}</DialogDescription>}
        </DialogHeader>
        <div className='-mx-6 max-h-[65vh] overflow-y-auto px-6 py-1'>
          {children}
        </div>
        <DialogFooter>
          <Button
            type='button'
            variant='outline'
            onClick={() => onOpenChange(false)}
          >
            {t('common.cancel')}
          </Button>
          <Button type='submit' form={formId} disabled={submitting}>
            {submitting && <Loader2 className='animate-spin' />}
            {submitText ?? t('common.save')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

/** 二次确认按钮（删除、强退等危险操作） */
export function ConfirmButton({
  title,
  description,
  onConfirm,
  children,
  destructive = true,
}: {
  title?: ReactNode
  description: ReactNode
  onConfirm: () => void | Promise<unknown>
  children: ReactNode
  destructive?: boolean
}) {
  const { t } = useTranslation()
  return (
    <AlertDialog>
      <AlertDialogTrigger asChild>{children}</AlertDialogTrigger>
      <AlertDialogContent className='sm:max-w-sm'>
        <AlertDialogHeader>
          <AlertDialogTitle>
            {title ?? t('common.confirmAction')}
          </AlertDialogTitle>
          <AlertDialogDescription>{description}</AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>{t('common.cancel')}</AlertDialogCancel>
          <AlertDialogAction
            className={cn(
              destructive && buttonVariants({ variant: 'destructive' })
            )}
            onClick={() => {
              void Promise.resolve(onConfirm()).catch(() => {})
            }}
          >
            {t('common.confirm')}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}
