/**
 * 接口函数：与 contracts/openapi.yaml 一一对应（按 tag 分组，函数名与 operationId 一致）。
 */
import { api, type RequestOptions } from './client'
import type {
  AvatarUploadResult,
  CacheKeyItem,
  CacheStats,
  CaptchaChallenge,
  ChangePasswordRequest,
  CurrentUser,
  Dept,
  DeptSave,
  DictData,
  DictDataSave,
  DictOption,
  DictType,
  DictTypeSave,
  FileDownloadUrl,
  FileItem,
  ID,
  IdResult,
  Job,
  JobHandlerOption,
  JobLog,
  JobSave,
  LoginLog,
  LoginRequest,
  MenuItem,
  Notice,
  NoticeSave,
  NoticeType,
  OnlineSession,
  OpenAPIDocument,
  OperationLog,
  Option,
  PageParams,
  PageResult,
  Permission,
  PermissionSave,
  Post,
  PostOption,
  PostSave,
  PublicConfig,
  PublishedNoticePage,
  ResultStatus,
  Role,
  RoleDataScope,
  RoleOption,
  RoleSave,
  RoleUserItem,
  ServerStats,
  Status,
  StorageConfig,
  StorageConfigSave,
  SysConfigItem,
  SysConfigSave,
  Tenant,
  TenantConfigOverrideRequest,
  TenantCreate,
  TenantPackage,
  TenantPackageSave,
  TenantResolveResult,
  TenantUpdate,
  TokenPair,
  UnreadCountResult,
  UpdateProfileRequest,
  User,
  UserCreate,
  UserImportReport,
  UserUpdate,
  VerifyPasswordRequest,
  MessageItem,
  MessagePage,
  MessageSendRequest,
  MessageSendResult,
  NotifyChannel,
  NotifyChannelSave,
  NotifyChannelType,
  NotifyLog,
  NotifySendRequest,
  NotifyTemplate,
  NotifyTemplateSave,
  RegisterRequest,
  SelfResetPasswordRequest,
  SendVerifyCodeRequest,
  OAuthAuthorizeResult,
  OAuthCallbackRequest,
  OAuthProviderBrief,
  UserSocial,
  MFAEnableResult,
  MFASetupResult,
  MFAStatus,
  MFAVerifyLoginRequest,
  APIAccessLog,
  DashboardStats,
  // @rbac-gen:imports
} from './types'

// ---------------- public ----------------
export const publicApi = {
  getPublicConfig: (params?: { host?: string; code?: string }) =>
    api.get<PublicConfig>('/public/config', params),
  resolveTenant: (params: { host?: string; code?: string }) =>
    api.get<TenantResolveResult>('/public/tenant/resolve', params),
  getCaptcha: () => api.get<CaptchaChallenge>('/public/captcha'),
}

