package router

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"rbac/server/internal/app"
	"rbac/server/internal/middleware"
	"rbac/server/internal/module/auth"
	"rbac/server/internal/module/dept"
	"rbac/server/internal/module/devtools"
	"rbac/server/internal/module/dict"
	"rbac/server/internal/module/file"
	"rbac/server/internal/module/job"
	"rbac/server/internal/module/message"
	"rbac/server/internal/module/monitor"
	"rbac/server/internal/module/notice"
	"rbac/server/internal/module/notify"
	"rbac/server/internal/module/permission"
	"rbac/server/internal/module/post"
	"rbac/server/internal/module/public"
	"rbac/server/internal/module/role"
	"rbac/server/internal/module/social"
	"rbac/server/internal/module/sysconfig"
	"rbac/server/internal/module/tenant"
	"rbac/server/internal/module/user"
	// @rbac-gen:imports
)

// BasePath 所有接口的前缀（与契约 servers.url 一致）。
const BasePath = "/api/v1"

// Route 一条接口定义。必须与 contracts/openapi.yaml 保持一致（由 contract_test.go 校验）。
type Route struct {
	Method      string
	Path        string // gin 风格路径，如 /system/users/:id
	OperationID string
	Perm        string // 权限码；空字符串表示仅需登录
	Public      bool   // 公开接口（无需登录）
	Feature     string // 依赖的功能开关
	NoAudit     bool   // 写操作默认记录操作日志，设为 true 关闭
	Handler     gin.HandlerFunc
}

