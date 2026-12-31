package middleware

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"rbac/server/internal/app"
	"rbac/server/internal/config"
	"rbac/server/internal/infra/cache"
	"rbac/server/internal/pkg/ctxkit"
	"rbac/server/internal/pkg/errs"
	"rbac/server/internal/pkg/resp"
	"rbac/server/internal/service/perm"
)

func TestMaskSecretsCoversNestedAndNonJSON(t *testing.T) {
	raw := `{"name":"s3","secretAccessKey":"AK_SECRET","authToken":"TW_TOK","nested":{"clientSecret":"CS","recoveryCode":"ABCD-EFGH","ok":"visible"}}`
	masked := maskSecrets([]byte(raw))
	for _, leaked := range []string{"AK_SECRET", "TW_TOK", "CS", "ABCD-EFGH"} {
		if strings.Contains(masked, leaked) {
			t.Fatalf("secret %q leaked in masked body: %s", leaked, masked)
		}
	}
	if !strings.Contains(masked, `"visible"`) {
		t.Fatalf("non-secret field should remain visible: %s", masked)
	}
	if got := maskSecrets([]byte("password=plain&foo=bar")); got != "[non-json body omitted]" {
		t.Fatalf("non-json body should be omitted, got %q", got)
	}
}

func TestAuditDoesNotTruncateLargeBody(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(Audit(nil, AuditMeta{OperationID: "testLarge"}))
	var handlerLen int
	r.POST("/upload", func(c *gin.Context) {
		b, err := io.ReadAll(c.Request.Body)
		if err != nil {
			t.Errorf("read body: %v", err)
		}
		handlerLen = len(b)
		c.Status(http.StatusOK)
	})

	payload := bytes.Repeat([]byte("a"), auditCaptureLimit+5000)
	req := httptest.NewRequest(http.MethodPost, "/upload", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if handlerLen != len(payload) {
		t.Fatalf("handler received %d bytes, want full %d bytes", handlerLen, len(payload))
	}
}

func TestRequestIDAndTraceValidation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(RequestID(), Trace())
	var gotRID, gotTID string
	r.GET("/ping", func(c *gin.Context) {
		gotRID = ctxkit.RequestID(c.Request.Context())
		gotTID = ctxkit.TraceID(c.Request.Context())
		c.Status(http.StatusOK)
	})

	// Valid W3C traceparent
	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	req.Header.Set("X-Request-ID", "req_123.abc-9")
	req.Header.Set("traceparent", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if gotRID != "req_123.abc-9" {
		t.Fatalf("gotRID = %q", gotRID)
	}
	if gotTID != "4bf92f3577b34da6a3ce929d0e0e4736" {
		t.Fatalf("gotTID = %q", gotTID)
	}

	// Invalid traceparent (version ff / all-zero trace-id) and unsafe X-Request-ID/X-Trace-ID rejected
	for _, badTP := range []string{
		"ff-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01",
		"00-00000000000000000000000000000000-00f067aa0ba902b7-01",
		"00-4bf92f3577b34da6a3ce929d0e0e4736-0000000000000000-01",
		"00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-zz",
	} {
		req2 := httptest.NewRequest(http.MethodGet, "/ping", nil)
		req2.Header.Set("X-Request-ID", "bad id with spaces")
		req2.Header.Set("traceparent", badTP)
		req2.Header.Set("X-Trace-ID", "bad\ttrace")
		w2 := httptest.NewRecorder()
		r.ServeHTTP(w2, req2)
		if gotRID == "bad id with spaces" {
			t.Fatal("unsafe X-Request-ID should be replaced")
		}
		if gotTID == "bad\ttrace" || gotTID == "00000000000000000000000000000000" || gotTID == "4bf92f3577b34da6a3ce929d0e0e4736" {
			t.Fatalf("invalid traceparent %q should fall back to generated ID, got %q", badTP, gotTID)
		}
	}
}

func TestMetricsMethodNormalizationAuthAndPanicRecording(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(RequestID(), Metrics(), Recovery())
	r.GET("/boom", func(c *gin.Context) { panic("boom") })
	r.GET("/metrics", MetricsHandlerWithToken("secret-prom-token"))
	r.NoRoute(func(c *gin.Context) { resp.Fail(c, errs.ErrNotFound) })

	// Arbitrary HTTP method must bucket under OTHER (bounded cardinality)
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, httptest.NewRequest("ARBITRARY_VERB_999", "/no-such-path", nil))

	// Panic recovered by Recovery must still be recorded by outer Metrics as status 500
	wPanic := httptest.NewRecorder()
	r.ServeHTTP(wPanic, httptest.NewRequest(http.MethodGet, "/boom", nil))
	if wPanic.Code != http.StatusInternalServerError {
		t.Fatalf("panic status = %d, want 500", wPanic.Code)
	}

	// /metrics without token -> 401
	wUnauth := httptest.NewRecorder()
	r.ServeHTTP(wUnauth, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if wUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("unauth /metrics = %d, want 401", wUnauth.Code)
	}

	// /metrics with valid Bearer token -> 200
	reqOK := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	reqOK.Header.Set("Authorization", "Bearer secret-prom-token")
	wOK := httptest.NewRecorder()
	r.ServeHTTP(wOK, reqOK)
	if wOK.Code != http.StatusOK {
		t.Fatalf("auth /metrics = %d, want 200", wOK.Code)
	}
	body := wOK.Body.String()
	if strings.Contains(body, "ARBITRARY_VERB_999") {
		t.Fatalf("raw arbitrary method leaked into metrics: %s", body)
	}
	if !strings.Contains(body, `method="OTHER",path="unmatched"`) {
		t.Fatalf("expected OTHER method bucket in metrics: %s", body)
	}
	if !strings.Contains(body, `method="GET",path="/boom",status="500"`) {
		t.Fatalf("expected recovered panic recorded in metrics: %s", body)
	}
}

