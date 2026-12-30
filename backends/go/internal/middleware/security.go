package middleware

import (
	"fmt"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"rbac/server/internal/app"
	"rbac/server/internal/pkg/ctxkit"
	"rbac/server/internal/pkg/errs"
	"rbac/server/internal/pkg/resp"
)

type parsedIPList struct {
	raw  string
	ips  []netip.Addr
	nets []netip.Prefix
}

func normalizeClientAddr(raw string) (netip.Addr, bool) {
	addr, err := netip.ParseAddr(strings.TrimSpace(raw))
	if err != nil {
		return netip.Addr{}, false
	}
	return addr.WithZone("").Unmap(), true
}

func (p *parsedIPList) matches(addr netip.Addr) bool {
	for _, n := range p.nets {
		if n.Contains(addr) {
			return true
		}
	}
	for _, target := range p.ips {
		if target == addr {
			return true
		}
	}
	return false
}

var (
	ipListMu     sync.RWMutex
	ipListCached *parsedIPList
)

func getParsedIPList(rawList string) *parsedIPList {
	ipListMu.RLock()
	cached := ipListCached
	ipListMu.RUnlock()
	if cached != nil && cached.raw == rawList {
		return cached
	}
	parsed := parseIPList(rawList)
	ipListMu.Lock()
	ipListCached = parsed
	ipListMu.Unlock()
	return parsed
}

func parseIPList(rawList string) *parsedIPList {
	out := &parsedIPList{raw: rawList}
	fields := strings.FieldsFunc(rawList, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == '\r' || r == ' ' || r == '\t'
	})
	for _, item := range fields {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if strings.Contains(item, "/") {
			if p, err := netip.ParsePrefix(item); err == nil {
				a := p.Addr().WithZone("")
				if a.Is4In6() && p.Bits() >= 96 {
					p = netip.PrefixFrom(a.Unmap(), p.Bits()-96)
				}
				out.nets = append(out.nets, p.Masked())
			}
			continue
		}
		if addr, ok := normalizeClientAddr(item); ok {
			out.ips = append(out.ips, addr)
		}
	}
	return out
}

func rateLimitKeySubject(rawIP string) string {
	addr, ok := normalizeClientAddr(rawIP)
	if !ok {
		return strings.TrimSpace(rawIP)
	}
	if addr.Is6() {
		if p, err := addr.Prefix(64); err == nil {
			return p.String()
		}
	}
	return addr.String()
}

// IPBlacklist 校验客户端 IP 是否命中全局黑名单（参数 security.ip.blacklist，支持精确 IP 与 CIDR，缓存解析结果）。
func IPBlacklist(a *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		if a == nil || a.Configs == nil || a.Tenants == nil {
			c.Next()
			return
		}
		gctx := ctxkit.WithTenant(c.Request.Context(), a.Tenants.DefaultID())
		raw := a.Configs.String(gctx, "security.ip.blacklist", "")
		if raw != "" && MatchIPList(c.ClientIP(), raw) {
			resp.Fail(c, errs.ErrForbidden.WithMsg("IP 地址已被限制访问"))
			return
		}
		c.Next()
	}
}

// RateLimit 全局按 IP 每分钟限流（参数 security.ratelimit.rpm，0 表示不限；IPv6 按 /64 归并，使用 Cache 共享计数）。
func RateLimit(a *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		if a == nil || a.Configs == nil || a.Cache == nil || a.Tenants == nil {
			c.Next()
			return
		}
		gctx := ctxkit.WithTenant(c.Request.Context(), a.Tenants.DefaultID())
		rpm := a.Configs.Int(gctx, "security.ratelimit.rpm", 0)
		if rpm <= 0 {
			c.Next()
			return
		}
		bucket := time.Now().UTC().Format("200601021504")
		key := fmt.Sprintf("rl:ip:%s:%s", rateLimitKeySubject(c.ClientIP()), bucket)
		n, err := a.Cache.Incr(c.Request.Context(), key, 70*time.Second)
		if err == nil && int(n) > rpm {
			c.Header("Retry-After", "60")
			resp.Fail(c, errs.ErrTooManyRequests)
			return
		}
		c.Next()
	}
}

// MatchIPList 判断 ip 是否命中逗号/分号/空白分隔的 IP 或 CIDR 列表（自动剥离 Zone ID 并解包 IPv4-mapped IPv6）。
func MatchIPList(clientIP, rawList string) bool {
	if strings.TrimSpace(rawList) == "" {
		return false
	}
	addr, ok := normalizeClientAddr(clientIP)
	if !ok {
		return false
	}
	return getParsedIPList(rawList).matches(addr)
}
