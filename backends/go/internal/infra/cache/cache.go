package cache

import (
	"context"
	"errors"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

// KeyMeta 缓存键元数据（供缓存监控展示）。
type KeyMeta struct {
	Key        string `json:"key"`
	TTLSeconds int64  `json:"ttlSeconds"`
	ValueSize  int    `json:"valueSize"`
}

// Stats 缓存统计信息（Redis INFO 或内存缓存降级信息）。
type Stats struct {
	Driver     string            `json:"driver"` // redis | memory
	KeyCount   int64             `json:"keyCount"`
	MemoryUsed string            `json:"memoryUsed"`
	Version    string            `json:"version"`
	UptimeSec  int64             `json:"uptimeSec"`
	Connected  int64             `json:"connectedClients"`
	Extra      map[string]string `json:"extra"`
}

// Cache 最小缓存接口。值统一为字符串（结构化数据由调用方 JSON 序列化）。
type Cache interface {
	Get(ctx context.Context, key string) (string, bool, error)
	// GetDel 原子读取并删除键（用于一次性验证码/令牌消费，防止并发重放）。
	GetDel(ctx context.Context, key string) (string, bool, error)
	Set(ctx context.Context, key, val string, ttl time.Duration) error
	// SetNX 仅在键不存在时写入（用于分布式锁）。
	SetNX(ctx context.Context, key, val string, ttl time.Duration) (bool, error)
	Del(ctx context.Context, keys ...string) error
	// Incr 原子自增并在首次创建（或缺失过期时间）时设置 TTL。
	Incr(ctx context.Context, key string, ttl time.Duration) (int64, error)
	// Keys 按前缀列举缓存键（不含 rbac: 内部前缀，返回非 nil 切片）。
	Keys(ctx context.Context, prefix string, limit int) ([]KeyMeta, error)
	// Stats 返回缓存运行状态（供缓存监控使用）。
	Stats(ctx context.Context) Stats
	// Close 释放底层资源（关闭 Redis 连接或停止内存清理协程）。
	Close() error
}

// New 配置了 Redis 地址则使用 Redis，否则使用进程内缓存（仅适合单实例）。
func New(addr, password string, db int) (Cache, error) {
	if addr == "" {
		return NewMemory(), nil
	}
	cli := redis.NewClient(&redis.Options{Addr: addr, Password: password, DB: db})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := cli.Ping(ctx).Err(); err != nil {
		_ = cli.Close()
		return nil, err
	}
	return &redisCache{cli: cli, prefix: "rbac:"}, nil
}

// ---------------- Redis ----------------

var incrWithTTLScript = redis.NewScript(`
local n = redis.call("INCR", KEYS[1])
local ttl = tonumber(ARGV[1])
if ttl > 0 then
	if n == 1 or redis.call("PTTL", KEYS[1]) == -1 then
		redis.call("PEXPIRE", KEYS[1], ttl)
	end
end
return n
`)

type redisCache struct {
	cli    *redis.Client
	prefix string
}

func (r *redisCache) Get(ctx context.Context, key string) (string, bool, error) {
	v, err := r.cli.Get(ctx, r.prefix+key).Result()
	if errors.Is(err, redis.Nil) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return v, true, nil
}

func (r *redisCache) GetDel(ctx context.Context, key string) (string, bool, error) {
	v, err := r.cli.GetDel(ctx, r.prefix+key).Result()
	if errors.Is(err, redis.Nil) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return v, true, nil
}

func (r *redisCache) Set(ctx context.Context, key, val string, ttl time.Duration) error {
	return r.cli.Set(ctx, r.prefix+key, val, ttl).Err()
}

func (r *redisCache) SetNX(ctx context.Context, key, val string, ttl time.Duration) (bool, error) {
	return r.cli.SetNX(ctx, r.prefix+key, val, ttl).Result()
}

func (r *redisCache) Del(ctx context.Context, keys ...string) error {
	if len(keys) == 0 {
		return nil
	}
	full := make([]string, len(keys))
	for i, k := range keys {
		full[i] = r.prefix + k
	}
	return r.cli.Del(ctx, full...).Err()
}

func (r *redisCache) Incr(ctx context.Context, key string, ttl time.Duration) (int64, error) {
	var ms int64
	if ttl > 0 {
		ms = ttl.Milliseconds()
		if ms == 0 {
			ms = 1
		}
	}
	return incrWithTTLScript.Run(ctx, r.cli, []string{r.prefix + key}, ms).Int64()
}

func escapeRedisGlob(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\', '*', '?', '[', ']':
			b.WriteByte('\\')
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func (r *redisCache) Keys(ctx context.Context, prefix string, limit int) ([]KeyMeta, error) {
	if limit <= 0 {
		limit = 100
	} else if limit > 200 {
		limit = 200
	}
	pattern := r.prefix + escapeRedisGlob(prefix) + "*"
	var cursor uint64
	seen := make(map[string]struct{}, limit)
	out := make([]KeyMeta, 0)
	for len(out) < limit {
		keys, next, err := r.cli.Scan(ctx, cursor, pattern, int64(limit)).Result()
		if err != nil {
			return nil, err
		}
		unique := make([]string, 0, len(keys))
		for _, full := range keys {
			if _, dup := seen[full]; dup {
				continue
			}
			seen[full] = struct{}{}
			unique = append(unique, full)
		}
		if len(unique) > 0 {
			remaining := limit - len(out)
			if len(unique) > remaining {
				unique = unique[:remaining]
			}
			pipe := r.cli.Pipeline()
			ttlCmds := make([]*redis.DurationCmd, len(unique))
			lenCmds := make([]*redis.IntCmd, len(unique))
			for i, full := range unique {
				ttlCmds[i] = pipe.PTTL(ctx, full)
				lenCmds[i] = pipe.StrLen(ctx, full)
			}
			_, _ = pipe.Exec(ctx)
			for i, full := range unique {
				pttl, err := ttlCmds[i].Result()
				if err != nil || pttl == -2 {
					// Key disappeared between SCAN and PTTL; skip rather than reporting permanent (-1)
					continue
				}
				sec := int64(-1)
				if pttl >= 0 {
					sec = int64(pttl / time.Second)
				}
				valLen, _ := lenCmds[i].Result()
				out = append(out, KeyMeta{
					Key:        strings.TrimPrefix(full, r.prefix),
					TTLSeconds: sec,
					ValueSize:  int(valLen),
				})
			}
		}
		cursor = next
		if cursor == 0 {
			break
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}

func (r *redisCache) Stats(ctx context.Context) Stats {
	st := Stats{Driver: "redis", Extra: map[string]string{}}
	if n, err := r.cli.DBSize(ctx).Result(); err == nil {
		st.KeyCount = n
	}
	if raw, err := r.cli.Info(ctx, "server", "memory", "clients", "stats").Result(); err == nil {
		for _, line := range strings.Split(raw, "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			k, v, ok := strings.Cut(line, ":")
			if !ok {
				continue
			}
			switch k {
			case "redis_version":
				st.Version = v
			case "used_memory_human":
				st.MemoryUsed = v
			case "uptime_in_seconds":
				st.UptimeSec, _ = strconv.ParseInt(v, 10, 64)
			case "connected_clients":
				st.Connected, _ = strconv.ParseInt(v, 10, 64)
			case "keyspace_hits", "keyspace_misses", "total_commands_processed":
				st.Extra[k] = v
			}
		}
	}
	return st
}

func (r *redisCache) Close() error {
	return r.cli.Close()
}

// ---------------- Memory ----------------

const defaultMemoryMaxKeys = 65536

// evictionExemptPrefixes 满容淘汰时必须豁免的安全与版本控制前缀，防止被普通缓存洪泛挤出。
var evictionExemptPrefixes = []string{
	"sess:revoked:",
	"login:fail:",
	"verifypwd:fail:",
	"rl:",
	"auth:vcode:",
	"mfa:",
	"permver:",
	"cfgver:",
	"tenantver:",
	"job:",
}

func isEvictionExempt(key string) bool {
	for _, p := range evictionExemptPrefixes {
		if strings.HasPrefix(key, p) {
			return true
		}
	}
	return false
}

type memItem struct {
	val    string
	expire time.Time
}

type memoryCache struct {
	mu        sync.Mutex
	items     map[string]memItem
	maxKeys   int
	startedAt time.Time
	stopCh    chan struct{}
	closeOnce sync.Once
}

// NewMemory 进程内缓存（默认上限 65536 键，满容淘汰豁免安全/版本键）。
func NewMemory() Cache {
	return newMemoryWithLimit(defaultMemoryMaxKeys)
}

func newMemoryWithLimit(maxKeys int) *memoryCache {
	if maxKeys <= 0 {
		maxKeys = defaultMemoryMaxKeys
	}
	m := &memoryCache{
		items:     make(map[string]memItem),
		maxKeys:   maxKeys,
		startedAt: time.Now(),
		stopCh:    make(chan struct{}),
	}
	go m.janitor()
	return m
}

func (m *memoryCache) ensureCapacityLocked(now time.Time) {
	if len(m.items) < m.maxKeys {
		return
	}
	// 1. 先清理全部已过期键
	for k, it := range m.items {
		if !it.expire.IsZero() && now.After(it.expire) {
			delete(m.items, k)
		}
	}
	if len(m.items) < m.maxKeys {
		return
	}
	// 2. 仍满容时淘汰非安全前缀键（优先释放约 1/16 容量以摊销扫描成本）
	targetFree := m.maxKeys / 16
	if targetFree < 1 {
		targetFree = 1
	}
	need := len(m.items) - m.maxKeys + targetFree
	if need < 1 {
		need = 1
	}
	type candidate struct {
		key    string
		expire time.Time
	}
	cands := make([]candidate, 0, len(m.items))
	for k, it := range m.items {
		if isEvictionExempt(k) {
			continue
		}
		cands = append(cands, candidate{key: k, expire: it.expire})
	}
	if len(cands) == 0 {
		return
	}
	sort.Slice(cands, func(i, j int) bool {
		ei, ej := cands[i].expire, cands[j].expire
		if ei.IsZero() != ej.IsZero() {
			return !ei.IsZero() // 优先淘汰带过期时间的普通缓存键，再淘汰无过期普通键
		}
		if !ei.Equal(ej) {
			return ei.Before(ej)
		}
		return cands[i].key < cands[j].key
	})
	if need > len(cands) {
		need = len(cands)
	}
	for i := 0; i < need; i++ {
		delete(m.items, cands[i].key)
	}
}

func (m *memoryCache) janitor() {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-m.stopCh:
			return
		case <-t.C:
			now := time.Now()
			m.mu.Lock()
			for k, it := range m.items {
				if !it.expire.IsZero() && now.After(it.expire) {
					delete(m.items, k)
				}
			}
			m.mu.Unlock()
		}
	}
}

func (m *memoryCache) Close() error {
	m.closeOnce.Do(func() {
		close(m.stopCh)
	})
	return nil
}

func (m *memoryCache) getLocked(key string) (memItem, bool) {
	it, ok := m.items[key]
	if !ok {
		return it, false
	}
	if !it.expire.IsZero() && time.Now().After(it.expire) {
		delete(m.items, key)
		return it, false
	}
	return it, true
}

func (m *memoryCache) Get(_ context.Context, key string) (string, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	it, ok := m.getLocked(key)
	return it.val, ok, nil
}

func (m *memoryCache) GetDel(_ context.Context, key string) (string, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	it, ok := m.getLocked(key)
	if ok {
		delete(m.items, key)
	}
	return it.val, ok, nil
}

func (m *memoryCache) Set(_ context.Context, key, val string, ttl time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	if _, exists := m.items[key]; !exists {
		m.ensureCapacityLocked(now)
	}
	it := memItem{val: val}
	if ttl > 0 {
		it.expire = now.Add(ttl)
	}
	m.items[key] = it
	return nil
}

func (m *memoryCache) SetNX(_ context.Context, key, val string, ttl time.Duration) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.getLocked(key); ok {
		return false, nil
	}
	now := time.Now()
	m.ensureCapacityLocked(now)
	it := memItem{val: val}
	if ttl > 0 {
		it.expire = now.Add(ttl)
	}
	m.items[key] = it
	return true, nil
}

func (m *memoryCache) Del(_ context.Context, keys ...string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, k := range keys {
		delete(m.items, k)
	}
	return nil
}

func (m *memoryCache) Incr(_ context.Context, key string, ttl time.Duration) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	it, ok := m.getLocked(key)
	var n int64
	if ok {
		n, _ = strconv.ParseInt(it.val, 10, 64)
		if ttl > 0 && it.expire.IsZero() {
			it.expire = now.Add(ttl)
		}
	} else {
		m.ensureCapacityLocked(now)
		if ttl > 0 {
			it.expire = now.Add(ttl)
		}
	}
	n++
	it.val = strconv.FormatInt(n, 10)
	m.items[key] = it
	return n, nil
}

