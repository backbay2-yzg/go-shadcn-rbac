package devtools

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/gin-gonic/gin"
	"gopkg.in/yaml.v3"

	"rbac/server/internal/app"
	"rbac/server/internal/pkg/ctxkit"
	"rbac/server/internal/pkg/errs"
	"rbac/server/internal/pkg/httpx"
)

type TagDTO struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type EndpointDTO struct {
	Method      string `json:"method"`
	Path        string `json:"path"`
	Tag         string `json:"tag"`
	OperationID string `json:"operationId"`
	Summary     string `json:"summary"`
	Permission  string `json:"permission"`
	Feature     string `json:"feature"`
	Public      bool   `json:"public"`
}

type DocumentDTO struct {
	Title     string        `json:"title"`
	Version   string        `json:"version"`
	ServerURL string        `json:"serverUrl"`
	Tags      []TagDTO      `json:"tags"`
	Endpoints []EndpointDTO `json:"endpoints"`
	RawYAML   string        `json:"rawYaml"`
}

type Service struct{ app *app.App }

func NewService(a *app.App) *Service { return &Service{app: a} }

func (s *Service) OpenAPIDocument(ctx context.Context) (*DocumentDTO, error) {
	if !s.app.Tenants.IsPlatform(ctxkit.MustTenantID(ctx)) {
		return nil, errs.ErrForbidden
	}
	specPath := locateOpenAPI(s.app.Cfg.Database.MigrationsDir)
	raw, err := os.ReadFile(specPath)
	if err != nil {
		return nil, errs.NotFound("接口文档")
	}
	var parsed struct {
		Info struct {
			Title   string `yaml:"title"`
			Version string `yaml:"version"`
		} `yaml:"info"`
		Servers []struct {
			URL string `yaml:"url"`
		} `yaml:"servers"`
		Tags []struct {
			Name        string `yaml:"name"`
			Description string `yaml:"description"`
		} `yaml:"tags"`
		Paths map[string]map[string]yaml.Node `yaml:"paths"`
	}
	if err := yaml.Unmarshal(raw, &parsed); err != nil {
		return nil, err
	}
	doc := &DocumentDTO{
		Title:     parsed.Info.Title,
		Version:   parsed.Info.Version,
		ServerURL: "/api/v1",
		Tags:      make([]TagDTO, 0, len(parsed.Tags)),
		Endpoints: make([]EndpointDTO, 0),
		RawYAML:   string(raw),
	}
	if len(parsed.Servers) > 0 && parsed.Servers[0].URL != "" {
		doc.ServerURL = parsed.Servers[0].URL
	}
	for _, t := range parsed.Tags {
		doc.Tags = append(doc.Tags, TagDTO{Name: t.Name, Description: t.Description})
	}
	for path, methods := range parsed.Paths {
		for method, node := range methods {
			m := strings.ToUpper(method)
			if m != "GET" && m != "POST" && m != "PUT" && m != "DELETE" && m != "PATCH" {
				continue
			}
			var op struct {
				Tags        []string          `yaml:"tags"`
				OperationID string            `yaml:"operationId"`
				Summary     string            `yaml:"summary"`
				Permission  *string           `yaml:"x-permission"`
				Feature     string            `yaml:"x-feature"`
				Security    *[]map[string]any `yaml:"security"`
			}
			if node.Decode(&op) != nil {
				continue
			}
			tag := ""
			if len(op.Tags) > 0 {
				tag = op.Tags[0]
			}
			perm := ""
			if op.Permission != nil {
				perm = *op.Permission
			}
			doc.Endpoints = append(doc.Endpoints, EndpointDTO{
				Method:      m,
				Path:        path,
				Tag:         tag,
				OperationID: op.OperationID,
				Summary:     op.Summary,
				Permission:  perm,
				Feature:     op.Feature,
				Public:      op.Security != nil && len(*op.Security) == 0,
			})
		}
	}
	sort.Slice(doc.Endpoints, func(i, j int) bool {
		if doc.Endpoints[i].Tag != doc.Endpoints[j].Tag {
			return doc.Endpoints[i].Tag < doc.Endpoints[j].Tag
		}
		if doc.Endpoints[i].Path != doc.Endpoints[j].Path {
			return doc.Endpoints[i].Path < doc.Endpoints[j].Path
		}
		return doc.Endpoints[i].Method < doc.Endpoints[j].Method
	})
	return doc, nil
}

func locateOpenAPI(migrationsDir string) string {
	candidates := []string{
		filepath.Join(migrationsDir, "..", "..", "contracts", "openapi.yaml"),
		filepath.Join("..", "..", "contracts", "openapi.yaml"),
		filepath.Join("contracts", "openapi.yaml"),
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return candidates[0]
}

type Handler struct{ svc *Service }

func NewHandler(a *app.App) *Handler { return &Handler{svc: NewService(a)} }

func (h *Handler) OpenAPIDocument(c *gin.Context) {
	doc, err := h.svc.OpenAPIDocument(c.Request.Context())
	httpx.Data(c, doc, err)
}
