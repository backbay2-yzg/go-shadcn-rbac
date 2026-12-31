# 5.4 Go 后端开发实战手册

> **一句话看懂**：Go 后端所有 18 个模块高度统一——按 `dto.go + service.go + handler.go` 写业务，查库用 `db.From(ctx)`，绑参回包用 `httpx.*`，报错用 `errs.*`，模糊查用 `query.Like`，数据权限挂 `perm.DataScope`。记住本篇的**速查表 + 5 条避坑红线**，写出的 Go 代码直接达到生产级水准！

- **对应后端规则文件**：`backends/go/AGENTS.md`
- **最佳参考范式**：`backends/go/internal/module/role/`

---

## 1. 标准三件套模块极简示范

### ① `handler.go`：极简绑定与统一信封（每个接口仅 3–5 行）

```go
func (h *Handler) List(c *gin.Context) {
	q, ok := httpx.PageQuery[ListQuery](c)
	if !ok {
		return
	}
	items, total, err := h.svc.List(c.Request.Context(), q)
	httpx.Page(c, q.PageQuery, items, total, err)
}

func (h *Handler) Create(c *gin.Context) {
	req, ok := httpx.JSON[CreateReq](c)
	if !ok {
		return
	}
	id, err := h.svc.Create(c.Request.Context(), req)
	httpx.Created(c, id, err)
}
```

### ② `service.go`：上下文取库、DataScope、跨库模糊查询与零值更新

```go
func (s *Service) List(ctx context.Context, q ListQuery) ([]Item, int64, error) {
	tx := db.From(ctx).Model(&model.Ticket{}).
		Scopes(perm.DataScope(ctx, "biz_ticket.dept_id", "biz_ticket.created_by")).
		Scopes(query.Like(q.Keyword, "code", "title")).
		Scopes(query.Eq("status", q.Status))

	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []model.Ticket
	if err := tx.Order("id DESC").Scopes(query.Paginate(q.PageQuery)).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	items := make([]Item, 0, len(rows)) // 必须初始化为非 nil 切片，防止 JSON 输出 null！
	for _, r := range rows {
		items = append(items, toItem(r))
	}
	return items, total, nil
}
```

---

## 2. 后端四大工具包速查表

| 工具包 | 常用方法 / 标签 | 作用 |
| :--- | :--- | :--- |
| **`httpx`** | `PageQuery[Q]`、`Query[Q]`、`JSON[R]`、`ID(c)` / `Page`、`Data`、`Created`、`Done`、`CSV` | 参数绑定（自动触发双语校验 `40000`）与标准信封输出 |
| **`query`** | `PageQuery`、`Paginate`、`Like(kw, cols...)`、`Eq(col, ptr)` | 自动分页 + PG/MySQL 等价模糊搜索（转义 `%`/`_`） |
| **`validate`** | `code`、`lowercode`、`slug`、`phone`（国际 E.164）、`locale`（`zh-CN`/`en-US`） | 写在 `binding:"..."` 标签中，自动按 `Accept-Language` 输出中英报错 |
| **`errs`** | `errs.Validation(...)` (`40000`)、`errs.Biz(...)` (`40001`)、`errs.NotFound(...)` (`40400`)、`errs.Conflict(...)` (`40900`) | 统一业务错误构造（内部未知错误不会把原始堆栈暴露给前端） |

---

## 3. 权限缓存失效与会话吊销精确调用表

凡是修改了**权限、角色、部门层级、租户、套餐、用户状态/密码**的业务方法，事务提交后**必须**调用对应的失效方法，否则线上就会出现“明明改了权限却半小时不生效”的诡异 Bug：

| 业务变动场景 | 必须调用的精确方法 |
| :--- | :--- |
| 改本租户角色/角色权限/数据范围、改用户角色/状态/MFA、**改部门层级（影响 `ancestors`）** | `s.app.Perm.BumpCurrent(ctx)` |
| 平台改某租户绑定的套餐 | `s.app.Perm.BumpTenant(ctx, tenantID)` |
| 平台改套餐权限或停用套餐 | `s.app.Perm.BumpPackage(ctx, packageID)` |
| 平台增删改全局菜单/按钮 `sys_permission` | `s.app.Perm.BumpAll(ctx)` |
| 平台改全局参数 / 租户改覆盖参数 | `s.app.Configs.BumpGlobal(ctx)` / `s.app.Configs.BumpTenant(ctx, tid)` |
| 平台增删改 `sys_tenant` | `s.app.Tenants.Invalidate(ctx, tenantID)` |
| 停用/删除用户或重置密码（踢全端） | `s.app.Session.RevokeUser(ctx, userID, 0)` |
| 本人修改密码（保留当前端，踢其余端） | `s.app.Session.RevokeUser(ctx, userID, currentSessionID)` |
| 停用/删除/到期租户（踢整租户并推 SSE） | `s.app.Session.RevokeTenant(ctx, tenantID, s.app.SSE)` |

---

## 4. Go 后端 5 条高频避坑红线

1. **严禁裸用 `db.Table("...")`**：`tenant_plugin` 需要模型的 `Schema` 才能自动注入 `tenant_id`，裸用 `.Table()` 会直接触发 Fail-Closed 报 `db.ErrTenantMissing`！始终使用 `.Model(&model.X{})`。
2. **`NewHandler(a)` / `NewService(a)` 严禁解引用 `a`**：`TestRoutesMatchContract` 会传入 `a = nil` 扫描路由，构造函数里只存指针不取值！
3. **更新零值必用 `map[string]any`**：GORM 对结构体 `Updates(model.X{Status: 0, Visible: false})` 会跳过零值，修改开关/状态/清空文本务必用 `Updates(map[string]any{...})`。
4. **`perm.DataScope` 必须同时挂在 `List` 和单条 `load(ctx, id)`，且列名带表名前缀**：如 `"biz_ticket.dept_id"`, `"biz_ticket.created_by"`，防止连表时列名歧义或单条越权泄漏。
5. **公开接口或异步 goroutine 查租户表前必注租户**：显式调用 `ctxkit.WithTenant(ctx, tid)`，或在确认安全的平台跨租户逻辑中显式加 `ctxkit.SkipTenant(ctx)` 并写明注释。

---

## 延伸阅读与权威参考

- **Go 编程规范官方圣经**：[Effective Go（Go 官方指南）](https://go.dev/doc/effective_go)
- **GORM Scopes 可复用查询封装**：[GORM — Scopes 文档（中文）](https://gorm.io/zh_CN/docs/scopes.html)

现在你不仅会自己手写全栈代码，还能让 AI 助手严格按照本仓库规范帮你高质量干活！下一篇揭秘本仓库内置的 AI 工程体系：[5.5 用 AI Skills 协作开发与派生新项目](/development/05-ai-workflow)。
