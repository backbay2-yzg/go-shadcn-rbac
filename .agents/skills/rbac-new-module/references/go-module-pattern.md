# Go Backend Module Pattern & Idioms (`backends/go`)

Canonical reference modeled directly on `backends/go/internal/module/role/{dto,service,handler}.go` (with `perm.DataScope` from `internal/module/user/service.go`). Compact modules with small surface area (like `dept`, `dict`, `monitor`, `permission`) may combine these into a single `<x>.go` file; standard CRUD modules use `dto.go` + `service.go` + `handler.go`.

---

## 1. GORM Model (`backends/go/internal/model/models.go` or `<entity>.go`)

```go
package model

import "rbac/server/internal/pkg/types"

// Order 示例租户业务表（biz_order）。
// 全局表（仅平台或全局配置，如 sys_config / sys_job）去掉 TenantScoped 即可。
type Order struct {
	Base               // ID (types.ID, BeforeCreate 自动雪花 ID), CreatedAt, UpdatedAt
	SoftDelete         // DeletedAt (soft_delete.DeletedAt, 毫秒时间戳, default 0)
	TenantScoped       // TenantID (types.ID, 触发 tenant_plugin.go 自动过滤与创建填充)
	DeptID    types.ID // 若启用数据权限（DataScope），保存归属部门
	Code      string
	Title     string
	Amount    int64
	Sort      int
	Status    int16 // model.StatusEnabled (1) / model.StatusDisabled (2)
	Remark    string
	CreatedBy types.ID // 若启用数据权限 self 范围，保存创建人 ctxkit.UserID(ctx)
}

func (Order) TableName() string { return "biz_order" }
```

### Model Rules
- **Snowflake String IDs**: `types.ID` (`int64` under the hood) marshals/unmarshals as a JSON string automatically. Never use raw `int64` or `uint` for entity IDs in models or DTOs.
- **Built-in Constants (`internal/model/base.go`)**:
  - Status: `model.StatusEnabled` (`1`), `model.StatusDisabled` (`2`)
  - DataScope: `model.DataScopeAll`, `DataScopeDeptAndChild`, `DataScopeDept`, `DataScopeSelf`, `DataScopeCustom`
  - Reserved roles: `model.RoleSuperAdmin` (`"super_admin"`), `model.RoleTenantAdmin` (`"tenant_admin"`)
  - Permission types: `model.PermDir`, `PermMenu`, `PermButton`, `PermLink`

---

## 2. DTOs & Custom Validator Tags (`backends/go/internal/module/order/dto.go`)

```go
package order

import (
	"time"

	"rbac/server/internal/pkg/query"
	"rbac/server/internal/pkg/types"
)

type ListQuery struct {
	query.PageQuery        // Page, PageSize + Normalize() (默认 1/20，最大 200)
	Keyword string   `form:"keyword"`
	Status  int16    `form:"status" binding:"omitempty,oneof=1 2"`
	DeptID  types.ID `form:"deptId"`
}

type SaveRequest struct {
	DeptID types.ID `json:"deptId"`
	Code   string   `json:"code" binding:"required,min=2,max=64,code"`
	Title  string   `json:"title" binding:"required,max=128"`
	Amount int64    `json:"amount" binding:"gte=0"`
	Sort   int      `json:"sort"`
	Status int16    `json:"status" binding:"required,oneof=1 2"`
	Remark string   `json:"remark" binding:"max=255"`
}

type OrderDTO struct {
	ID        types.ID  `json:"id"`
	DeptID    types.ID  `json:"deptId"`
	Code      string    `json:"code"`
	Title     string    `json:"title"`
	Amount    int64     `json:"amount"`
	Sort      int       `json:"sort"`
	Status    int16     `json:"status"`
	Remark    string    `json:"remark"`
	CreatedAt time.Time `json:"createdAt"`
}

type OptionDTO struct {
	ID    types.ID `json:"id"`
	Code  string   `json:"code"`
	Title string   `json:"title"`
}
```

