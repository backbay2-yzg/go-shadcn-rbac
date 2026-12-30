package netguard

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"time"
)

var (
	ErrDisallowedScheme = errors.New("url scheme must be http or https")
	ErrDisallowedHost   = errors.New("disallowed outbound host")
	ErrPrivateAddress   = errors.New("outbound access to private or loopback address is blocked")
	ErrInvalidBucket    = errors.New("invalid S3 bucket name")
)

var extraBlockedPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),       // RFC 1122 "this network"
	netip.MustParsePrefix("100.64.0.0/10"),   // RFC 6598 CGNAT (incl. Alibaba IMDS 100.100.100.200)
	netip.MustParsePrefix("192.0.0.0/24"),    // IETF protocol assignments
	netip.MustParsePrefix("192.0.2.0/24"),    // TEST-NET-1
	netip.MustParsePrefix("198.18.0.0/15"),   // Benchmark testing
	netip.MustParsePrefix("198.51.100.0/24"), // TEST-NET-2
	netip.MustParsePrefix("203.0.113.0/24"),  // TEST-NET-3
	netip.MustParsePrefix("240.0.0.0/4"),     // Reserved / Broadcast
	netip.MustParsePrefix("100::/64"),        // Discard-only IPv6
	netip.MustParsePrefix("2001:db8::/32"),   // IPv6 documentation
	netip.MustParsePrefix("64:ff9b::/96"),    // RFC 6052 Well-Known NAT64
	netip.MustParsePrefix("64:ff9b:1::/48"),  // RFC 8215 Local-Use NAT64
	netip.MustParsePrefix("2001::/32"),       // RFC 4380 Teredo
	netip.MustParsePrefix("2002::/16"),       // RFC 3056 6to4
}

// IsPrivateOrSpecialAddr 判断 netip.Addr 是否属于回环、内网、链路本地、NAT64/Teredo/6to4、
// CGNAT、多播、保留地址或带非空 Zone ID 的地址（自动解包 IPv4-mapped IPv6）。
func IsPrivateOrSpecialAddr(addr netip.Addr) bool {
	if !addr.IsValid() || addr.Zone() != "" {
		return true
	}
	addr = addr.Unmap()
	if !addr.IsValid() ||
		addr.IsLoopback() ||
		addr.IsPrivate() ||
		addr.IsLinkLocalUnicast() ||
		addr.IsLinkLocalMulticast() ||
		addr.IsInterfaceLocalMulticast() ||
		addr.IsMulticast() ||
		addr.IsUnspecified() {
		return true
	}
	for _, p := range extraBlockedPrefixes {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

// IsPrivateOrSpecialIP 判断 IP 是否属于回环、内网、链路本地（含云元数据 169.254.169.254）、
// CGNAT、多播或保留地址（自动解包 IPv4-mapped IPv6）。
func IsPrivateOrSpecialIP(ip net.IP) bool {
	addr, ok := netip.AddrFromSlice(ip)
	if !ok {
		return true
	}
	return IsPrivateOrSpecialAddr(addr)
}

// ValidateHost 校验出站主机名或 IP（用于 SMTP 等非 HTTP 协议）。
func ValidateHost(host string, allowPrivate bool) error {
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "" {
		return fmt.Errorf("%w: %q", ErrDisallowedHost, host)
	}
	bracketed := strings.HasPrefix(h, "[") && strings.HasSuffix(h, "]")
	candidate := h
	if bracketed {
		candidate = h[1 : len(h)-1]
	}
	if addr, err := netip.ParseAddr(candidate); err == nil {
		if addr.Zone() != "" {
			return fmt.Errorf("%w: zone id not allowed in %s", ErrDisallowedHost, host)
		}
		addr = addr.Unmap()
		if !allowPrivate && IsPrivateOrSpecialAddr(addr) {
			return fmt.Errorf("%w: %s", ErrPrivateAddress, host)
		}
		return nil
	}
	if bracketed || strings.ContainsAny(h, " \t\r\n/@:\\[]%") {
		return fmt.Errorf("%w: %q", ErrDisallowedHost, host)
	}
	if !allowPrivate && isDisallowedHostname(h) {
		return fmt.Errorf("%w: %s", ErrPrivateAddress, host)
	}
	return nil
}

func isDisallowedHostname(h string) bool {
	h = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(h)), ".")
	if h == "localhost" || h == "metadata.goog" || h == "metadata.google.internal" {
		return true
	}
	for _, suffix := range []string{".localhost", ".local", ".internal", ".home.arpa"} {
		if strings.HasSuffix(h, suffix) {
			return true
		}
	}
	return false
}