// ---------------- auth ----------------
export const authApi = {
  login: (body: LoginRequest) => api.post<TokenPair>('/auth/login', body),
  logout: () =>
    api.post<null>('/auth/logout', undefined, { skipUnauthorized: true }),
  verifyPassword: (body: VerifyPasswordRequest) =>
    api.post<null>('/auth/verify-password', body),
  sendVerifyCode: (body: SendVerifyCodeRequest) =>
    api.post<null>('/auth/send-code', body),
  register: (body: RegisterRequest) =>
    api.post<TokenPair>('/auth/register', body),
  resetPassword: (body: SelfResetPasswordRequest) =>
    api.post<null>('/auth/reset-password', body),
  verifyMFALogin: (body: MFAVerifyLoginRequest) =>
    api.post<TokenPair>('/auth/mfa/verify', body),
  getMyMFAStatus: () => api.get<MFAStatus>('/auth/me/mfa'),
  setupMyMFA: () => api.post<MFASetupResult>('/auth/me/mfa/setup'),
  enableMyMFA: (code: string) =>
    api.post<MFAEnableResult>('/auth/me/mfa/enable', { code }),
  disableMyMFA: (code: string) =>
    api.post<null>('/auth/me/mfa/disable', { code }),
  getCurrentUser: (options?: RequestOptions) =>
    api.get<CurrentUser>('/auth/me', undefined, options),
  getCurrentMenus: (options?: RequestOptions) =>
    api.get<MenuItem[]>('/auth/menus', undefined, options),
  updateProfile: (body: UpdateProfileRequest) =>
    api.put<null>('/auth/profile', body),
  changePassword: (body: ChangePasswordRequest) =>
    api.put<null>('/auth/password', body),
  uploadMyAvatar: (file: File) => {
    const fd = new FormData()
    fd.append('file', file)
    return api.upload<AvatarUploadResult>('/auth/me/avatar', fd)
  },
  listMySessions: () => api.get<OnlineSession[]>('/auth/me/sessions'),
  revokeMySession: (id: ID) => api.delete<null>(`/auth/me/sessions/${id}`),
  listMyLoginLogs: (q: PageParams) =>
    api.get<PageResult<LoginLog>>('/auth/me/login-logs', q),
}

// ---------------- users ----------------
export interface UserQuery extends PageParams {
  keyword?: string
  status?: Status
  deptId?: ID
  postId?: ID
}
export const userApi = {
  listUsers: (q: UserQuery) => api.get<PageResult<User>>('/system/users', q),
  getUser: (id: ID) => api.get<User>(`/system/users/${id}`),
  createUser: (body: UserCreate) => api.post<IdResult>('/system/users', body),
  updateUser: (id: ID, body: UserUpdate) =>
    api.put<null>(`/system/users/${id}`, body),
  deleteUser: (id: ID) => api.delete<null>(`/system/users/${id}`),
  resetUserPassword: (id: ID, password: string) =>
    api.put<null>(`/system/users/${id}/password`, { password }),
  updateUserStatus: (id: ID, status: Status) =>
    api.put<null>(`/system/users/${id}/status`, { status }),
  downloadUserImportTemplate: () =>
    api.downloadBlob(
      '/system/users/import-template',
      undefined,
      'users-import-template.csv'
    ),
  importUsers: (file: File, deptId?: ID) => {
    const fd = new FormData()
    fd.append('file', file)
    if (deptId && deptId !== '0') fd.append('deptId', deptId)
    return api.upload<UserImportReport>('/system/users/import', fd)
  },
  exportUsers: (q?: {
    keyword?: string
    status?: Status
    deptId?: ID
    postId?: ID
  }) => api.downloadBlob('/system/users/export', q, 'users.csv'),
  batchDeleteUsers: (ids: ID[]) =>
    api.post<null>('/system/users/batch-delete', { ids }),
  batchUpdateUserStatus: (ids: ID[], status: Status) =>
    api.put<null>('/system/users/batch-status', { ids, status }),
  unlockUser: (id: ID) => api.post<null>(`/system/users/${id}/unlock`),
  resetUserMFA: (id: ID) => api.post<null>(`/system/users/${id}/mfa/reset`),
}