### Custom Validator Tags (`internal/pkg/validate/validate.go`)
`validate.Setup()` maps `40000` `FieldError.Field` directly to camelCase `json` / `form` / `uri` tag names (consumed by frontend `handleServerError(e, form)`):
- `code`: Letter start, letters + digits + underscore (`^[a-zA-Z][a-zA-Z0-9_]*$`) — standard for role/business codes.
- `lowercode`: Lowercase letter start, lowercase letters + digits + underscore (`^[a-z][a-z0-9_]*$`) — standard for dict type codes.
- `slug`: Lowercase letter start, lowercase letters + digits + hyphen (`^[a-z][a-z0-9-]*$`) — standard for tenant codes / subdomains.
- `phone`: Loose international phone format (supports E.164, never hardcodes mainland China prefixes); also exported as `validate.IsValidPhone(s)` for service-layer validation (e.g., when DTO tags must stay permissive for masked-echo checks).
- `locale`: Empty or supported locale (`zh-CN` / `en-US`).

---

## 3. Service Layer (`backends/go/internal/module/order/service.go`)

```go
package order

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"rbac/server/internal/app"
	"rbac/server/internal/infra/db"
	"rbac/server/internal/model"
	"rbac/server/internal/pkg/ctxkit"
	"rbac/server/internal/pkg/errs"
	"rbac/server/internal/pkg/query"
	"rbac/server/internal/pkg/types"
	"rbac/server/internal/service/perm"
)

type Service struct{ app *app.App }

// NewService 构造函数严禁解引用 a（如 a.Cfg / a.Cache / a.Perm），
// 因为 TestRoutesMatchContract 会以 Routes(nil) 调用！
func NewService(a *app.App) *Service { return &Service{app: a} }

func toDTO(m *model.Order) OrderDTO {
	return OrderDTO{
		ID: m.ID, DeptID: m.DeptID, Code: m.Code, Title: m.Title,
		Amount: m.Amount, Sort: m.Sort, Status: m.Status, Remark: m.Remark,
		CreatedAt: m.CreatedAt,
	}
}

// scoped 统一挂载 Model(&model.Order{})（触发租户自动过滤）与表名限定的数据权限。
// 若模块不需要按部门/本人做数据权限控制，可省略 perm.DataScope(...)。
func scoped(ctx context.Context) *gorm.DB {
	return db.From(ctx).Model(&model.Order{}).
		Scopes(perm.DataScope(ctx, "biz_order.dept_id", "biz_order.created_by"))
}

func (s *Service) List(ctx context.Context, q *ListQuery) ([]OrderDTO, int64, error) {
	tx := scoped(ctx).
		Scopes(
			query.Like(q.Keyword, "biz_order.code", "biz_order.title"),
			query.Eq("biz_order.status", q.Status),
			query.Eq("biz_order.dept_id", q.DeptID),
		)
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.Order
	if err := tx.Order("biz_order.sort, biz_order.id DESC").
		Scopes(query.Paginate(q.PageQuery)).
		Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	out := make([]OrderDTO, len(rows)) // 非 nil 切片，保证 JSON 序列化为 [] 而非 null
	for i := range rows {
		out[i] = toDTO(&rows[i])
	}
	return out, total, nil
}

func (s *Service) Options(ctx context.Context) ([]OptionDTO, error) {
	var rows []model.Order
	if err := scoped(ctx).
		Where("biz_order.status = ?", model.StatusEnabled).
		Order("biz_order.sort, biz_order.id").
		Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]OptionDTO, len(rows))
	for i, r := range rows {
		out[i] = OptionDTO{ID: r.ID, Code: r.Code, Title: r.Title}
	}
	return out, nil
}

func (s *Service) Get(ctx context.Context, id types.ID) (*OrderDTO, error) {
	m, err := s.load(ctx, id)
	if err != nil {
		return nil, err
	}
	d := toDTO(m)
	return &d, nil
}

func (s *Service) Create(ctx context.Context, req *SaveRequest) (types.ID, error) {
	if err := s.checkCodeUnique(ctx, req.Code, 0); err != nil {
		return 0, err
	}
	if err := s.checkDept(ctx, req.DeptID); err != nil {
		return 0, err
	}
	m := &model.Order{
		DeptID:    req.DeptID,
		Code:      req.Code,
		Title:     req.Title,
		Amount:    req.Amount,
		Sort:      req.Sort,
		Status:    req.Status,
		Remark:    req.Remark,
		CreatedBy: ctxkit.UserID(ctx), // 必须写入，否则 self 数据权限不可见
	}
	if err := db.From(ctx).Create(m).Error; err != nil {
		return 0, err
	}
	return m.ID, nil
}

func (s *Service) Update(ctx context.Context, id types.ID, req *SaveRequest) error {
	if _, err := s.load(ctx, id); err != nil {
		return err
	}
	if err := s.checkCodeUnique(ctx, req.Code, id); err != nil {
		return err
	}
	if err := s.checkDept(ctx, req.DeptID); err != nil {
		return err
	}
	// 必须使用 map[string]any 更新，避免 GORM struct Updates 忽略 0 / "" / false 零值！
	return db.From(ctx).Model(&model.Order{}).Where("id = ?", id).Updates(map[string]any{
		"dept_id": req.DeptID,
		"code":    req.Code,
		"title":   req.Title,
		"amount":  req.Amount,
		"sort":    req.Sort,
		"status":  req.Status,
		"remark":  req.Remark,
	}).Error
}

func (s *Service) Delete(ctx context.Context, id types.ID) error {
	if _, err := s.load(ctx, id); err != nil {
		return err
	}
	// 若有子表关联需先检查或使用 db.Tx(ctx, func(tx *gorm.DB) error { ... }) 级联清理
	return db.From(ctx).Delete(&model.Order{}, id).Error
}

// load 在当前租户 + 数据权限范围内加载单条记录；越权或不存在统一返回 40400。
func (s *Service) load(ctx context.Context, id types.ID) (*model.Order, error) {
	var m model.Order
	if err := scoped(ctx).Where("biz_order.id = ?", id).First(&m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errs.NotFound("订单")
		}
		return nil, err
	}
	return &m, nil
}

// checkCodeUnique 租户内唯一性校验（不能用 scoped(ctx)，否则数据范围外的同编码记录会漏检导致数据库唯一索引报错 50000）。
func (s *Service) checkCodeUnique(ctx context.Context, code string, exceptID types.ID) error {
	var n int64
	tx := db.From(ctx).Model(&model.Order{}).Where("code = ?", code)
	if exceptID != 0 {
		tx = tx.Where("id <> ?", exceptID)
	}
	if err := tx.Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return errs.Conflict("订单编码 %s 已存在", code)
	}
	return nil
}

func (s *Service) checkDept(ctx context.Context, deptID types.ID) error {
	if deptID == 0 {
		return nil
	}
	var n int64
	if err := db.From(ctx).Model(&model.Dept{}).Where("id = ?", deptID).Count(&n).Error; err != nil {
		return err
	}
	if n == 0 {
		return errs.Validation(errs.FieldError{Field: "deptId", Message: "部门不存在"})
	}
	return nil
}
```