func TestMFAGuardAndImpersonationExemption(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c := cache.NewMemory()
	defer c.Close()
	a := app.New(&config.Config{
		App:      config.AppConfig{Env: "dev"},
		Tenant:   config.TenantConfig{DefaultTenantID: 1},
		Features: map[string]bool{"mfa": true},
		JWT:      config.JWTConfig{Secret: "0123456789abcdef0123456789abcdef"},
	}, c)
	defer a.Close()

	runReq := func(op string, imp bool, snap *perm.Snapshot) (int, int) {
		r := gin.New()
		r.Use(func(gc *gin.Context) {
			ctx := ctxkit.WithIdentity(gc.Request.Context(), &ctxkit.Identity{
				TenantID:     1,
				UserID:       10,
				SessionID:    100,
				Username:     "alice",
				Impersonated: imp,
			})
			ctx = perm.WithSnapshot(ctx, snap)
			gc.Request = gc.Request.WithContext(ctx)
			gc.Next()
		}, PasswordGuard(a, op), MFAGuard(a, op))
		r.GET("/op", func(gc *gin.Context) { resp.OK(gc, nil) })
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/op", nil))
		var body struct {
			Code int `json:"code"`
		}
		_ = json.Unmarshal(w.Body.Bytes(), &body)
		return w.Code, body.Code
	}

	snapNeedMFA := &perm.Snapshot{UserID: 10, RequireMFA: true, MFAEnabled: false, MustChangePwd: false}
	if status, code := runReq("listUsers", false, snapNeedMFA); status != http.StatusForbidden || code != 40304 {
		t.Fatalf("expected 403/40304 for un-enrolled required MFA, got %d/%d", status, code)
	}
	// Exempt ops allowed
	for _, op := range []string{"getCurrentUser", "getMyMFAStatus", "setupMyMFA", "enableMyMFA", "logout"} {
		if status, code := runReq(op, false, snapNeedMFA); status != http.StatusOK || code != 0 {
			t.Errorf("exempt op %s should pass MFAGuard, got %d/%d", op, status, code)
		}
	}
	// Impersonated session exempt from BOTH PasswordGuard and MFAGuard
	snapBoth := &perm.Snapshot{UserID: 10, RequireMFA: true, MFAEnabled: false, MustChangePwd: true}
	if status, code := runReq("listUsers", true, snapBoth); status != http.StatusOK || code != 0 {
		t.Fatalf("impersonated session should bypass PasswordGuard & MFAGuard, got %d/%d", status, code)
	}
}

