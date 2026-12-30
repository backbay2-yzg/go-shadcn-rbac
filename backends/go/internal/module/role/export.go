package role

import (
	"context"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"rbac/server/internal/infra/db"
	"rbac/server/internal/model"
	"rbac/server/internal/pkg/csvx"
	"rbac/server/internal/pkg/ctxkit"
	"rbac/server/internal/pkg/httpx"
	"rbac/server/internal/pkg/i18n"
	"rbac/server/internal/pkg/query"
)

func (s *Service) Export(ctx context.Context, q *ListQuery) ([]byte, error) {
	var roles []model.Role
	if err := db.From(ctx).Model(&model.Role{}).
		Scopes(query.Like(q.Keyword, "code", "name"), query.Eq("status", q.Status)).
		Order("sort, id").Limit(10000).Find(&roles).Error; err != nil {
		return nil, err
	}
	en := i18n.Normalize(ctxkit.Locale(ctx)) == i18n.LocaleEnUS
	headers := []string{"ID", "角色编码", "角色名称", "数据范围", "排序", "状态", "备注", "创建时间 (UTC)"}
	if en {
		headers = []string{"ID", "Code", "Name", "Data Scope", "Sort", "Status", "Remark", "Created At (UTC)"}
	}
	rows := make([][]string, len(roles))
	for i, r := range roles {
		st := "启用"
		if r.Status != model.StatusEnabled {
			st = "停用"
		}
		if en {
			if r.Status == model.StatusEnabled {
				st = "Enabled"
			} else {
				st = "Disabled"
			}
		}
		rows[i] = []string{
			r.ID.String(), r.Code, r.Name, r.DataScope,
			strconv.Itoa(r.Sort), st, r.Remark, r.CreatedAt.UTC().Format(time.RFC3339),
		}
	}
	return csvx.Encode(headers, rows)
}

func (h *Handler) Export(c *gin.Context) {
	q, ok := httpx.Query[ListQuery](c)
	if !ok {
		return
	}
	data, err := h.svc.Export(c.Request.Context(), q)
	httpx.CSV(c, "roles.csv", data, err)
}