---

## 4. Handler Layer (`backends/go/internal/module/order/handler.go`)

Always use `internal/pkg/httpx` generic helpers (as in `module/role/handler.go`), **not** older manual `validate.Bind*` + `resp.*` boilerplate:

```go
package order

import (
	"github.com/gin-gonic/gin"

	"rbac/server/internal/app"
	"rbac/server/internal/pkg/httpx"
)

type Handler struct{ svc *Service }

// NewHandler 同样严禁在构造函数内解引用 a（Routes(nil) 安全）。
func NewHandler(a *app.App) *Handler { return &Handler{svc: NewService(a)} }

func (h *Handler) List(c *gin.Context) {
	q, ok := httpx.PageQuery[ListQuery](c)
	if !ok {
		return
	}
	items, total, err := h.svc.List(c.Request.Context(), q)
	httpx.Page(c, q.PageQuery, items, total, err)
}

func (h *Handler) Options(c *gin.Context) {
	out, err := h.svc.Options(c.Request.Context())
	httpx.Data(c, out, err)
}

func (h *Handler) Get(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	out, err := h.svc.Get(c.Request.Context(), id)
	httpx.Data(c, out, err)
}

func (h *Handler) Create(c *gin.Context) {
	req, ok := httpx.JSON[SaveRequest](c)
	if !ok {
		return
	}
	id, err := h.svc.Create(c.Request.Context(), req)
	httpx.Created(c, id, err) // data: { "id": "<snowflake-string>" }
}

func (h *Handler) Update(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	req, ok := httpx.JSON[SaveRequest](c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.Update(c.Request.Context(), id, req))
}

func (h *Handler) Delete(c *gin.Context) {
	id, ok := httpx.ID(c)
	if !ok {
		return
	}
	httpx.Done(c, h.svc.Delete(c.Request.Context(), id))
}
```

---

## 5. Router Registration & `TestRoutesMatchContract` (`backends/go/internal/router/router.go`)

