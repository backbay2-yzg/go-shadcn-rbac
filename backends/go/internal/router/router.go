package router

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"rbac/server/internal/app"
	"rbac/server/internal/middleware"
	"rbac/server/internal/module/auth"
	"rbac/server/internal/module/dept"
	"rbac/server/internal/module/dict"
	"rbac/server/internal/module/monitor"
	"rbac/server/internal/module/permission"
	"rbac/server/internal/module/public"
	"rbac/server/internal/module/role"
	"rbac/server/internal/module/tenant"
	"rbac/server/internal/module/user"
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
	di := dict.NewHandler(a)
	mo := monitor.NewHandler(a)
	te := tenant.NewHandler(a)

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

		// auth
		{Method: POST, Path: "/auth/login", OperationID: "login", Public: true, NoAudit: true, Handler: au.Login},
		{Method: POST, Path: "/auth/refresh", OperationID: "refreshToken", Public: true, NoAudit: true, Handler: au.Refresh},
		{Method: POST, Path: "/auth/logout", OperationID: "logout", NoAudit: true, Handler: au.Logout},
		{Method: GET, Path: "/auth/me", OperationID: "getCurrentUser", Handler: au.Me},
		{Method: GET, Path: "/auth/menus", OperationID: "getCurrentMenus", Handler: au.Menus},
		{Method: PUT, Path: "/auth/profile", OperationID: "updateProfile", Handler: au.UpdateProfile},
		{Method: PUT, Path: "/auth/password", OperationID: "changePassword", Handler: au.ChangePassword},

		// users
		{Method: GET, Path: "/system/users", OperationID: "listUsers", Perm: "system:user:list", Handler: us.List},
		{Method: POST, Path: "/system/users", OperationID: "createUser", Perm: "system:user:create", Handler: us.Create},
		{Method: GET, Path: "/system/users/:id", OperationID: "getUser", Perm: "system:user:query", Handler: us.Get},
		{Method: PUT, Path: "/system/users/:id", OperationID: "updateUser", Perm: "system:user:update", Handler: us.Update},
		{Method: DELETE, Path: "/system/users/:id", OperationID: "deleteUser", Perm: "system:user:delete", Handler: us.Delete},
		{Method: PUT, Path: "/system/users/:id/password", OperationID: "resetUserPassword", Perm: "system:user:resetPwd", Handler: us.ResetPassword},
		{Method: PUT, Path: "/system/users/:id/status", OperationID: "updateUserStatus", Perm: "system:user:update", Handler: us.UpdateStatus},

		// roles
		{Method: GET, Path: "/system/roles", OperationID: "listRoles", Perm: "system:role:list", Handler: ro.List},
		{Method: POST, Path: "/system/roles", OperationID: "createRole", Perm: "system:role:create", Handler: ro.Create},
		{Method: GET, Path: "/system/roles/options", OperationID: "listRoleOptions", Handler: ro.Options},
		{Method: GET, Path: "/system/roles/:id", OperationID: "getRole", Perm: "system:role:query", Handler: ro.Get},
		{Method: PUT, Path: "/system/roles/:id", OperationID: "updateRole", Perm: "system:role:update", Handler: ro.Update},
		{Method: DELETE, Path: "/system/roles/:id", OperationID: "deleteRole", Perm: "system:role:delete", Handler: ro.Delete},
		{Method: GET, Path: "/system/roles/:id/permissions", OperationID: "getRolePermissions", Perm: "system:role:query", Handler: ro.GetPermissions},
		{Method: PUT, Path: "/system/roles/:id/permissions", OperationID: "updateRolePermissions", Perm: "system:role:assign", Handler: ro.UpdatePermissions},
		{Method: GET, Path: "/system/roles/:id/data-scope", OperationID: "getRoleDataScope", Perm: "system:role:query", Handler: ro.GetDataScope},
		{Method: PUT, Path: "/system/roles/:id/data-scope", OperationID: "updateRoleDataScope", Perm: "system:role:assign", Handler: ro.UpdateDataScope},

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

		// dicts
		{Method: GET, Path: "/system/dict-types", OperationID: "listDictTypes", Perm: "system:dict:list", Handler: di.ListTypes},
		{Method: POST, Path: "/system/dict-types", OperationID: "createDictType", Perm: "system:dict:create", Handler: di.CreateType},
		{Method: PUT, Path: "/system/dict-types/:id", OperationID: "updateDictType", Perm: "system:dict:update", Handler: di.UpdateType},
		{Method: DELETE, Path: "/system/dict-types/:id", OperationID: "deleteDictType", Perm: "system:dict:delete", Handler: di.DeleteType},
		{Method: GET, Path: "/system/dict-data", OperationID: "listDictData", Perm: "system:dict:list", Handler: di.ListData},
		{Method: POST, Path: "/system/dict-data", OperationID: "createDictData", Perm: "system:dict:create", Handler: di.CreateData},
		{Method: PUT, Path: "/system/dict-data/:id", OperationID: "updateDictData", Perm: "system:dict:update", Handler: di.UpdateData},
		{Method: DELETE, Path: "/system/dict-data/:id", OperationID: "deleteDictData", Perm: "system:dict:delete", Handler: di.DeleteData},
		{Method: GET, Path: "/system/dicts/:typeCode", OperationID: "getDictOptions", Handler: di.Options},

		// monitor
		{Method: GET, Path: "/monitor/online-sessions", OperationID: "listOnlineSessions", Perm: "monitor:online:list", Handler: mo.ListSessions},
		{Method: DELETE, Path: "/monitor/online-sessions/:id", OperationID: "kickSession", Perm: "monitor:online:kick", Handler: mo.Kick},
		{Method: GET, Path: "/monitor/login-logs", OperationID: "listLoginLogs", Perm: "monitor:loginLog:list", Handler: mo.ListLoginLogs},
		{Method: GET, Path: "/monitor/operation-logs", OperationID: "listOperationLogs", Perm: "monitor:operLog:list", Handler: mo.ListOperationLogs},

		// tenant (platform)
		{Method: GET, Path: "/tenant/tenants", OperationID: "listTenants", Perm: "tenant:tenant:list", Feature: "tenant", Handler: te.List},
		{Method: POST, Path: "/tenant/tenants", OperationID: "createTenant", Perm: "tenant:tenant:create", Feature: "tenant", Handler: te.Create},
		{Method: GET, Path: "/tenant/tenants/:id", OperationID: "getTenant", Perm: "tenant:tenant:query", Feature: "tenant", Handler: te.Get},
		{Method: PUT, Path: "/tenant/tenants/:id", OperationID: "updateTenant", Perm: "tenant:tenant:update", Feature: "tenant", Handler: te.Update},
		{Method: DELETE, Path: "/tenant/tenants/:id", OperationID: "deleteTenant", Perm: "tenant:tenant:delete", Feature: "tenant", Handler: te.Delete},
		{Method: GET, Path: "/tenant/packages", OperationID: "listTenantPackages", Perm: "tenant:package:list", Feature: "tenant", Handler: te.ListPackages},
		{Method: POST, Path: "/tenant/packages", OperationID: "createTenantPackage", Perm: "tenant:package:create", Feature: "tenant", Handler: te.CreatePackage},
		{Method: GET, Path: "/tenant/packages/options", OperationID: "listTenantPackageOptions", Perm: "tenant:tenant:list", Feature: "tenant", Handler: te.PackageOptions},
		{Method: GET, Path: "/tenant/packages/:id", OperationID: "getTenantPackage", Perm: "tenant:package:query", Feature: "tenant", Handler: te.GetPackage},
		{Method: PUT, Path: "/tenant/packages/:id", OperationID: "updateTenantPackage", Perm: "tenant:package:update", Feature: "tenant", Handler: te.UpdatePackage},
		{Method: DELETE, Path: "/tenant/packages/:id", OperationID: "deleteTenantPackage", Perm: "tenant:package:delete", Feature: "tenant", Handler: te.DeletePackage},
	}
}

// New 构建 gin 引擎并注册全部路由。
//
// 受保护接口的中间件顺序：Feature -> Auth -> Audit -> TenantGuard -> Permission -> Handler
func New(a *app.App) *gin.Engine {
	if a.Cfg.IsProd() {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	r.Use(middleware.RequestID(), middleware.Recovery(), middleware.Logger(), middleware.CORS(a.Cfg.Server.CORSOrigins))
	r.NoRoute(func(c *gin.Context) { middlewareNotFound(c) })

	api := r.Group(BasePath)
	for _, rt := range Routes(a) {
		var chain []gin.HandlerFunc
		if rt.Feature != "" {
			chain = append(chain, middleware.Feature(a, rt.Feature))
		}
		if !rt.Public {
			chain = append(chain, middleware.Auth(a))
			if rt.Method != http.MethodGet && !rt.NoAudit {
				chain = append(chain, middleware.Audit(middleware.AuditMeta{OperationID: rt.OperationID, Permission: rt.Perm}))
			}
			chain = append(chain, middleware.TenantGuard(a), middleware.Permission(a, rt.Perm))
		}
		chain = append(chain, rt.Handler)
		api.Handle(rt.Method, rt.Path, chain...)
	}
	return r
}
