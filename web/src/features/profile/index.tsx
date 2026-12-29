import { z } from 'zod'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation } from '@tanstack/react-query'
import { toast } from 'sonner'
import { authApi } from '@/api'
import { useAuthStore } from '@/stores/auth-store'
import { handleServerError } from '@/lib/handle-server-error'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Form } from '@/components/ui/form'
import { Main } from '@/components/layout/main'
import { PasswordField, SelectField, TextField } from '@/components/pro/form-fields'
import { PageHeader } from '@/components/pro/page-header'

const profileSchema = z.object({
  nickname: z.string().min(1, '请输入昵称').max(64),
  email: z.union([z.literal(''), z.email('邮箱格式不正确')]),
  phone: z.string().max(32),
  avatar: z.string().max(512),
  gender: z.number(),
})

const pwdSchema = z
  .object({
    oldPassword: z.string().min(1, '请输入原密码'),
    newPassword: z.string().min(6, '新密码至少 6 位').max(64),
    confirm: z.string(),
  })
  .refine((v) => v.newPassword === v.confirm, { path: ['confirm'], message: '两次输入不一致' })

export function ProfilePage() {
  const me = useAuthStore((s) => s.me)!
  const load = useAuthStore((s) => s.load)

  const profileForm = useForm<z.infer<typeof profileSchema>>({
    resolver: zodResolver(profileSchema),
    defaultValues: {
      nickname: me.user.nickname,
      email: me.user.email,
      phone: me.user.phone,
      avatar: me.user.avatar,
      gender: me.user.gender,
    },
  })
  const pwdForm = useForm<z.infer<typeof pwdSchema>>({
    resolver: zodResolver(pwdSchema),
    defaultValues: { oldPassword: '', newPassword: '', confirm: '' },
  })

  const profileMut = useMutation({
    meta: { silent: true },
    mutationFn: (v: z.infer<typeof profileSchema>) => authApi.updateProfile({ ...v, gender: v.gender as 0 | 1 | 2 }),
    onSuccess: async () => {
      toast.success('资料已更新')
      await load()
    },
    onError: (e) => handleServerError(e, profileForm),
  })
  const pwdMut = useMutation({
    meta: { silent: true },
    mutationFn: (v: z.infer<typeof pwdSchema>) =>
      authApi.changePassword({ oldPassword: v.oldPassword, newPassword: v.newPassword }),
    onSuccess: () => {
      toast.success('密码已修改，其他设备上的登录已失效')
      pwdForm.reset()
    },
    onError: (e) => handleServerError(e, pwdForm),
  })

  return (
    <Main className='flex flex-1 flex-col gap-4'>
      <PageHeader title='个人中心' description='查看与修改个人资料、登录密码' />
      <div className='grid gap-4 lg:grid-cols-3'>
        <Card>
          <CardHeader>
            <CardTitle>账号信息</CardTitle>
          </CardHeader>
          <CardContent className='grid gap-3 text-sm'>
            <Row label='账号' value={me.user.username} />
            <Row label='所属租户' value={me.tenant.name} />
            <Row label='部门' value={me.user.deptName || '-'} />
            <div className='flex items-start justify-between gap-2'>
              <span className='text-muted-foreground'>角色</span>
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
            <CardTitle>基本资料</CardTitle>
            <CardDescription>修改昵称、联系方式等</CardDescription>
          </CardHeader>
          <CardContent>
            <Form {...profileForm}>
              <form onSubmit={profileForm.handleSubmit((v) => profileMut.mutate(v))} className='grid gap-4'>
                <TextField control={profileForm.control} name='nickname' label='昵称' required />
                <TextField control={profileForm.control} name='phone' label='手机号' />
                <TextField control={profileForm.control} name='email' label='邮箱' />
                <TextField control={profileForm.control} name='avatar' label='头像地址' placeholder='https://...' />
                <SelectField
                  control={profileForm.control}
                  name='gender'
                  label='性别'
                  numeric
                  options={[
                    { label: '未知', value: '0' },
                    { label: '男', value: '1' },
                    { label: '女', value: '2' },
                  ]}
                />
                <Button type='submit' disabled={profileMut.isPending}>
                  保存
                </Button>
              </form>
            </Form>
          </CardContent>
        </Card>
        <Card>
          <CardHeader>
            <CardTitle>修改密码</CardTitle>
            <CardDescription>修改后其他设备需重新登录</CardDescription>
          </CardHeader>
          <CardContent>
            <Form {...pwdForm}>
              <form onSubmit={pwdForm.handleSubmit((v) => pwdMut.mutate(v))} className='grid gap-4'>
                <PasswordField control={pwdForm.control} name='oldPassword' label='原密码' required />
                <PasswordField control={pwdForm.control} name='newPassword' label='新密码' required />
                <PasswordField control={pwdForm.control} name='confirm' label='确认新密码' required />
                <Button type='submit' disabled={pwdMut.isPending}>
                  修改密码
                </Button>
              </form>
            </Form>
          </CardContent>
        </Card>
      </div>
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
