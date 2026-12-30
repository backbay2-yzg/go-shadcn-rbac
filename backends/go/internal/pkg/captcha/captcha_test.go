package captcha

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"rbac/server/internal/infra/cache"
)

func TestImageProviderGenerateAndOneTimeVerify(t *testing.T) {
	ctx := context.Background()
	c := cache.NewMemory()
	defer c.Close()
	p := NewImageProvider(c)

	ch, err := p.Generate(ctx)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if ch.CaptchaID == "" || !strings.HasPrefix(ch.ImageData, "data:image/svg+xml;base64,") || ch.ExpiresIn <= 0 {
		t.Fatalf("unexpected challenge: %+v", ch)
	}
	ans, ok := PeekAnswerForTest(ctx, c, ch.CaptchaID)
	if !ok || len(ans) != 4 {
		t.Fatalf("expected 4-char answer, got %q (ok=%v)", ans, ok)
	}
	// 并发验证只能有 1 次成功（防 TOCTOU 重放）
	var wins atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if p.Verify(ctx, ch.CaptchaID, strings.ToUpper(ans), "") {
				wins.Add(1)
			}
		}()
	}
	wg.Wait()
	if got := wins.Load(); got != 1 {
		t.Fatalf("concurrent verify wins = %d, want 1", got)
	}
	if p.Verify(ctx, ch.CaptchaID, ans, "") {
		t.Fatal("replayed captcha must fail")
	}

	// 错误答案同样立即失效防爆破
	ch2, _ := p.Generate(ctx)
	ans2, _ := PeekAnswerForTest(ctx, c, ch2.CaptchaID)
	if p.Verify(ctx, ch2.CaptchaID, "XXXX", "") {
		t.Fatal("wrong code must fail")
	}
	if p.Verify(ctx, ch2.CaptchaID, ans2, "") {
		t.Fatal("captcha must be consumed even after wrong attempt")
	}
}
