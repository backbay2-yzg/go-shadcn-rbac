package cache

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestMemoryCacheGetDelAtomic(t *testing.T) {
	ctx := context.Background()
	c := NewMemory()
	defer c.Close()

	_ = c.Set(ctx, "once", "secret", time.Minute)
	var wins atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if v, ok, err := c.GetDel(ctx, "once"); err == nil && ok && v == "secret" {
				wins.Add(1)
			}
		}()
	}
	wg.Wait()
	if got := wins.Load(); got != 1 {
		t.Fatalf("atomic GetDel winners = %d, want 1", got)
	}
}

func TestMemoryCacheKeysAndClose(t *testing.T) {
	ctx := context.Background()
	c := NewMemory()

	empty, err := c.Keys(ctx, "none:", 10)
	if err != nil || empty == nil || len(empty) != 0 {
		t.Fatalf("expected non-nil empty slice, got %#v, err=%v", empty, err)
	}
	_ = c.Set(ctx, "a:2", "v2", time.Minute)
	_ = c.Set(ctx, "a:1", "v1", 0)
	_ = c.Set(ctx, "b:1", "v3", time.Minute)

	keys, err := c.Keys(ctx, "a:", 10)
	if err != nil || len(keys) != 2 || keys[0].Key != "a:1" || keys[1].Key != "a:2" {
		t.Fatalf("unexpected keys: %+v, err=%v", keys, err)
	}
	if keys[0].TTLSeconds != -1 {
		t.Fatalf("expected -1 TTL for permanent key, got %d", keys[0].TTLSeconds)
	}
	// Limit clamping: <=0 defaults to 100; >200 clamps to 200 (not 100)
	for i := 0; i < 205; i++ {
		_ = c.Set(ctx, fmt.Sprintf("clamp:%03d", i), "v", time.Minute)
	}
	if defKeys, err := c.Keys(ctx, "clamp:", 0); err != nil || len(defKeys) != 100 {
		t.Fatalf("expected 100 keys for limit=0, got len=%d err=%v", len(defKeys), err)
	}
	if maxKeys, err := c.Keys(ctx, "clamp:", 500); err != nil || len(maxKeys) != 200 {
		t.Fatalf("expected 200 keys for limit=500, got len=%d err=%v", len(maxKeys), err)
	}
	if err := c.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := c.Close(); err != nil {
		t.Fatalf("second Close should be idempotent: %v", err)
	}
}

func TestEscapeRedisGlob(t *testing.T) {
	if got := escapeRedisGlob(`a*b?c[0-9]\d`); got != `a\*b\?c\[0-9\]\\d` {
		t.Fatalf("escapeRedisGlob = %q", got)
	}
}

func TestMemoryCacheEvictionExemptsSecurityPrefixesAndIncrRefreshesNoExpiryTTL(t *testing.T) {
	ctx := context.Background()
	m := newMemoryWithLimit(16)
	defer m.Close()

	// Seed security/version keys that MUST survive capacity eviction
	protected := []string{
		"sess:revoked:100",
		"login:fail:1:alice",
		"verifypwd:fail:1:alice",
		"rl:ip:1.2.3.4:20261230",
		"auth:vcode:cd:1:a@b.com",
		"mfa:user:fail:1:10",
		"permver:global",
		"cfgver:global",
		"tenantver:code",
		"job:running:1",
	}
	for _, k := range protected {
		_ = m.Set(ctx, k, "1", time.Hour)
	}
	// Flood with ordinary cache keys beyond maxKeys=16
	for i := 0; i < 40; i++ {
		_ = m.Set(ctx, "perm:1:0:"+string(rune('a'+i%26))+string(rune('0'+i/26)), "v", time.Minute)
	}
	for _, k := range protected {
		if _, ok, _ := m.Get(ctx, k); !ok {
			t.Errorf("protected key %q was evicted under capacity pressure", k)
		}
	}

	// Incr on existing no-expiry key must apply TTL (matching Redis script)
	_ = m.Set(ctx, "counter:noexp", "1", 0)
	n, err := m.Incr(ctx, "counter:noexp", 40*time.Millisecond)
	if err != nil || n != 2 {
		t.Fatalf("Incr = %d, %v", n, err)
	}
	time.Sleep(70 * time.Millisecond)
	if _, ok, _ := m.Get(ctx, "counter:noexp"); ok {
		t.Fatal("expected counter:noexp to expire after Incr applied TTL")
	}
}
