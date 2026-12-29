import { useEffect, useState } from 'react'
import { z } from 'zod'
import { useForm } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import { useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { Building2, Loader2, LogIn } from 'lucide-react'
import { toast } from 'sonner'
import { authApi, publicApi } from '@/api'
import { useAuthStore } from '@/stores/auth-store'
import { useTabsStore } from '@/stores/tabs-store'
import { handleServerError } from '@/lib/handle-server-error'
import { tokenStorage } from '@/lib/token'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import {
  Form,
  FormControl,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { PasswordInput } from '@/components/password-input'

const formSchema = z.object({
  tenantCode: z.string().optional(),
  username: z.string().min(1, '请输入账号'),
  password: z.string().min(1, '请输入密码'),
})

type FormValues = z.infer<typeof formSchema>

interface UserAuthFormProps extends React.HTMLAttributes<HTMLFormElement> {
  redirectTo?: string
}

/**
 * 登录表单。多租户开启时：
 * - 按当前域名（子域名）识别租户，识别成功则隐藏租户编码输入框
 * - 否则显示租户编码输入框（留空 = 平台租户），并记住上次输入
 */
export function UserAuthForm({ className, redirectTo, ...props }: UserAuthFormProps) {
  const [isLoading, setIsLoading] = useState(false)
  const navigate = useNavigate()

  const { data: cfg } = useQuery({
    queryKey: ['public-config'],
    queryFn: publicApi.getPublicConfig,
    staleTime: Infinity,
  })
  const tenantEnabled = !!cfg?.tenantEnabled
  const { data: resolved } = useQuery({
    queryKey: ['tenant-resolve', window.location.host],
    queryFn: () => publicApi.resolveTenant({ host: window.location.host }),
    enabled: tenantEnabled,
    staleTime: Infinity,
  })
  const bySubdomain = resolved?.matched && resolved.source === 'subdomain'

  const form = useForm<FormValues>({
    resolver: zodResolver(formSchema),
    defaultValues: { tenantCode: tokenStorage.getLastTenant(), username: '', password: '' },
  })

  useEffect(() => {
    if (bySubdomain && resolved?.tenantCode) form.setValue('tenantCode', resolved.tenantCode)
  }, [bySubdomain, resolved, form])

  async function onSubmit(data: FormValues) {
    setIsLoading(true)
    try {
      const tenantCode = tenantEnabled ? (data.tenantCode ?? '').trim() : ''
      const tokens = await authApi.login({ ...data, tenantCode })
      tokenStorage.set(tokens.accessToken, tokens.refreshToken)
      if (tenantEnabled && !bySubdomain) tokenStorage.setLastTenant(tenantCode)
      useTabsStore.getState().reset()
      await useAuthStore.getState().load()
      const me = useAuthStore.getState().me
      toast.success(`欢迎回来，${me?.user.nickname || me?.user.username}`)
      navigate({ to: redirectTo || '/', replace: true })
    } catch (e) {
      handleServerError(e, form)
    } finally {
      setIsLoading(false)
    }
  }

  return (
    <Form {...form}>
      <form onSubmit={form.handleSubmit(onSubmit)} className={cn('grid gap-3', className)} {...props}>
        {tenantEnabled && bySubdomain && (
          <div className='flex items-center gap-2 rounded-md border bg-muted/40 px-3 py-2 text-sm'>
            <Building2 className='size-4 text-muted-foreground' />
            <span>{resolved?.tenantName}</span>
          </div>
        )}
        {tenantEnabled && !bySubdomain && (
          <FormField
            control={form.control}
            name='tenantCode'
            render={({ field }) => (
              <FormItem>
                <FormLabel>租户编码</FormLabel>
                <FormControl>
                  <Input placeholder='留空登录平台租户' autoComplete='organization' {...field} />
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />
        )}
        <FormField
          control={form.control}
          name='username'
          render={({ field }) => (
            <FormItem>
              <FormLabel>账号</FormLabel>
              <FormControl>
                <Input placeholder='请输入账号' autoComplete='username' {...field} />
              </FormControl>
              <FormMessage />
            </FormItem>
          )}
        />
        <FormField
          control={form.control}
          name='password'
          render={({ field }) => (
            <FormItem>
              <FormLabel>密码</FormLabel>
              <FormControl>
                <PasswordInput placeholder='请输入密码' autoComplete='current-password' {...field} />
              </FormControl>
              <FormMessage />
            </FormItem>
          )}
        />
        <Button className='mt-2' disabled={isLoading}>
          {isLoading ? <Loader2 className='animate-spin' /> : <LogIn />}
          登录
        </Button>
      </form>
    </Form>
  )
}