// ---------------- roles ----------------
export interface RoleQuery extends PageParams {
  keyword?: string
  status?: Status
}
export const roleApi = {
  listRoles: (q: RoleQuery) => api.get<PageResult<Role>>('/system/roles', q),
  listRoleOptions: () => api.get<RoleOption[]>('/system/roles/options'),
  exportRoles: (q?: { keyword?: string; status?: Status }) =>
    api.downloadBlob('/system/roles/export', q, 'roles.csv'),
  getRole: (id: ID) => api.get<Role>(`/system/roles/${id}`),
  createRole: (body: RoleSave) => api.post<IdResult>('/system/roles', body),
  updateRole: (id: ID, body: RoleSave) =>
    api.put<null>(`/system/roles/${id}`, body),
  deleteRole: (id: ID) => api.delete<null>(`/system/roles/${id}`),
  getRolePermissions: (id: ID) =>
    api.get<ID[]>(`/system/roles/${id}/permissions`),
  updateRolePermissions: (id: ID, permissionIds: ID[]) =>
    api.put<null>(`/system/roles/${id}/permissions`, { permissionIds }),
  getRoleDataScope: (id: ID) =>
    api.get<RoleDataScope>(`/system/roles/${id}/data-scope`),
  updateRoleDataScope: (id: ID, body: RoleDataScope) =>
    api.put<null>(`/system/roles/${id}/data-scope`, body),
  listRoleUsers: (
    id: ID,
    q: PageParams & { keyword?: string; assigned?: boolean }
  ) => api.get<PageResult<RoleUserItem>>(`/system/roles/${id}/users`, q),
  assignRoleUsers: (id: ID, ids: ID[]) =>
    api.post<null>(`/system/roles/${id}/users`, { ids }),
  unassignRoleUsers: (id: ID, ids: ID[]) =>
    api.post<null>(`/system/roles/${id}/users/unassign`, { ids }),
}

// ---------------- permissions (menus) ----------------
export const permissionApi = {
  listPermissions: (q?: { keyword?: string; status?: Status }) =>
    api.get<Permission[]>('/system/permissions', q),
  listAssignablePermissions: () =>
    api.get<Permission[]>('/system/permissions/options'),
  createPermission: (body: PermissionSave) =>
    api.post<IdResult>('/system/permissions', body),
  updatePermission: (id: ID, body: PermissionSave) =>
    api.put<null>(`/system/permissions/${id}`, body),
  deletePermission: (id: ID) => api.delete<null>(`/system/permissions/${id}`),
}

// ---------------- depts ----------------
export const deptApi = {
  listDepts: (q?: { keyword?: string; status?: Status }) =>
    api.get<Dept[]>('/system/depts', q),
  listDeptOptions: () => api.get<Dept[]>('/system/depts/options'),
  createDept: (body: DeptSave) => api.post<IdResult>('/system/depts', body),
  updateDept: (id: ID, body: DeptSave) =>
    api.put<null>(`/system/depts/${id}`, body),
  deleteDept: (id: ID) => api.delete<null>(`/system/depts/${id}`),
}

// ---------------- posts ----------------
export interface PostQuery extends PageParams {
  keyword?: string
  status?: Status
}
export const postApi = {
  listPosts: (q: PostQuery) => api.get<PageResult<Post>>('/system/posts', q),
  listPostOptions: () => api.get<PostOption[]>('/system/posts/options'),
  getPost: (id: ID) => api.get<Post>(`/system/posts/${id}`),
  createPost: (body: PostSave) => api.post<IdResult>('/system/posts', body),
  updatePost: (id: ID, body: PostSave) =>
    api.put<null>(`/system/posts/${id}`, body),
  deletePost: (id: ID) => api.delete<null>(`/system/posts/${id}`),
}

// ---------------- dicts ----------------
export const dictApi = {
  listDictTypes: (q: PageParams & { keyword?: string }) =>
    api.get<PageResult<DictType>>('/system/dict-types', q),
  createDictType: (body: DictTypeSave) =>
    api.post<IdResult>('/system/dict-types', body),
  updateDictType: (id: ID, body: DictTypeSave) =>
    api.put<null>(`/system/dict-types/${id}`, body),
  deleteDictType: (id: ID) => api.delete<null>(`/system/dict-types/${id}`),
  overrideDictType: (id: ID) =>
    api.post<IdResult>(`/system/dict-types/${id}/override`),
  listDictData: (q: PageParams & { typeCode: string }) =>
    api.get<PageResult<DictData>>('/system/dict-data', q),
  createDictData: (body: DictDataSave) =>
    api.post<IdResult>('/system/dict-data', body),
  updateDictData: (id: ID, body: DictDataSave) =>
    api.put<null>(`/system/dict-data/${id}`, body),
  deleteDictData: (id: ID) => api.delete<null>(`/system/dict-data/${id}`),
  getDictOptions: (typeCode: string) =>
    api.get<DictOption[]>(`/system/dicts/${typeCode}`),
}