func (m *memoryCache) Keys(_ context.Context, prefix string, limit int) ([]KeyMeta, error) {
	if limit <= 0 {
		limit = 100
	} else if limit > 200 {
		limit = 200
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	out := make([]KeyMeta, 0)
	for k, it := range m.items {
		if !it.expire.IsZero() && now.After(it.expire) {
			delete(m.items, k)
			continue
		}
		if prefix != "" && !strings.HasPrefix(k, prefix) {
			continue
		}
		ttlSec := int64(-1)
		if !it.expire.IsZero() {
			ttlSec = int64(time.Until(it.expire).Seconds())
			if ttlSec < 0 {
				ttlSec = 0
			}
		}
		out = append(out, KeyMeta{Key: k, TTLSeconds: ttlSec, ValueSize: len(it.val)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (m *memoryCache) Stats(_ context.Context) Stats {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	var totalBytes int
	var count int64
	for k, it := range m.items {
		if !it.expire.IsZero() && now.After(it.expire) {
			delete(m.items, k)
			continue
		}
		count++
		totalBytes += len(k) + len(it.val)
	}
	return Stats{
		Driver:     "memory",
		KeyCount:   count,
		MemoryUsed: strconv.Itoa(totalBytes) + " B",
		Version:    "in-memory",
		UptimeSec:  int64(time.Since(m.startedAt).Seconds()),
		Connected:  1,
		Extra:      map[string]string{"mode": "single-instance"},
	}
}
