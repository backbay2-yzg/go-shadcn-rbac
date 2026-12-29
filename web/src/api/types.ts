/**
 * 接口类型。全部来自契约生成的 schema.d.ts（`pnpm gen:api`），此处只做别名，禁止手写字段。
 */
import type { components } from './schema'

type S = components['schemas']

export type ID = S['ID']
export type Status = S['Status']
export type DataScope = S['DataScope']
export type FieldError = S['FieldError']
export type IdResult = S['IdResult']
export type Option = S['Option']

export type PublicConfig = S['PublicConfig']
export type TenantResolveResult = S['TenantResolveResult']
export type LoginRequest = S['LoginRequest']
export type TokenPair = S['TokenPair']
export type CurrentUser = S['CurrentUser']
export type MenuItem = S['MenuItem']
export type UpdateProfileRequest = S['UpdateProfileRequest']
export type ChangePasswordRequest = S['ChangePasswordRequest']

export type User = S['User']
export type UserCreate = S['UserCreate']
export type UserUpdate = S['UserUpdate']
export type RoleOption = S['RoleOption']

export type Role = S['Role']
export type RoleSave = S['RoleSave']
export type RoleDataScope = S['RoleDataScope']

export type Permission = S['Permission']
export type PermissionSave = S['PermissionSave']
export type PermissionType = Permission['type']

export type Dept = S['Dept']
export type DeptSave = S['DeptSave']

export type DictType = S['DictType']
export type DictTypeSave = S['DictTypeSave']
export type DictData = S['DictData']
export type DictDataSave = S['DictDataSave']
export type DictOption = S['DictOption']

export type OnlineSession = S['OnlineSession']
export type LoginLog = S['LoginLog']
export type OperationLog = S['OperationLog']

export type Tenant = S['Tenant']
export type TenantCreate = S['TenantCreate']
export type TenantUpdate = S['TenantUpdate']
export type TenantPackage = S['TenantPackage']
export type TenantPackageSave = S['TenantPackageSave']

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
