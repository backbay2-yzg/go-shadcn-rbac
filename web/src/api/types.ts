/**
 * 接口类型。全部来自契约生成的 schema.d.ts（`pnpm gen:api`），此处只做别名，禁止手写字段。
 */
import type { components } from './schema'

type S = components['schemas']

export type ID = S['ID']
export type Status = S['Status']
export type ResultStatus = S['ResultStatus']
export type DataScope = S['DataScope']
export type FieldError = S['FieldError']
export type IdResult = S['IdResult']
export type Option = S['Option']

export type PublicConfig = S['PublicConfig']
export type CaptchaChallenge = S['CaptchaChallenge']
export type TenantResolveResult = S['TenantResolveResult']
export type LoginRequest = S['LoginRequest']
export type VerifyPasswordRequest = S['VerifyPasswordRequest']
export type TokenPair = S['TokenPair']
export type CurrentUser = S['CurrentUser']
export type MenuItem = S['MenuItem']
export type UpdateProfileRequest = S['UpdateProfileRequest']
export type ChangePasswordRequest = S['ChangePasswordRequest']
export type AvatarUploadResult = S['AvatarUploadResult']

export type User = S['User']
export type UserCreate = S['UserCreate']
export type UserUpdate = S['UserUpdate']
export type RoleOption = S['RoleOption']
export type UserImportReport = S['UserImportReport']

export type Role = S['Role']
export type RoleSave = S['RoleSave']
export type RoleDataScope = S['RoleDataScope']
export type RoleUserItem = S['RoleUserItem']

export type Permission = S['Permission']
export type PermissionSave = S['PermissionSave']
export type PermissionType = Permission['type']

export type Dept = S['Dept']
export type DeptSave = S['DeptSave']

export type Post = S['Post']
export type PostSave = S['PostSave']
export type PostOption = S['PostOption']

export type DictType = S['DictType']
export type DictTypeSave = S['DictTypeSave']
export type DictData = S['DictData']
export type DictDataSave = S['DictDataSave']
export type DictOption = S['DictOption']

export type ConfigValueType = S['ConfigValueType']
export type SysConfigItem = S['SysConfigItem']
export type SysConfigSave = S['SysConfigSave']
export type TenantConfigOverrideRequest = S['TenantConfigOverrideRequest']

export type OnlineSession = S['OnlineSession']
export type LoginLog = S['LoginLog']
export type OperationLog = S['OperationLog']

export type Tenant = S['Tenant']
export type TenantCreate = S['TenantCreate']
export type TenantUpdate = S['TenantUpdate']
export type TenantPackage = S['TenantPackage']
export type TenantPackageSave = S['TenantPackageSave']

export type FileItem = S['FileItem']
export type FileDownloadUrl = S['FileDownloadUrl']
export type StorageConfig = S['StorageConfig']
export type StorageConfigSave = S['StorageConfigSave']

export type NoticeType = S['NoticeType']
export type NoticeAttachment = S['NoticeAttachment']
export type Notice = S['Notice']
export type NoticeSave = S['NoticeSave']
export type PublishedNotice = S['PublishedNotice']
export type PublishedNoticePage = S['PublishedNoticePage']

export type JobHandlerOption = S['JobHandlerOption']
export type Job = S['Job']
export type JobSave = S['JobSave']
export type JobLog = S['JobLog']

export type ServerStats = S['ServerStats']
export type CacheStats = S['CacheStats']
export type CacheKeyItem = S['CacheKeyItem']

export type OpenAPIEndpoint = S['OpenAPIEndpoint']
export type OpenAPIDocument = S['OpenAPIDocument']

export type MessageItem = S['Message']
export type MessagePage = S['MessagePage']
export type MessageSendRequest = S['MessageSendRequest']
export type MessageSendResult = S['MessageSendResult']
export type UnreadCountResult = S['UnreadCountResult']

export type NotifyChannelType = S['NotifyChannelType']
export type NotifyDriver = S['NotifyDriver']
export type NotifyChannel = S['NotifyChannel']
export type NotifyChannelSave = S['NotifyChannelSave']
export type NotifyTemplate = S['NotifyTemplate']
export type NotifyTemplateSave = S['NotifyTemplateSave']
export type NotifyLog = S['NotifyLog']
export type NotifySendRequest = S['NotifySendRequest']

export type SendVerifyCodeRequest = S['SendVerifyCodeRequest']
export type RegisterRequest = S['RegisterRequest']
export type SelfResetPasswordRequest = S['SelfResetPasswordRequest']

export type OAuthProviderBrief = S['OAuthProviderBrief']
export type OAuthAuthorizeResult = S['OAuthAuthorizeResult']
export type OAuthCallbackRequest = S['OAuthCallbackRequest']
export type UserSocial = S['UserSocial']

export type MFAStatus = S['MFAStatus']
export type MFASetupResult = S['MFASetupResult']
export type MFAEnableResult = S['MFAEnableResult']
export type MFAVerifyLoginRequest = S['MFAVerifyLoginRequest']

export type DashboardStats = S['DashboardStats']
export type APIAccessLog = S['APIAccessLog']
// @rbac-gen:types

/** 分页响应 */
export interface PageResult<T> {
  items: T[]
  total: number
  page: number
  pageSize: number
}

/** 分页查询参数 */
export interface PageParams {
  page?: number
  pageSize?: number
}

/** 统一响应体 */
export interface Envelope<T> {
  code: number
  message: string
  data: T
  requestId: string
  errors?: FieldError[]
}