// Routes 返回全部接口定义。新增接口时在此登记。
func Routes(a *app.App) []Route {
	pub := public.NewHandler(a)
	au := auth.NewHandler(a)
	us := user.NewHandler(a)
	ro := role.NewHandler(a)
	pe := permission.NewHandler(a)
	de := dept.NewHandler(a)
	po := post.NewHandler(a)
	di := dict.NewHandler(a)
	sc := sysconfig.NewHandler(a)
	fi := file.NewHandler(a)
	no := notice.NewHandler(a)
	ms := message.NewHandler(a)
	nf := notify.NewHandler(a)
	mo := monitor.NewHandler(a)
	jo := job.NewHandler(a)
	dt := devtools.NewHandler(a)
	so := social.NewHandler(a)
	te := tenant.NewHandler(a)
	// @rbac-gen:handlers

	const (
		GET    = http.MethodGet
		POST   = http.MethodPost
		PUT    = http.MethodPut
		DELETE = http.MethodDelete
	)

	return []Route{
		// public
		{Method: GET, Path: "/health", OperationID: "health", Public: true, Handler: pub.Health},
		{Method: GET, Path: "/public/config", OperationID: "getPublicConfig", Public: true, Handler: pub.Config},
		{Method: GET, Path: "/public/tenant/resolve", OperationID: "resolveTenant", Public: true, Handler: pub.ResolveTenant},
		{Method: GET, Path: "/public/captcha", OperationID: "getCaptcha", Public: true, Handler: pub.Captcha},
		{Method: GET, Path: "/public/files/ticket/:token", OperationID: "downloadFileByTicket", Public: true, Handler: fi.DownloadByTicket},

		// auth
		{Method: POST, Path: "/auth/login", OperationID: "login", Public: true, NoAudit: true, Handler: au.Login},
		{Method: POST, Path: "/auth/refresh", OperationID: "refreshToken", Public: true, NoAudit: true, Handler: au.Refresh},
		{Method: POST, Path: "/auth/logout", OperationID: "logout", NoAudit: true, Handler: au.Logout},
		{Method: POST, Path: "/auth/verify-password", OperationID: "verifyPassword", NoAudit: true, Handler: au.VerifyPassword},
		{Method: POST, Path: "/auth/send-code", OperationID: "sendVerifyCode", Public: true, Feature: "notify", NoAudit: true, Handler: au.SendVerifyCode},
		{Method: POST, Path: "/auth/register", OperationID: "register", Public: true, Feature: "notify", NoAudit: true, Handler: au.Register},
		{Method: POST, Path: "/auth/reset-password", OperationID: "resetPassword", Public: true, Feature: "notify", NoAudit: true, Handler: au.ResetPassword},
		{Method: POST, Path: "/auth/mfa/verify", OperationID: "verifyMFALogin", Public: true, Feature: "mfa", NoAudit: true, Handler: au.VerifyMFALogin},
		{Method: GET, Path: "/auth/me/mfa", OperationID: "getMyMFAStatus", Feature: "mfa", Handler: au.GetMyMFAStatus},
		{Method: POST, Path: "/auth/me/mfa/setup", OperationID: "setupMyMFA", Feature: "mfa", NoAudit: true, Handler: au.SetupMyMFA},
		{Method: POST, Path: "/auth/me/mfa/enable", OperationID: "enableMyMFA", Feature: "mfa", Handler: au.EnableMyMFA},
		{Method: POST, Path: "/auth/me/mfa/disable", OperationID: "disableMyMFA", Feature: "mfa", Handler: au.DisableMyMFA},
		{Method: POST, Path: "/system/users/:id/mfa/reset", OperationID: "resetUserMFA", Perm: "system:user:resetMfa", Feature: "mfa", Handler: au.ResetUserMFA},
		{Method: GET, Path: "/auth/me", OperationID: "getCurrentUser", Handler: au.Me},
		{Method: GET, Path: "/auth/menus", OperationID: "getCurrentMenus", Handler: au.Menus},
		{Method: PUT, Path: "/auth/profile", OperationID: "updateProfile", Handler: au.UpdateProfile},
		{Method: PUT, Path: "/auth/password", OperationID: "changePassword", Handler: au.ChangePassword},
		{Method: POST, Path: "/auth/me/avatar", OperationID: "uploadMyAvatar", Handler: au.UploadAvatar},
		{Method: GET, Path: "/auth/me/sessions", OperationID: "listMySessions", Handler: au.ListMySessions},
		{Method: DELETE, Path: "/auth/me/sessions/:id", OperationID: "revokeMySession", Handler: au.RevokeMySession},
		{Method: GET, Path: "/auth/me/login-logs", OperationID: "listMyLoginLogs", Handler: au.ListMyLoginLogs},

		// users
		{Method: GET, Path: "/system/users", OperationID: "listUsers", Perm: "system:user:list", Handler: us.List},
		{Method: POST, Path: "/system/users", OperationID: "createUser", Perm: "system:user:create", Handler: us.Create},
		{Method: GET, Path: "/system/users/import-template", OperationID: "downloadUserImportTemplate", Perm: "system:user:import", Handler: us.ImportTemplate},
		{Method: POST, Path: "/system/users/import", OperationID: "importUsers", Perm: "system:user:import", Handler: us.Import},
		{Method: GET, Path: "/system/users/export", OperationID: "exportUsers", Perm: "system:user:export", Handler: us.Export},
		{Method: POST, Path: "/system/users/batch-delete", OperationID: "batchDeleteUsers", Perm: "system:user:delete", Handler: us.BatchDelete},
		{Method: PUT, Path: "/system/users/batch-status", OperationID: "batchUpdateUserStatus", Perm: "system:user:update", Handler: us.BatchUpdateStatus},
		{Method: GET, Path: "/system/users/:id", OperationID: "getUser", Perm: "system:user:query", Handler: us.Get},
		{Method: PUT, Path: "/system/users/:id", OperationID: "updateUser", Perm: "system:user:update", Handler: us.Update},
		{Method: DELETE, Path: "/system/users/:id", OperationID: "deleteUser", Perm: "system:user:delete", Handler: us.Delete},
		{Method: PUT, Path: "/system/users/:id/password", OperationID: "resetUserPassword", Perm: "system:user:resetPwd", Handler: us.ResetPassword},
		{Method: PUT, Path: "/system/users/:id/status", OperationID: "updateUserStatus", Perm: "system:user:update", Handler: us.UpdateStatus},
		{Method: POST, Path: "/system/users/:id/unlock", OperationID: "unlockUser", Perm: "system:user:unlock", Handler: us.Unlock},

		// roles
		{Method: GET, Path: "/system/roles", OperationID: "listRoles", Perm: "system:role:list", Handler: ro.List},
		{Method: POST, Path: "/system/roles", OperationID: "createRole", Perm: "system:role:create", Handler: ro.Create},
		{Method: GET, Path: "/system/roles/options", OperationID: "listRoleOptions", Handler: ro.Options},
		{Method: GET, Path: "/system/roles/export", OperationID: "exportRoles", Perm: "system:role:export", Handler: ro.Export},
		{Method: GET, Path: "/system/roles/:id", OperationID: "getRole", Perm: "system:role:query", Handler: ro.Get},
		{Method: PUT, Path: "/system/roles/:id", OperationID: "updateRole", Perm: "system:role:update", Handler: ro.Update},
		{Method: DELETE, Path: "/system/roles/:id", OperationID: "deleteRole", Perm: "system:role:delete", Handler: ro.Delete},
		{Method: GET, Path: "/system/roles/:id/permissions", OperationID: "getRolePermissions", Perm: "system:role:query", Handler: ro.GetPermissions},
		{Method: PUT, Path: "/system/roles/:id/permissions", OperationID: "updateRolePermissions", Perm: "system:role:assign", Handler: ro.UpdatePermissions},
		{Method: GET, Path: "/system/roles/:id/data-scope", OperationID: "getRoleDataScope", Perm: "system:role:query", Handler: ro.GetDataScope},
		{Method: PUT, Path: "/system/roles/:id/data-scope", OperationID: "updateRoleDataScope", Perm: "system:role:assign", Handler: ro.UpdateDataScope},
		{Method: GET, Path: "/system/roles/:id/users", OperationID: "listRoleUsers", Perm: "system:role:query", Handler: ro.ListUsers},
		{Method: POST, Path: "/system/roles/:id/users", OperationID: "assignRoleUsers", Perm: "system:role:assign", Handler: ro.AssignUsers},
		{Method: POST, Path: "/system/roles/:id/users/unassign", OperationID: "unassignRoleUsers", Perm: "system:role:assign", Handler: ro.UnassignUsers},

		// permissions (menus)
		{Method: GET, Path: "/system/permissions", OperationID: "listPermissions", Perm: "system:menu:list", Handler: pe.List},
		{Method: POST, Path: "/system/permissions", OperationID: "createPermission", Perm: "system:menu:create", Handler: pe.Create},
		{Method: GET, Path: "/system/permissions/options", OperationID: "listAssignablePermissions", Handler: pe.Options},
		{Method: PUT, Path: "/system/permissions/:id", OperationID: "updatePermission", Perm: "system:menu:update", Handler: pe.Update},
		{Method: DELETE, Path: "/system/permissions/:id", OperationID: "deletePermission", Perm: "system:menu:delete", Handler: pe.Delete},

		// depts
		{Method: GET, Path: "/system/depts", OperationID: "listDepts", Perm: "system:dept:list", Handler: de.List},
		{Method: POST, Path: "/system/depts", OperationID: "createDept", Perm: "system:dept:create", Handler: de.Create},
		{Method: GET, Path: "/system/depts/options", OperationID: "listDeptOptions", Handler: de.Options},
		{Method: PUT, Path: "/system/depts/:id", OperationID: "updateDept", Perm: "system:dept:update", Handler: de.Update},
		{Method: DELETE, Path: "/system/depts/:id", OperationID: "deleteDept", Perm: "system:dept:delete", Handler: de.Delete},

		// posts
		{Method: GET, Path: "/system/posts", OperationID: "listPosts", Perm: "system:post:list", Handler: po.List},
		{Method: POST, Path: "/system/posts", OperationID: "createPost", Perm: "system:post:create", Handler: po.Create},
		{Method: GET, Path: "/system/posts/options", OperationID: "listPostOptions", Handler: po.Options},
		{Method: GET, Path: "/system/posts/:id", OperationID: "getPost", Perm: "system:post:query", Handler: po.Get},
		{Method: PUT, Path: "/system/posts/:id", OperationID: "updatePost", Perm: "system:post:update", Handler: po.Update},
		{Method: DELETE, Path: "/system/posts/:id", OperationID: "deletePost", Perm: "system:post:delete", Handler: po.Delete},

		// dicts
		{Method: GET, Path: "/system/dict-types", OperationID: "listDictTypes", Perm: "system:dict:list", Handler: di.ListTypes},
		{Method: POST, Path: "/system/dict-types", OperationID: "createDictType", Perm: "system:dict:create", Handler: di.CreateType},
		{Method: PUT, Path: "/system/dict-types/:id", OperationID: "updateDictType", Perm: "system:dict:update", Handler: di.UpdateType},
		{Method: DELETE, Path: "/system/dict-types/:id", OperationID: "deleteDictType", Perm: "system:dict:delete", Handler: di.DeleteType},
		{Method: POST, Path: "/system/dict-types/:id/override", OperationID: "overrideDictType", Perm: "system:dict:create", Handler: di.OverrideType},
		{Method: GET, Path: "/system/dict-data", OperationID: "listDictData", Perm: "system:dict:list", Handler: di.ListData},
		{Method: POST, Path: "/system/dict-data", OperationID: "createDictData", Perm: "system:dict:create", Handler: di.CreateData},
		{Method: PUT, Path: "/system/dict-data/:id", OperationID: "updateDictData", Perm: "system:dict:update", Handler: di.UpdateData},
		{Method: DELETE, Path: "/system/dict-data/:id", OperationID: "deleteDictData", Perm: "system:dict:delete", Handler: di.DeleteData},
		{Method: GET, Path: "/system/dicts/:typeCode", OperationID: "getDictOptions", Handler: di.Options},

		// configs
		{Method: GET, Path: "/system/configs", OperationID: "listConfigs", Perm: "system:config:list", Handler: sc.List},
		{Method: POST, Path: "/system/configs", OperationID: "createConfig", Perm: "system:config:create", Handler: sc.Create},
		{Method: PUT, Path: "/system/configs/:id", OperationID: "updateConfig", Perm: "system:config:update", Handler: sc.Update},
		{Method: DELETE, Path: "/system/configs/:id", OperationID: "deleteConfig", Perm: "system:config:delete", Handler: sc.Delete},
		{Method: PUT, Path: "/system/configs/:id/override", OperationID: "setTenantConfigOverride", Perm: "system:config:update", Handler: sc.SetOverride},
		{Method: DELETE, Path: "/system/configs/:id/override", OperationID: "resetTenantConfigOverride", Perm: "system:config:update", Handler: sc.ResetOverride},

		// files & storages
		{Method: GET, Path: "/files", OperationID: "listFiles", Perm: "files:file:list", Handler: fi.List},
		{Method: POST, Path: "/files", OperationID: "uploadFile", Perm: "files:file:upload", Handler: fi.Upload},
		{Method: GET, Path: "/files/:id/url", OperationID: "getFileDownloadUrl", Handler: fi.DownloadURL},
		{Method: GET, Path: "/files/:id/download", OperationID: "downloadFile", Perm: "files:file:download", Handler: fi.Download},
		{Method: DELETE, Path: "/files/:id", OperationID: "deleteFile", Perm: "files:file:delete", Handler: fi.Delete},
		{Method: GET, Path: "/storages", OperationID: "listStorageConfigs", Perm: "files:storage:list", Handler: fi.ListStorages},
		{Method: POST, Path: "/storages", OperationID: "createStorageConfig", Perm: "files:storage:create", Handler: fi.CreateStorage},
		{Method: PUT, Path: "/storages/:id", OperationID: "updateStorageConfig", Perm: "files:storage:update", Handler: fi.UpdateStorage},
		{Method: DELETE, Path: "/storages/:id", OperationID: "deleteStorageConfig", Perm: "files:storage:delete", Handler: fi.DeleteStorage},

		// notice (optional feature: notice)
		{Method: GET, Path: "/message/notices", OperationID: "listNotices", Perm: "message:notice:list", Feature: "notice", Handler: no.List},
		{Method: POST, Path: "/message/notices", OperationID: "createNotice", Perm: "message:notice:create", Feature: "notice", Handler: no.Create},
		{Method: GET, Path: "/message/notices/published", OperationID: "listPublishedNotices", Feature: "notice", Handler: no.ListPublished},
		{Method: GET, Path: "/message/notices/:id", OperationID: "getNotice", Perm: "message:notice:query", Feature: "notice", Handler: no.Get},
		{Method: PUT, Path: "/message/notices/:id", OperationID: "updateNotice", Perm: "message:notice:update", Feature: "notice", Handler: no.Update},
		{Method: DELETE, Path: "/message/notices/:id", OperationID: "deleteNotice", Perm: "message:notice:delete", Feature: "notice", Handler: no.Delete},
		{Method: POST, Path: "/message/notices/:id/read", OperationID: "markNoticeRead", Feature: "notice", NoAudit: true, Handler: no.MarkRead},

		// message inbox & SSE (optional feature: message)
		{Method: GET, Path: "/message/inbox", OperationID: "listMessages", Perm: "message:inbox:list", Feature: "message", Handler: ms.List},
		{Method: GET, Path: "/message/inbox/unread-count", OperationID: "getUnreadMessageCount", Perm: "message:inbox:list", Feature: "message", Handler: ms.UnreadCount},
		{Method: POST, Path: "/message/inbox", OperationID: "sendMessage", Perm: "message:inbox:send", Feature: "message", Handler: ms.Send},
		{Method: POST, Path: "/message/inbox/read-all", OperationID: "markAllMessagesRead", Perm: "message:inbox:list", Feature: "message", NoAudit: true, Handler: ms.MarkAllRead},
		{Method: PUT, Path: "/message/inbox/:id/read", OperationID: "markMessageRead", Perm: "message:inbox:list", Feature: "message", NoAudit: true, Handler: ms.MarkRead},
		{Method: DELETE, Path: "/message/inbox/:id", OperationID: "deleteMessage", Perm: "message:inbox:delete", Feature: "message", Handler: ms.Delete},
		{Method: GET, Path: "/message/stream", OperationID: "streamMessages", Feature: "message", Handler: ms.Stream},

		// notify (optional feature: notify)
		{Method: GET, Path: "/notify/channels", OperationID: "listNotifyChannels", Perm: "message:channel:list", Feature: "notify", Handler: nf.ListChannels},
		{Method: POST, Path: "/notify/channels", OperationID: "createNotifyChannel", Perm: "message:channel:create", Feature: "notify", Handler: nf.CreateChannel},
		{Method: PUT, Path: "/notify/channels/:id", OperationID: "updateNotifyChannel", Perm: "message:channel:update", Feature: "notify", Handler: nf.UpdateChannel},
		{Method: DELETE, Path: "/notify/channels/:id", OperationID: "deleteNotifyChannel", Perm: "message:channel:delete", Feature: "notify", Handler: nf.DeleteChannel},
		{Method: GET, Path: "/notify/templates", OperationID: "listNotifyTemplates", Perm: "message:template:list", Feature: "notify", Handler: nf.ListTemplates},
		{Method: POST, Path: "/notify/templates", OperationID: "createNotifyTemplate", Perm: "message:template:create", Feature: "notify", Handler: nf.CreateTemplate},
		{Method: PUT, Path: "/notify/templates/:id", OperationID: "updateNotifyTemplate", Perm: "message:template:update", Feature: "notify", Handler: nf.UpdateTemplate},
		{Method: DELETE, Path: "/notify/templates/:id", OperationID: "deleteNotifyTemplate", Perm: "message:template:delete", Feature: "notify", Handler: nf.DeleteTemplate},
		{Method: GET, Path: "/notify/logs", OperationID: "listNotifyLogs", Perm: "message:sendLog:list", Feature: "notify", Handler: nf.ListLogs},
		{Method: POST, Path: "/notify/send", OperationID: "sendNotify", Perm: "message:sendLog:send", Feature: "notify", Handler: nf.Send},

		// monitor
		{Method: GET, Path: "/monitor/online-sessions", OperationID: "listOnlineSessions", Perm: "monitor:online:list", Handler: mo.ListSessions},
		{Method: DELETE, Path: "/monitor/online-sessions/:id", OperationID: "kickSession", Perm: "monitor:online:kick", Handler: mo.Kick},
		{Method: GET, Path: "/monitor/login-logs", OperationID: "listLoginLogs", Perm: "monitor:loginLog:list", Handler: mo.ListLoginLogs},
		{Method: GET, Path: "/monitor/login-logs/export", OperationID: "exportLoginLogs", Perm: "monitor:loginLog:export", Handler: mo.ExportLoginLogs},
		{Method: POST, Path: "/monitor/login-logs/batch-delete", OperationID: "batchDeleteLoginLogs", Perm: "monitor:loginLog:delete", Handler: mo.BatchDeleteLoginLogs},
		{Method: DELETE, Path: "/monitor/login-logs/clear", OperationID: "clearLoginLogs", Perm: "monitor:loginLog:delete", Handler: mo.ClearLoginLogs},
		{Method: GET, Path: "/monitor/operation-logs", OperationID: "listOperationLogs", Perm: "monitor:operLog:list", Handler: mo.ListOperationLogs},
		{Method: GET, Path: "/monitor/operation-logs/export", OperationID: "exportOperationLogs", Perm: "monitor:operLog:export", Handler: mo.ExportOperationLogs},
		{Method: POST, Path: "/monitor/operation-logs/batch-delete", OperationID: "batchDeleteOperationLogs", Perm: "monitor:operLog:delete", Handler: mo.BatchDeleteOperationLogs},
		{Method: DELETE, Path: "/monitor/operation-logs/clear", OperationID: "clearOperationLogs", Perm: "monitor:operLog:delete", Handler: mo.ClearOperationLogs},
		{Method: GET, Path: "/monitor/api-logs", OperationID: "listApiLogs", Perm: "monitor:apiLog:list", Handler: mo.ListAPILogs},
		{Method: GET, Path: "/dashboard/stats", OperationID: "getDashboardStats", Handler: mo.DashboardStats},

		// jobs (optional feature: job, platform-only)
		{Method: GET, Path: "/monitor/jobs", OperationID: "listJobs", Perm: "monitor:job:list", Feature: "job", Handler: jo.List},
		{Method: POST, Path: "/monitor/jobs", OperationID: "createJob", Perm: "monitor:job:create", Feature: "job", Handler: jo.Create},
		{Method: GET, Path: "/monitor/jobs/handlers", OperationID: "listJobHandlers", Perm: "monitor:job:list", Feature: "job", Handler: jo.ListHandlers},
		{Method: GET, Path: "/monitor/jobs/logs", OperationID: "listJobLogs", Perm: "monitor:job:log", Feature: "job", Handler: jo.ListLogs},
		{Method: PUT, Path: "/monitor/jobs/:id", OperationID: "updateJob", Perm: "monitor:job:update", Feature: "job", Handler: jo.Update},
		{Method: DELETE, Path: "/monitor/jobs/:id", OperationID: "deleteJob", Perm: "monitor:job:delete", Feature: "job", Handler: jo.Delete},
		{Method: PUT, Path: "/monitor/jobs/:id/status", OperationID: "updateJobStatus", Perm: "monitor:job:update", Feature: "job", Handler: jo.UpdateStatus},
		{Method: POST, Path: "/monitor/jobs/:id/run", OperationID: "runJobNow", Perm: "monitor:job:run", Feature: "job", Handler: jo.RunNow},

		// server & cache monitor (optional feature: server-monitor, platform-only)
		{Method: GET, Path: "/monitor/server", OperationID: "getServerStats", Perm: "monitor:server:view", Feature: "server-monitor", Handler: mo.ServerStats},
		{Method: GET, Path: "/monitor/cache", OperationID: "getCacheStats", Perm: "monitor:cache:view", Feature: "server-monitor", Handler: mo.CacheStats},
		{Method: GET, Path: "/monitor/cache/keys", OperationID: "listCacheKeys", Perm: "monitor:cache:view", Feature: "server-monitor", Handler: mo.ListCacheKeys},
		{Method: DELETE, Path: "/monitor/cache/keys", OperationID: "deleteCacheKey", Perm: "monitor:cache:delete", Feature: "server-monitor", Handler: mo.DeleteCacheKey},

		// devtools (dev-only feature: devtools)
		{Method: GET, Path: "/devtools/openapi", OperationID: "getOpenAPIDocument", Perm: "devtools:apidocs:view", Feature: "devtools", Handler: dt.OpenAPIDocument},

		// social OAuth/OIDC (optional feature: social)
		{Method: GET, Path: "/public/oauth/providers", OperationID: "listOAuthProviders", Public: true, Feature: "social", Handler: so.ListProviders},
		{Method: GET, Path: "/public/oauth/:provider/authorize", OperationID: "getOAuthAuthorizeUrl", Public: true, Feature: "social", Handler: so.Authorize},
		{Method: POST, Path: "/public/oauth/:provider/callback", OperationID: "oauthCallback", Public: true, Feature: "social", NoAudit: true, Handler: so.Callback},
		{Method: GET, Path: "/auth/me/socials", OperationID: "listMySocials", Feature: "social", Handler: so.ListMine},
		{Method: POST, Path: "/auth/me/socials/:provider/bind", OperationID: "bindMySocial", Feature: "social", Handler: so.BindMine},
		{Method: DELETE, Path: "/auth/me/socials/:id", OperationID: "unbindMySocial", Feature: "social", Handler: so.UnbindMine},

		// tenant (platform)
		{Method: GET, Path: "/tenant/tenants", OperationID: "listTenants", Perm: "tenant:tenant:list", Feature: "tenant", Handler: te.List},
		{Method: POST, Path: "/tenant/tenants", OperationID: "createTenant", Perm: "tenant:tenant:create", Feature: "tenant", Handler: te.Create},
		{Method: GET, Path: "/tenant/tenants/:id", OperationID: "getTenant", Perm: "tenant:tenant:query", Feature: "tenant", Handler: te.Get},
		{Method: PUT, Path: "/tenant/tenants/:id", OperationID: "updateTenant", Perm: "tenant:tenant:update", Feature: "tenant", Handler: te.Update},
		{Method: DELETE, Path: "/tenant/tenants/:id", OperationID: "deleteTenant", Perm: "tenant:tenant:delete", Feature: "tenant", Handler: te.Delete},
		{Method: POST, Path: "/tenant/tenants/:id/impersonate", OperationID: "impersonateTenant", Perm: "tenant:tenant:update", Feature: "tenant", Handler: te.Impersonate},
		{Method: GET, Path: "/tenant/packages", OperationID: "listTenantPackages", Perm: "tenant:package:list", Feature: "tenant", Handler: te.ListPackages},
		{Method: POST, Path: "/tenant/packages", OperationID: "createTenantPackage", Perm: "tenant:package:create", Feature: "tenant", Handler: te.CreatePackage},
		{Method: GET, Path: "/tenant/packages/options", OperationID: "listTenantPackageOptions", Perm: "tenant:tenant:list", Feature: "tenant", Handler: te.PackageOptions},
		{Method: GET, Path: "/tenant/packages/:id", OperationID: "getTenantPackage", Perm: "tenant:package:query", Feature: "tenant", Handler: te.GetPackage},
		{Method: PUT, Path: "/tenant/packages/:id", OperationID: "updateTenantPackage", Perm: "tenant:package:update", Feature: "tenant", Handler: te.UpdatePackage},
		{Method: DELETE, Path: "/tenant/packages/:id", OperationID: "deleteTenantPackage", Perm: "tenant:package:delete", Feature: "tenant", Handler: te.DeletePackage},

		// @rbac-gen:routes
	}
}

