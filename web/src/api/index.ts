/**
 * 接口函数：与 contracts/openapi.yaml 一一对应（按 tag 分组，函数名与 operationId 一致）。
 */
import { api } from './client'
import type {
  ChangePasswordRequest,
  CurrentUser,
  DataScope,
  Dept,
  DeptSave,
  DictData,
  DictDataSave,
  DictOption,
  DictType,
  DictTypeSave,
  ID,
  IdResult,
  LoginLog,
  LoginRequest,
  MenuItem,
  OnlineSession,
  OperationLog,
  Option,
  PageParams,
  PageResult,
  Permission,
  PermissionSave,
  PublicConfig,
  Role,
  RoleDataScope,
  RoleOption,
  RoleSave,
  Status,
  Tenant,
  TenantCreate,
  TenantPackage,
  TenantPackageSave,
  TenantResolveResult,
  TenantUpdate,
  TokenPair,
  UpdateProfileRequest,
  User,
  UserCreate,
  UserUpdate,
} from './types'

// ---------------- public ----------------
export const publicApi = {
  getPublicConfig: () => api.get<PublicConfig>('/public/config'),
  resolveTenant: (params: { host?: string; code?: string }) =>
    api.get<TenantResolveResult>('/public/tenant/resolve', params),
}

// ---------------- auth ----------------
export const authApi = {
  login: (body: LoginRequest) => api.post<TokenPair>('/auth/login', body),
  logout: () => api.post<null>('/auth/logout'),
  getCurrentUser: () => api.get<CurrentUser>('/auth/me'),
  getCurrentMenus: () => api.get<MenuItem[]>('/auth/menus'),
  updateProfile: (body: UpdateProfileRequest) =>
    api.put<null>('/auth/profile', body),
  changePassword: (body: ChangePasswordRequest) =>
    api.put<null>('/auth/password', body),
}

// ---------------- users ----------------
export interface UserQuery extends PageParams {
  keyword?: string
  status?: Status
  deptId?: ID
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
}

// ---------------- roles ----------------
export interface RoleQuery extends PageParams {
  keyword?: string
  status?: Status
}
export const roleApi = {
  listRoles: (q: RoleQuery) => api.get<PageResult<Role>>('/system/roles', q),
  listRoleOptions: () => api.get<RoleOption[]>('/system/roles/options'),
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
  updateRoleDataScope: (id: ID, body: { dataScope: DataScope; deptIds: ID[] }) =>
    api.put<null>(`/system/roles/${id}/data-scope`, body),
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

// ---------------- dicts ----------------
export const dictApi = {
  listDictTypes: (q: PageParams & { keyword?: string }) =>
    api.get<PageResult<DictType>>('/system/dict-types', q),
  createDictType: (body: DictTypeSave) =>
    api.post<IdResult>('/system/dict-types', body),
  updateDictType: (id: ID, body: DictTypeSave) =>
    api.put<null>(`/system/dict-types/${id}`, body),
  deleteDictType: (id: ID) => api.delete<null>(`/system/dict-types/${id}`),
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

// ---------------- monitor ----------------
export const monitorApi = {
  listOnlineSessions: (q: PageParams & { username?: string }) =>
    api.get<PageResult<OnlineSession>>('/monitor/online-sessions', q),
  kickSession: (id: ID) => api.delete<null>(`/monitor/online-sessions/${id}`),
  listLoginLogs: (q: PageParams & { username?: string; status?: number }) =>
    api.get<PageResult<LoginLog>>('/monitor/login-logs', q),
  listOperationLogs: (q: PageParams & { username?: string; keyword?: string }) =>
    api.get<PageResult<OperationLog>>('/monitor/operation-logs', q),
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
  listTenantPackages: (q: PageParams & { keyword?: string }) =>
    api.get<PageResult<TenantPackage>>('/tenant/packages', q),
  listTenantPackageOptions: () => api.get<Option[]>('/tenant/packages/options'),
  getTenantPackage: (id: ID) => api.get<TenantPackage>(`/tenant/packages/${id}`),
  createTenantPackage: (body: TenantPackageSave) =>
    api.post<IdResult>('/tenant/packages', body),
  updateTenantPackage: (id: ID, body: TenantPackageSave) =>
    api.put<null>(`/tenant/packages/${id}`, body),
  deleteTenantPackage: (id: ID) => api.delete<null>(`/tenant/packages/${id}`),
}