// ---------------- configs ----------------
export interface ConfigQuery extends PageParams {
  keyword?: string
  groupName?: string
}
export const configApi = {
  listConfigs: (q: ConfigQuery) =>
    api.get<PageResult<SysConfigItem>>('/system/configs', q),
  createConfig: (body: SysConfigSave) =>
    api.post<IdResult>('/system/configs', body),
  updateConfig: (id: ID, body: SysConfigSave) =>
    api.put<null>(`/system/configs/${id}`, body),
  deleteConfig: (id: ID) => api.delete<null>(`/system/configs/${id}`),
  setTenantConfigOverride: (id: ID, body: TenantConfigOverrideRequest) =>
    api.put<null>(`/system/configs/${id}/override`, body),
  resetTenantConfigOverride: (id: ID) =>
    api.delete<null>(`/system/configs/${id}/override`),
}

// ---------------- monitor ----------------
export const monitorApi = {
  listOnlineSessions: (q: PageParams & { username?: string }) =>
    api.get<PageResult<OnlineSession>>('/monitor/online-sessions', q),
  kickSession: (id: ID) => api.delete<null>(`/monitor/online-sessions/${id}`),
  listLoginLogs: (
    q: PageParams & { username?: string; status?: ResultStatus }
  ) => api.get<PageResult<LoginLog>>('/monitor/login-logs', q),
  exportLoginLogs: (q?: { username?: string; status?: ResultStatus }) =>
    api.downloadBlob('/monitor/login-logs/export', q, 'login-logs.csv'),
  batchDeleteLoginLogs: (ids: ID[]) =>
    api.post<null>('/monitor/login-logs/batch-delete', { ids }),
  clearLoginLogs: () => api.delete<null>('/monitor/login-logs/clear'),
  listOperationLogs: (
    q: PageParams & { username?: string; keyword?: string }
  ) => api.get<PageResult<OperationLog>>('/monitor/operation-logs', q),
  exportOperationLogs: (q?: { username?: string; keyword?: string }) =>
    api.downloadBlob('/monitor/operation-logs/export', q, 'operation-logs.csv'),
  batchDeleteOperationLogs: (ids: ID[]) =>
    api.post<null>('/monitor/operation-logs/batch-delete', { ids }),
  clearOperationLogs: () => api.delete<null>('/monitor/operation-logs/clear'),
  getServerStats: () => api.get<ServerStats>('/monitor/server'),
  getCacheStats: () => api.get<CacheStats>('/monitor/cache'),
  listCacheKeys: (params?: { prefix?: string; limit?: number }) =>
    api.get<CacheKeyItem[]>('/monitor/cache/keys', params),
  deleteCacheKey: (key: string) =>
    api.delete<null>('/monitor/cache/keys', { key }),
  listApiLogs: (
    q: PageParams & { keyword?: string; method?: string; minStatus?: number }
  ) => api.get<PageResult<APIAccessLog>>('/monitor/api-logs', q),
  getDashboardStats: () => api.get<DashboardStats>('/dashboard/stats'),
}