// New 构建 gin 引擎并注册全部路由。
//
// 全局中间件顺序：RequestID -> Trace -> Locale -> Metrics -> Logger -> Recovery -> CORS -> IPBlacklist -> RateLimit
// 受保护接口的中间件顺序：Feature -> Auth -> Audit -> TenantGuard -> Permission -> PasswordGuard -> MFAGuard -> DemoGuard(非 GET) -> Handler
func New(a *app.App) *gin.Engine {
	if a.Cfg.IsProd() {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	_ = r.SetTrustedProxies(a.Cfg.Server.TrustedProxies)
	r.Use(
		middleware.RequestID(),
		middleware.Trace(),
		middleware.Locale(),
		middleware.Metrics(),
		middleware.Logger(),
		middleware.Recovery(),
		middleware.CORS(a.Cfg.Server.CORSOrigins),
		middleware.IPBlacklist(a),
		middleware.RateLimit(a),
	)
	r.NoRoute(func(c *gin.Context) { middlewareNotFound(c) })
	if a.Cfg.Observability.MetricsEnabled && (!a.Cfg.IsProd() || strings.TrimSpace(a.Cfg.Observability.MetricsToken) != "") {
		r.GET("/metrics", middleware.MetricsHandlerWithToken(a.Cfg.Observability.MetricsToken))
	}

	api := r.Group(BasePath)
	api.Use(middleware.APIAccessLog(a))
	for _, rt := range Routes(a) {
		var chain []gin.HandlerFunc
		if rt.Feature != "" {
			chain = append(chain, middleware.Feature(a, rt.Feature))
		}
		if !rt.Public {
			chain = append(chain, middleware.Auth(a))
			if rt.Method != http.MethodGet && !rt.NoAudit {
				chain = append(chain, middleware.Audit(a, middleware.AuditMeta{OperationID: rt.OperationID, Permission: rt.Perm}))
			}
			chain = append(chain,
				middleware.TenantGuard(a),
				middleware.Permission(a, rt.Perm),
				middleware.PasswordGuard(a, rt.OperationID),
				middleware.MFAGuard(a, rt.OperationID),
			)
		}
		if rt.Method != http.MethodGet {
			chain = append(chain, middleware.DemoGuard(a, rt.Method, rt.OperationID))
		}
		chain = append(chain, rt.Handler)
		api.Handle(rt.Method, rt.Path, chain...)
	}
	return r
}