// ValidateURL 校验出站 URL：仅允许 http/https，且在 allowPrivate=false 时拒绝回环/内网/元数据地址。
func ValidateURL(raw string, allowPrivate bool) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.ContainsAny(raw, "\r\n\x00") {
		return nil, fmt.Errorf("%w: empty or control chars", ErrDisallowedHost)
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, fmt.Errorf("%w: %q", ErrDisallowedScheme, u.Scheme)
	}
	host := u.Hostname()
	if host == "" {
		return nil, fmt.Errorf("%w: missing host", ErrDisallowedHost)
	}
	if strings.Contains(host, "%") {
		return nil, fmt.Errorf("%w: zone id not allowed in %s", ErrDisallowedHost, host)
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		if addr.Zone() != "" {
			return nil, fmt.Errorf("%w: zone id not allowed in %s", ErrDisallowedHost, host)
		}
		addr = addr.Unmap()
		if !allowPrivate && IsPrivateOrSpecialAddr(addr) {
			return nil, fmt.Errorf("%w: %s", ErrPrivateAddress, host)
		}
		return u, nil
	}
	if !allowPrivate && isDisallowedHostname(host) {
		return nil, fmt.Errorf("%w: %s", ErrPrivateAddress, host)
	}
	return u, nil
}

// ValidateS3Bucket 校验 S3 存储桶 DNS 名称（防止虚拟主机模式下注入 Host 头或 SSRF）。
func ValidateS3Bucket(bucket string) error {
	if len(bucket) < 3 || len(bucket) > 63 {
		return fmt.Errorf("%w: length must be 3-63", ErrInvalidBucket)
	}
	if net.ParseIP(bucket) != nil {
		return fmt.Errorf("%w: must not be an IP address", ErrInvalidBucket)
	}
	if strings.Contains(bucket, "..") {
		return fmt.Errorf("%w: consecutive dots not allowed", ErrInvalidBucket)
	}
	for i := 0; i < len(bucket); i++ {
		c := bucket[i]
		isLower := c >= 'a' && c <= 'z'
		isDigit := c >= '0' && c <= '9'
		if i == 0 || i == len(bucket)-1 {
			if !isLower && !isDigit {
				return fmt.Errorf("%w: must start and end with lowercase letter or digit", ErrInvalidBucket)
			}
			continue
		}
		if !isLower && !isDigit && c != '-' && c != '.' {
			return fmt.Errorf("%w: invalid character %q", ErrInvalidBucket, c)
		}
	}
	return nil
}

// SafeDialContext 返回防 DNS 重绑定的安全 DialContext：
// 解析全部目标 IP 并逐一校验（allowPrivate=false 时拒绝所有内网/回环/元数据 IP），
// 随后直接按已校验的字面量 IP 发起 TCP 连接。
func SafeDialContext(allowPrivate bool) func(ctx context.Context, network, addr string) (net.Conn, error) {
	dialer := &net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, err
		}
		if addrIP, err := netip.ParseAddr(host); err == nil {
			if addrIP.Zone() != "" {
				return nil, fmt.Errorf("%w: zone id not allowed in %s", ErrDisallowedHost, host)
			}
			addrIP = addrIP.Unmap()
			if !allowPrivate && IsPrivateOrSpecialAddr(addrIP) {
				return nil, fmt.Errorf("%w: %s", ErrPrivateAddress, host)
			}
			return dialer.DialContext(ctx, network, net.JoinHostPort(addrIP.String(), port))
		}
		if strings.Contains(host, "%") {
			return nil, fmt.Errorf("%w: zone id not allowed in %s", ErrDisallowedHost, host)
		}
		if !allowPrivate && isDisallowedHostname(host) {
			return nil, fmt.Errorf("%w: %s", ErrPrivateAddress, host)
		}
		ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
		if err != nil {
			return nil, err
		}
		if len(ips) == 0 {
			return nil, fmt.Errorf("%w: no IP resolved for %s", ErrDisallowedHost, host)
		}
		addrs := make([]netip.Addr, 0, len(ips))
		for _, ipAddr := range ips {
			if ipAddr.Zone != "" {
				return nil, fmt.Errorf("%w: zone id not allowed for %s", ErrDisallowedHost, host)
			}
			a, ok := netip.AddrFromSlice(ipAddr.IP)
			if !ok {
				return nil, fmt.Errorf("%w: invalid resolved IP for %s", ErrDisallowedHost, host)
			}
			a = a.Unmap()
			if !allowPrivate && IsPrivateOrSpecialAddr(a) {
				return nil, fmt.Errorf("%w: %s resolved to %s", ErrPrivateAddress, host, a.String())
			}
			addrs = append(addrs, a)
		}
		var lastErr error
		for _, a := range addrs {
			conn, dialErr := dialer.DialContext(ctx, network, net.JoinHostPort(a.String(), port))
			if dialErr == nil {
				return conn, nil
			}
			lastErr = dialErr
		}
		return nil, lastErr
	}
}