// ---------------- tenant ----------------
export const tenantApi = {
  listTenants: (q: PageParams & { keyword?: string; status?: Status }) =>
    api.get<PageResult<Tenant>>('/tenant/tenants', q),
  getTenant: (id: ID) => api.get<Tenant>(`/tenant/tenants/${id}`),
  createTenant: (body: TenantCreate) =>
    api.post<IdResult>('/tenant/tenants', body),
  updateTenant: (id: ID, body: TenantUpdate) =>
    api.put<null>(`/tenant/tenants/${id}`, body),
  deleteTenant: (id: ID) => api.delete<null>(`/tenant/tenants/${id}`),
  impersonateTenant: (id: ID) =>
    api.post<TokenPair>(`/tenant/tenants/${id}/impersonate`),
  listTenantPackages: (q: PageParams & { keyword?: string }) =>
    api.get<PageResult<TenantPackage>>('/tenant/packages', q),
  listTenantPackageOptions: () => api.get<Option[]>('/tenant/packages/options'),
  getTenantPackage: (id: ID) =>
    api.get<TenantPackage>(`/tenant/packages/${id}`),
  createTenantPackage: (body: TenantPackageSave) =>
    api.post<IdResult>('/tenant/packages', body),
  updateTenantPackage: (id: ID, body: TenantPackageSave) =>
    api.put<null>(`/tenant/packages/${id}`, body),
  deleteTenantPackage: (id: ID) => api.delete<null>(`/tenant/packages/${id}`),
}

// ---------------- files & storages ----------------
export interface FileQuery extends PageParams {
  keyword?: string
  bizType?: string
}
export const fileApi = {
  listFiles: (q: FileQuery) => api.get<PageResult<FileItem>>('/files', q),
  uploadFile: (file: File, bizType = 'general') => {
    const fd = new FormData()
    fd.append('file', file)
    fd.append('bizType', bizType)
    return api.upload<FileItem>('/files', fd)
  },
  getFileDownloadUrl: (id: ID, download = false) =>
    api.get<FileDownloadUrl>(
      `/files/${id}/url`,
      download ? { download: true } : undefined
    ),
  deleteFile: (id: ID) => api.delete<null>(`/files/${id}`),
  listStorageConfigs: () => api.get<StorageConfig[]>('/storages'),
  createStorageConfig: (body: StorageConfigSave) =>
    api.post<IdResult>('/storages', body),
  updateStorageConfig: (id: ID, body: StorageConfigSave) =>
    api.put<null>(`/storages/${id}`, body),
  deleteStorageConfig: (id: ID) => api.delete<null>(`/storages/${id}`),
}

// ---------------- notice (optional feature: notice) ----------------
export interface NoticeQuery extends PageParams {
  keyword?: string
  noticeType?: NoticeType
  status?: Status
}
export const noticeApi = {
  listNotices: (q: NoticeQuery) =>
    api.get<PageResult<Notice>>('/message/notices', q),
  listPublishedNotices: (q?: PageParams) =>
    api.get<PublishedNoticePage>('/message/notices/published', q),
  getNotice: (id: ID) => api.get<Notice>(`/message/notices/${id}`),
  createNotice: (body: NoticeSave) =>
    api.post<IdResult>('/message/notices', body),
  updateNotice: (id: ID, body: NoticeSave) =>
    api.put<null>(`/message/notices/${id}`, body),
  deleteNotice: (id: ID) => api.delete<null>(`/message/notices/${id}`),
  markNoticeRead: (id: ID) => api.post<null>(`/message/notices/${id}/read`),
}

// ---------------- jobs (optional feature: job) ----------------
export interface JobQuery extends PageParams {
  keyword?: string
  status?: Status
}
export interface JobLogQuery extends PageParams {
  jobId?: ID
  status?: ResultStatus
}
export const jobApi = {
  listJobs: (q: JobQuery) => api.get<PageResult<Job>>('/monitor/jobs', q),
  listJobHandlers: () => api.get<JobHandlerOption[]>('/monitor/jobs/handlers'),
  createJob: (body: JobSave) => api.post<IdResult>('/monitor/jobs', body),
  updateJob: (id: ID, body: JobSave) =>
    api.put<null>(`/monitor/jobs/${id}`, body),
  updateJobStatus: (id: ID, status: Status) =>
    api.put<null>(`/monitor/jobs/${id}/status`, { status }),
  deleteJob: (id: ID) => api.delete<null>(`/monitor/jobs/${id}`),
  runJobNow: (id: ID) => api.post<JobLog>(`/monitor/jobs/${id}/run`),
  listJobLogs: (q: JobLogQuery) =>
    api.get<PageResult<JobLog>>('/monitor/jobs/logs', q),
}

