package netguard

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestIsPrivateOrSpecialIP(t *testing.T) {
	blocked := []string{
		"127.0.0.1",
		"10.0.0.1",
		"172.16.5.10",
		"192.168.1.1",
		"169.254.169.254",
		"100.100.100.200",
		"0.0.0.0",
		"::1",
		"fe80::1",
		"fc00::1",
		"::ffff:127.0.0.1",
		"::ffff:169.254.169.254",
		"64:ff9b::127.0.0.1",
		"64:ff9b:1::10.0.0.1",
		"2001:0::1",
		"2002:7f00:1::1",
	}
	for _, s := range blocked {
		if !IsPrivateOrSpecialIP(net.ParseIP(s)) {
			t.Errorf("expected %s to be blocked", s)
		}
	}
	allowed := []string{
		"8.8.8.8",
		"1.1.1.1",
		"93.184.216.34",
		"2606:4700:4700::1111",
	}
	for _, s := range allowed {
		if IsPrivateOrSpecialIP(net.ParseIP(s)) {
			t.Errorf("expected %s to be allowed", s)
		}
	}
}

func TestValidateURL(t *testing.T) {
	if _, err := ValidateURL("file:///etc/passwd", true); err == nil {
		t.Fatal("expected file:// scheme rejection")
	}
	if _, err := ValidateURL("gopher://127.0.0.1:6379/", true); err == nil {
		t.Fatal("expected gopher:// scheme rejection")
	}
	for _, u := range []string{
		"http://127.0.0.1:8080/hook",
		"http://169.254.169.254/latest/meta-data/",
		"http://[::ffff:127.0.0.1]/x",
		"http://localhost/admin",
		"http://metadata.google.internal/computeMetadata/v1/",
	} {
		if _, err := ValidateURL(u, false); err == nil {
			t.Errorf("expected %s blocked when allowPrivate=false", u)
		}
		if _, err := ValidateURL(u, true); err != nil {
			t.Errorf("expected %s allowed when allowPrivate=true, got %v", u, err)
		}
	}
	if _, err := ValidateURL("https://api.example.com/v1/hook", false); err != nil {
		t.Fatalf("expected public URL allowed: %v", err)
	}
}

func TestValidateS3Bucket(t *testing.T) {
	for _, ok := range []string{"demo-bucket", "my.bucket.123", "abc"} {
		if err := ValidateS3Bucket(ok); err != nil {
			t.Errorf("expected bucket %q valid, got %v", ok, err)
		}
	}
	for _, bad := range []string{"ab", "Bad_Bucket", "192.168.1.1", "a..b", "-bad", "evil.com/path", "user@host"} {
		if err := ValidateS3Bucket(bad); err == nil {
			t.Errorf("expected bucket %q invalid", bad)
		}
	}
}

func TestSafeDialContextAndRedirects(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, "/ok", http.StatusFound)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	blockedCli := NewHTTPClient(2*time.Second, false, true)
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL+"/ok", nil)
	if _, err := blockedCli.Do(req); err == nil {
		t.Fatal("expected SafeDialContext to block loopback httptest server")
	}

	allowedCli := NewHTTPClient(2*time.Second, true, true)
	req2, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL+"/redirect", nil)
	res, err := allowedCli.Do(req2)
	if err != nil {
		t.Fatalf("allowedCli failed: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusFound {
		t.Fatalf("expected redirect not followed (302), got %d", res.StatusCode)
	}
}

func TestNetguardZoneIDAndProxyDisabledWhenPrivateBlocked(t *testing.T) {
	// Zone IDs must be rejected in ValidateHost, ValidateURL, and SafeDialContext
	for _, h := range []string{"fe80::1%eth0", "[fe80::1%eth0]", "::1%lo0", "2606:4700:4700::1111%eth0"} {
		if err := ValidateHost(h, true); err == nil {
			t.Errorf("ValidateHost(%q, allowPrivate=true) should reject zone id", h)
		}
		if err := ValidateHost(h, false); err == nil {
			t.Errorf("ValidateHost(%q, allowPrivate=false) should reject zone id", h)
		}
	}
	if _, err := ValidateURL("http://[fe80::1%25eth0]/meta", false); err == nil {
		t.Fatal("ValidateURL should reject IPv6 zone id")
	}
	if _, err := SafeDialContext(false)(context.Background(), "tcp", "[fe80::1%eth0]:80"); err == nil {
		t.Fatal("SafeDialContext should reject IPv6 zone id")
	}
	if _, err := SafeDialContext(false)(context.Background(), "tcp", "[64:ff9b::169.254.169.254]:80"); err == nil {
		t.Fatal("SafeDialContext should reject NAT64 address")
	}

	// Transport proxy must be disabled when allowPrivate=false to prevent SSRF via HTTP_PROXY
	tBlocked := newTransport(false, 0)
	if tBlocked.Proxy != nil {
		t.Fatal("expected Proxy to be nil when allowPrivate=false")
	}
	tAllowed := newTransport(true, 0)
	if tAllowed.Proxy == nil {
		t.Fatal("expected Proxy to be enabled when allowPrivate=true")
	}
}