func TestMaskSecretsForOpAndCORSAndRecovery(t *testing.T) {
	// MFA code masked on enableMyMFA, OAuth code masked on bindMySocial, normal role code stays visible on createRole
	mfaMasked := maskSecretsForOp([]byte(`{"code":"123456","verifyCode":"654321"}`), "enableMyMFA")
	if strings.Contains(mfaMasked, "123456") || strings.Contains(mfaMasked, "654321") {
		t.Fatalf("MFA code leaked: %s", mfaMasked)
	}
	socialBindMasked := maskSecretsForOp([]byte(`{"code":"oauth-auth-code-secret","state":"st-public"}`), "bindMySocial")
	if strings.Contains(socialBindMasked, "oauth-auth-code-secret") || !strings.Contains(socialBindMasked, `"st-public"`) {
		t.Fatalf("bindMySocial OAuth code should be masked while state remains visible: %s", socialBindMasked)
	}
	roleMasked := maskSecretsForOp([]byte(`{"code":"editor","verifyCode":"654321"}`), "createRole")
	if !strings.Contains(roleMasked, `"editor"`) || strings.Contains(roleMasked, "654321") {
		t.Fatalf("role code should stay visible while verifyCode masked: %s", roleMasked)
	}

	// CORS exposes Content-Disposition,Retry-After and always emits Vary: Origin (both allowlist and "*")
	gin.SetMode(gin.TestMode)
	for _, origins := range [][]string{{"https://app.example.com"}, {"*"}} {
		r := gin.New()
		r.Use(CORS(origins))
		r.GET("/ping", func(c *gin.Context) { c.Status(http.StatusOK) })
		wNoOrigin := httptest.NewRecorder()
		r.ServeHTTP(wNoOrigin, httptest.NewRequest(http.MethodGet, "/ping", nil))
		if wNoOrigin.Header().Get("Vary") != "Origin" {
			t.Fatalf("expected Vary: Origin even without Origin header for origins=%v, got %q", origins, wNoOrigin.Header().Get("Vary"))
		}
		reqCORS := httptest.NewRequest(http.MethodGet, "/ping", nil)
		reqCORS.Header.Set("Origin", "https://app.example.com")
		wCORS := httptest.NewRecorder()
		r.ServeHTTP(wCORS, reqCORS)
		if wCORS.Header().Get("Vary") != "Origin" {
			t.Fatalf("expected Vary: Origin on CORS response for origins=%v, got %q", origins, wCORS.Header().Get("Vary"))
		}
		expose := wCORS.Header().Get("Access-Control-Expose-Headers")
		if !strings.Contains(expose, "Content-Disposition") || !strings.Contains(expose, "Retry-After") {
			t.Fatalf("unexpected Expose-Headers: %q", expose)
		}
	}

	// Recovery re-panics http.ErrAbortHandler and does not corrupt already-written stream
	rRec := gin.New()
	rRec.Use(Recovery())
	rRec.GET("/abort", func(c *gin.Context) { panic(http.ErrAbortHandler) })
	rRec.GET("/partial", func(c *gin.Context) {
		c.String(http.StatusOK, "chunk")
		panic("mid-stream boom")
	})
	panickedAbort := false
	func() {
		defer func() {
			if rec := recover(); rec == http.ErrAbortHandler {
				panickedAbort = true
			}
		}()
		rRec.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/abort", nil))
	}()
	if !panickedAbort {
		t.Fatal("Recovery must re-panic http.ErrAbortHandler")
	}
	wPartial := httptest.NewRecorder()
	rRec.ServeHTTP(wPartial, httptest.NewRequest(http.MethodGet, "/partial", nil))
	if wPartial.Body.String() != "chunk" {
		t.Fatalf("Recovery corrupted already-written body: %q", wPartial.Body.String())
	}

	// Case-insensitive Bearer extraction
	if tok, ok := extractBearerToken("bearer abc.def.ghi"); !ok || tok != "abc.def.ghi" {
		t.Fatalf("expected case-insensitive bearer match, got %q, %v", tok, ok)
	}
}

func TestDemoGuardMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c := cache.NewMemory()
	defer c.Close()

	makeApp := func(demo bool) *app.App {
		a := app.New(&config.Config{
			App:    config.AppConfig{Env: "prod", DemoMode: demo},
			Tenant: config.TenantConfig{DefaultTenantID: 1},
			JWT:    config.JWTConfig{Secret: "real-prod-secret-0123456789abcdef"},
		}, c)
		t.Cleanup(func() { _ = a.Close() })
		return a
	}

	run := func(a *app.App, method, op, lang string) (int, int, string) {
		r := gin.New()
		r.Use(Locale(), DemoGuard(a, method, op))
		r.Handle(method, "/op", func(gc *gin.Context) { resp.OK(gc, nil) })
		req := httptest.NewRequest(method, "/op", nil)
		if lang != "" {
			req.Header.Set("Accept-Language", lang)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		var body struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		}
		_ = json.Unmarshal(w.Body.Bytes(), &body)
		return w.Code, body.Code, body.Message
	}

	demoApp := makeApp(true)
	normalApp := makeApp(false)

	// Normal mode allows mutations
	if status, code, _ := run(normalApp, http.MethodPost, "createUser", "zh-CN"); status != http.StatusOK || code != 0 {
		t.Fatalf("normal mode should allow POST createUser, got %d/%d", status, code)
	}

	// Demo mode allows GET and exempt auth/impersonate ops
	if status, code, _ := run(demoApp, http.MethodGet, "listUsers", "zh-CN"); status != http.StatusOK || code != 0 {
		t.Fatalf("demo mode should allow GET, got %d/%d", status, code)
	}
	for _, op := range []string{"login", "refreshToken", "logout", "verifyPassword", "verifyMFALogin", "impersonateTenant"} {
		if status, code, _ := run(demoApp, http.MethodPost, op, "zh-CN"); status != http.StatusOK || code != 0 {
			t.Errorf("demo mode should allow exempt op %s, got %d/%d", op, status, code)
		}
	}

	// Demo mode blocks mutating operations (POST/PUT/DELETE) with 403 / 40305 and bilingual messages
	for _, tc := range []struct {
		method string
		op     string
	}{
		{http.MethodPost, "createUser"},
		{http.MethodPut, "changePassword"},
		{http.MethodDelete, "deleteRole"},
		{http.MethodPost, "enableMyMFA"},
		{http.MethodPost, "register"},
		{http.MethodPost, "runJobNow"},
	} {
		status, code, msgZH := run(demoApp, tc.method, tc.op, "zh-CN")
		if status != http.StatusForbidden || code != 40305 {
			t.Errorf("%s %s: expected 403/40305, got %d/%d", tc.method, tc.op, status, code)
		}
		if !strings.Contains(msgZH, "演示模式") {
			t.Errorf("%s %s zh-CN message unexpected: %q", tc.method, tc.op, msgZH)
		}
		_, _, msgEN := run(demoApp, tc.method, tc.op, "en-US")
		if !strings.Contains(strings.ToLower(msgEN), "demo mode") {
			t.Errorf("%s %s en-US message unexpected: %q", tc.method, tc.op, msgEN)
		}
	}
}