func newTransport(allowPrivate bool, responseHeaderTimeout time.Duration) *http.Transport {
	var proxyFn func(*http.Request) (*url.URL, error)
	if allowPrivate {
		proxyFn = http.ProxyFromEnvironment
	}
	return &http.Transport{
		Proxy:                 proxyFn,
		DialContext:           SafeDialContext(allowPrivate),
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          64,
		MaxIdleConnsPerHost:   16,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		ResponseHeaderTimeout: responseHeaderTimeout,
	}
}

// NewHTTPClient 创建带连接池与 SSRF 防护的 HTTP 客户端。
func NewHTTPClient(timeout time.Duration, allowPrivate bool, disableRedirects bool) *http.Client {
	cli := &http.Client{
		Timeout:   timeout,
		Transport: newTransport(allowPrivate, 0),
	}
	if disableRedirects {
		cli.CheckRedirect = func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}
	}
	return cli
}

// NewStreamingHTTPClient 创建适用于大文件流式下载/上传的 HTTP 客户端：
// 仅限制响应头超时（ResponseHeaderTimeout），避免长连接流式传输被 Client.Timeout 截断。
func NewStreamingHTTPClient(headerTimeout time.Duration, allowPrivate bool, disableRedirects bool) *http.Client {
	cli := &http.Client{
		Transport: newTransport(allowPrivate, headerTimeout),
	}
	if disableRedirects {
		cli.CheckRedirect = func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}
	}
	return cli
}

type clientCacheKey struct {
	timeout          time.Duration
	allowPrivate     bool
	disableRedirects bool
	streaming        bool
}

var (
	sharedMu      sync.RWMutex
	sharedClients = map[clientCacheKey]*http.Client{}
)

// SharedHTTPClient 返回按参数复用的池化 HTTP 客户端，避免每次调用泄漏连接池。
func SharedHTTPClient(timeout time.Duration, allowPrivate bool, disableRedirects bool) *http.Client {
	return getSharedClient(clientCacheKey{
		timeout:          timeout,
		allowPrivate:     allowPrivate,
		disableRedirects: disableRedirects,
		streaming:        false,
	})
}

// SharedStreamingHTTPClient 返回按参数复用的流式池化 HTTP 客户端。
func SharedStreamingHTTPClient(headerTimeout time.Duration, allowPrivate bool, disableRedirects bool) *http.Client {
	return getSharedClient(clientCacheKey{
		timeout:          headerTimeout,
		allowPrivate:     allowPrivate,
		disableRedirects: disableRedirects,
		streaming:        true,
	})
}

func getSharedClient(k clientCacheKey) *http.Client {
	sharedMu.RLock()
	cli, ok := sharedClients[k]
	sharedMu.RUnlock()
	if ok {
		return cli
	}
	sharedMu.Lock()
	defer sharedMu.Unlock()
	if cli, ok := sharedClients[k]; ok {
		return cli
	}
	if k.streaming {
		cli = NewStreamingHTTPClient(k.timeout, k.allowPrivate, k.disableRedirects)
	} else {
		cli = NewHTTPClient(k.timeout, k.allowPrivate, k.disableRedirects)
	}
	sharedClients[k] = cli
	return cli
}
