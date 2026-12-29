package cache

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

// Cache 最小缓存接口。值统一为字符串（结构化数据由调用方 JSON 序列化）。
type Cache interface {
	Get(ctx context.Context, key string) (string, bool, error)
	Set(ctx context.Context, key, val string, ttl time.Duration) error
	Del(ctx context.Context, keys ...string) error
	// Incr 自增并在首次创建时设置过期时间。
	Incr(ctx context.Context, key string, ttl time.Duration) (int64, error)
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
		return nil, err
	}
	return &redisCache{cli: cli, prefix: "rbac:"}, nil
}

// ---------------- Redis ----------------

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

func (r *redisCache) Set(ctx context.Context, key, val string, ttl time.Duration) error {
	return r.cli.Set(ctx, r.prefix+key, val, ttl).Err()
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
	k := r.prefix + key
	n, err := r.cli.Incr(ctx, k).Result()
	if err != nil {
		return 0, err
	}
	if n == 1 && ttl > 0 {
		r.cli.Expire(ctx, k, ttl)
	}
	return n, nil
}

// ---------------- Memory ----------------

type memItem struct {
	val    string
	expire time.Time
}

type memoryCache struct {
	mu    sync.Mutex
	items map[string]memItem
}

// NewMemory 进程内缓存。
func NewMemory() Cache {
	m := &memoryCache{items: make(map[string]memItem)}
	go m.janitor()
	return m
}

func (m *memoryCache) janitor() {
	t := time.NewTicker(time.Minute)
	for range t.C {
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

func (m *memoryCache) Set(_ context.Context, key, val string, ttl time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	it := memItem{val: val}
	if ttl > 0 {
		it.expire = time.Now().Add(ttl)
	}
	m.items[key] = it
	return nil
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
	it, ok := m.getLocked(key)
	var n int64
	if ok {
		n, _ = strconv.ParseInt(it.val, 10, 64)
	} else if ttl > 0 {
		it.expire = time.Now().Add(ttl)
	}
	n++
	it.val = strconv.FormatInt(n, 10)
	m.items[key] = it
	return n, nil
}