// ---------------- devtools (dev-only: devtools) ----------------
export const devtoolsApi = {
  getOpenAPIDocument: () => api.get<OpenAPIDocument>('/devtools/openapi'),
}
// ---------------- message (optional feature: message) ----------------
export interface MessageQuery extends PageParams {
  keyword?: string
  category?: MessageItem['category']
  unreadOnly?: boolean
}
export const messageApi = {
  listMessages: (q?: MessageQuery) => api.get<MessagePage>('/message/inbox', q),
  getUnreadMessageCount: () =>
    api.get<UnreadCountResult>('/message/inbox/unread-count'),
  sendMessage: (body: MessageSendRequest) =>
    api.post<MessageSendResult>('/message/inbox', body),
  markAllMessagesRead: () => api.post<null>('/message/inbox/read-all'),
  markMessageRead: (id: ID) => api.put<null>(`/message/inbox/${id}/read`),
  deleteMessage: (id: ID) => api.delete<null>(`/message/inbox/${id}`),
}

// ---------------- notify (optional feature: notify) ----------------
export interface NotifyTemplateQuery extends PageParams {
  keyword?: string
  channelType?: NotifyChannelType
  locale?: string
}
export interface NotifyLogQuery extends PageParams {
  keyword?: string
  channelType?: NotifyChannelType
  status?: ResultStatus
}
export const notifyApi = {
  listNotifyChannels: () => api.get<NotifyChannel[]>('/notify/channels'),
  createNotifyChannel: (body: NotifyChannelSave) =>
    api.post<IdResult>('/notify/channels', body),
  updateNotifyChannel: (id: ID, body: NotifyChannelSave) =>
    api.put<null>(`/notify/channels/${id}`, body),
  deleteNotifyChannel: (id: ID) => api.delete<null>(`/notify/channels/${id}`),
  listNotifyTemplates: (q: NotifyTemplateQuery) =>
    api.get<PageResult<NotifyTemplate>>('/notify/templates', q),
  createNotifyTemplate: (body: NotifyTemplateSave) =>
    api.post<IdResult>('/notify/templates', body),
  updateNotifyTemplate: (id: ID, body: NotifyTemplateSave) =>
    api.put<null>(`/notify/templates/${id}`, body),
  deleteNotifyTemplate: (id: ID) => api.delete<null>(`/notify/templates/${id}`),
  listNotifyLogs: (q: NotifyLogQuery) =>
    api.get<PageResult<NotifyLog>>('/notify/logs', q),
  sendNotify: (body: NotifySendRequest) =>
    api.post<NotifyLog>('/notify/send', body),
}

// ---------------- social (optional feature: social) ----------------
export const socialApi = {
  listOAuthProviders: () =>
    api.get<OAuthProviderBrief[]>('/public/oauth/providers'),
  getOAuthAuthorizeUrl: (
    provider: string,
    q?: { tenantCode?: string; redirectUri?: string }
  ) =>
    api.get<OAuthAuthorizeResult>(
      `/public/oauth/${encodeURIComponent(provider)}/authorize`,
      q
    ),
  oauthCallback: (provider: string, body: OAuthCallbackRequest) =>
    api.post<TokenPair>(
      `/public/oauth/${encodeURIComponent(provider)}/callback`,
      body
    ),
  listMySocials: () => api.get<UserSocial[]>('/auth/me/socials'),
  bindMySocial: (provider: string, body: OAuthCallbackRequest) =>
    api.post<null>(
      `/auth/me/socials/${encodeURIComponent(provider)}/bind`,
      body
    ),
  unbindMySocial: (id: ID) => api.delete<null>(`/auth/me/socials/${id}`),
}

// @rbac-gen:apis