```go
ord := order.NewHandler(a)

// inside Routes(a *app.App) []Route:
{Method: GET, Path: "/biz/orders", OperationID: "listOrders", Perm: "biz:order:list", Handler: ord.List},
{Method: GET, Path: "/biz/orders/options", OperationID: "listOrderOptions", Handler: ord.Options}, // Perm: "" -> x-permission: ""
{Method: GET, Path: "/biz/orders/:id", OperationID: "getOrder", Perm: "biz:order:query", Handler: ord.Get},
{Method: POST, Path: "/biz/orders", OperationID: "createOrder", Perm: "biz:order:create", Handler: ord.Create},
{Method: PUT, Path: "/biz/orders/:id", OperationID: "updateOrder", Perm: "biz:order:update", Handler: ord.Update},
{Method: DELETE, Path: "/biz/orders/:id", OperationID: "deleteOrder", Perm: "biz:order:delete", Handler: ord.Delete},
```

### All 6 Assertions Checked by `TestRoutesMatchContract` (`contract_test.go`)
1. `Method + Path`: Gin `:id` maps 1:1 to OpenAPI `{id}` (no missing or extra routes on either side).
2. `OperationID`: Matches `operationId` string exactly.
3. `Public`: `Route.Public == true` <-> OpenAPI `security: []`.
4. `Perm`: Every non-public OpenAPI operation **must** declare `x-permission` (`""` for login-only) matching `Route.Perm`.
5. `Feature`: `Route.Feature` matches OpenAPI `x-feature` (when disabled in config, middleware returns HTTP `404` / `40400` before `Auth`).
6. `NoAudit`: For non-`GET` routes, `Route.NoAudit == true` <-> OpenAPI `x-audit: false` (writes are audited by default via bounded `App.OperLogs` writer; protected chain runs `Feature -> Auth -> Audit -> TenantGuard -> Permission -> PasswordGuard -> MFAGuard -> Handler`, masking JSON keys containing `password`, `passwd`, `secret`, `token`, `apikey`, `api_key`, `privatekey`, `private_key`, `recoverycode`, `recovery_code`, `verifycode`, `verify_code`, `credential`, plus `code` on MFA/verification endpoints).

---

## 6. Critical Traps, Shared Helpers & Cache Invalidation Reference

### Top Go / GORM Traps
1. **`Routes(nil)` panic**: `contract_test.go` calls `Routes(nil)`. Never access `a.Cfg`, `a.Cache`, `a.Perm`, or `a.Tenants` inside `NewHandler` or `NewService`.
2. **`db.Table("...")` bypasses schema inspection and fails closed**: `tenant_plugin.go` inspects `tx.Statement.Schema.LookUpField("TenantID")`; any `Schema == nil && Table != ""` query without explicit `ctxkit.SkipTenant(ctx)` returns `db.ErrTenantMissing`. Always use `db.From(ctx).Model(&model.Order{})` or pass `&model.Order{}` / `[]model.Order`.
3. **Missing tenant in `ctx` (`db.ErrTenantMissing`)**: Querying a `TenantScoped` model in a background goroutine, CLI command, or `Public: true` endpoint without tenant context fails with `db.ErrTenantMissing`. Explicitly set `ctxkit.WithTenant(ctx, tenantID)` or (for platform cross-tenant operations only, with an inline reason comment) `ctxkit.SkipTenant(ctx)`.
4. **`perm.DataScope` column qualification & `self` fallback**:
   - Always pass table-qualified column names (`"biz_order.dept_id"`, `"biz_order.created_by"`). Note that `sys_user` is the sole exception using `"sys_user.id"` as `ownerColumn`.
   - Passing `""` for `ownerColumn` causes `self` DataScope to evaluate to `WHERE 1 = 0`.
   - Apply `scoped(ctx)` on `load(ctx, id)` (`Get`/`Update`/`Delete`) so out-of-scope IDs return `40400`, **but** use unscoped `db.From(ctx).Model(&model.Order{})` in `checkCodeUnique` so tenant-wide unique constraints are checked before DB insert.
