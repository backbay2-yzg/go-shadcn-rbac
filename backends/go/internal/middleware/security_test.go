package middleware

import "testing"

func TestMatchIPList(t *testing.T) {
	list := "10.0.0.5, 192.168.1.0/24\n2001:db8::1"
	if !MatchIPList("10.0.0.5", list) {
		t.Fatal("exact ipv4 should match")
	}
	if !MatchIPList("192.168.1.42", list) {
		t.Fatal("cidr ipv4 should match")
	}
	if !MatchIPList("2001:db8::1", list) {
		t.Fatal("exact ipv6 should match")
	}
	if MatchIPList("192.168.2.1", list) {
		t.Fatal("outside cidr should not match")
	}
	if MatchIPList("not-an-ip", list) {
		t.Fatal("invalid ip should not match")
	}
	// IPv4-mapped IPv6 and Zone ID normalization
	if !MatchIPList("::ffff:10.0.0.5", list) {
		t.Fatal("IPv4-mapped IPv6 should match IPv4 entry")
	}
	if !MatchIPList("::ffff:192.168.1.42", list) {
		t.Fatal("IPv4-mapped IPv6 should match IPv4 CIDR")
	}
	if !MatchIPList("2001:db8::1%eth0", list) {
		t.Fatal("IPv6 with zone ID should match after stripping zone")
	}
}

func TestRateLimitKeySubject(t *testing.T) {
	if got := rateLimitKeySubject("::ffff:203.0.113.7"); got != "203.0.113.7" {
		t.Fatalf("expected unmapped IPv4, got %q", got)
	}
	s1 := rateLimitKeySubject("2001:db8:abcd:1::1")
	s2 := rateLimitKeySubject("2001:db8:abcd:1::beef")
	if s1 != "2001:db8:abcd:1::/64" || s1 != s2 {
		t.Fatalf("expected IPv6 bucketed by /64, got %q vs %q", s1, s2)
	}
	if got := rateLimitKeySubject("fe80::1%eth0"); got != "fe80::/64" {
		t.Fatalf("expected zone stripped and /64 bucketed, got %q", got)
	}
}