5. **Zero-value updates**: Struct `Updates(&model.Order{Sort: 0, Remark: ""})` ignores zero values in GORM. Always pass `map[string]any` to `.Updates(...)`.
6. **Nil JSON slices**: Initialize slice fields in DTOs (e.g. `Tags: []string{}`) and list/option returns (`make([]T, len(rows))`) so JSON outputs `[]` rather than `null`.
7. **Shared cross-module helpers**: Reuse `csvx.Encode` + `httpx.CSV` for CSV exports, `perm.GuardTargetUsers` for target-user privilege guards, `configsvc.PasswordPolicy(ctx)` for password rules, `tenantsvc.CheckAndLockUserQuotaTx(ctx, tx, tid)` for transactional user quota enforcement (after bcrypt), and `session.RevokeTenant(ctx, tenantID, sseHub)` for tenant-wide session revocation.

### Cache & Session Invalidation Methods
Call these whenever mutating authorization, department hierarchy, tenant, or account state:

| Mutation Target | Required Call | Signature Note |
| :--- | :--- | :--- |
| Role / Role-Perm / Role DataScope / User-Role / User Status / MFA / **Dept** (`ancestors` affects `DataDeptIDs`) | `s.app.Perm.BumpCurrent(ctx)` | No return value |
| Changing a specific tenant's `package_id` | `s.app.Perm.BumpTenant(ctx, tenantID)` | No return value |
| Updating a tenant package's permissions or status | `s.app.Perm.BumpPackage(ctx, packageID)` | Returns `error` |
| Creating / updating / deleting `sys_permission` | `s.app.Perm.BumpAll(ctx)` | Returns `error` (O(1) `permver:global` bump) |
| Creating / updating / deleting `sys_tenant` | `s.app.Tenants.Invalidate(ctx, tenantID)` | No return value (also bumps `tenantver:code`) |
| Disabling / deleting user or resetting / changing password | `s.app.Session.RevokeUser(ctx, userID, exceptSessionID)` | Returns `error` (pass `0` for `exceptSessionID` to revoke all sessions) |
| Disabling / deleting / expiring a tenant | `s.app.Session.RevokeTenant(ctx, tenantID, sseHub)` | Returns `error` (batch revokes sessions & notifies SSE) |

---

## 7. Integration Testing (`backends/go/test/integration/`)

Add a test function (e.g., `TestOrderModule(t *testing.T)`) in `backends/go/test/integration/` using the helpers in `setup_test.go`:

```go
func TestOrderModule(t *testing.T) {
	srv := newServer(t, false)
	admin := newClient(t, srv)
	admin.login("", "admin", "admin123")

	// 1. Create & uniqueness conflict (40900) & validation error (40000)
	admin.fail("POST", "/biz/orders", map[string]any{}, 400, 40000)
	var created idResult
	admin.ok("POST", "/biz/orders", map[string]any{
		"deptId": "100", "code": "ORD_001", "title": "首批采购单", "amount": 1000, "status": 1,
	}, &created)
	admin.fail("POST", "/biz/orders", map[string]any{
		"deptId": "100", "code": "ORD_001", "title": "重复编码", "amount": 500, "status": 1,
	}, 409, 40900)

	// 2. List, Get, Update (including zero-value fields like remark="" / amount=0), Delete
	var p page
	admin.ok("GET", "/biz/orders?keyword=ORD_001", nil, &p)
	if p.Total != 1 {
		t.Fatalf("expected total=1, got %d", p.Total)
	}
	admin.ok("PUT", "/biz/orders/"+created.ID, map[string]any{
		"deptId": "100", "code": "ORD_001", "title": "已更新", "amount": 0, "status": 2, "remark": "",
	}, nil)
	admin.ok("DELETE", "/biz/orders/"+created.ID, nil, nil)
	admin.fail("GET", "/biz/orders/"+created.ID, nil, 404, 40400)
}
```

### Running Integration Tests (PowerShell vs Bash)
- **Windows PowerShell (`pwsh`)**:
  ```powershell
  cd backends/go
  $env:RBAC_TEST_EMBEDDED_PG="1"; go test -v -count=1 ./test/integration/; Remove-Item Env:RBAC_TEST_EMBEDDED_PG -ErrorAction SilentlyContinue
  ```
- **POSIX Bash / CI**:
  ```bash
  cd backends/go && RBAC_TEST_EMBEDDED_PG=1 go test -v -count=1 ./test/integration/
  ```
- **Mirror Fallback**: If first-time embedded Postgres download from Maven Central times out, set `RBAC_TEST_PG_REPO=https://maven.aliyun.com/repository/public`.
