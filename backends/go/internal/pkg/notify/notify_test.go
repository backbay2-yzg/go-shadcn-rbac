package notify

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRenderTemplateSinglePass(t *testing.T) {
	// Variable value containing another placeholder must NOT be expanded recursively
	out := RenderTemplate("Hi {{name}}, code={{code}}", map[string]string{
		"name": "{{code}}",
		"code": "123456",
	})
	if out != "Hi {{code}}, code=123456" {
		t.Fatalf("unexpected RenderTemplate output: %q", out)
	}
}

func TestSMTPHeaderInjectionAndEncoding(t *testing.T) {
	if _, err := Build("smtp", Config{
		Host: "smtp.example.com", Port: 587, From: "a@b.com\r\nBcc: evil@x.com",
	}); err == nil {
		t.Fatal("expected CRLF in From rejected at Build")
	}

	drv := SMTPDriver{cfg: Config{Host: "smtp.example.com", Port: 587, From: "noreply@example.com"}}
	if err := drv.Send(context.Background(), Message{
		Recipient: "u@example.com",
		Subject:   "Hello\r\nBcc: evil@example.com",
		Content:   "body",
	}); err == nil || !strings.Contains(err.Error(), "CR/LF") {
		t.Fatalf("expected CRLF rejection in Subject, got %v", err)
	}
	if err := drv.Send(context.Background(), Message{
		Recipient: "u@example.com\nX-Inject: 1",
		Subject:   "Hello",
		Content:   "body",
	}); err == nil {
		t.Fatal("expected LF rejection in Recipient")
	}

	enc := encodeHeaderSubject("验证码通知")
	if !strings.HasPrefix(enc, "=?UTF-8?b?") && !strings.HasPrefix(enc, "=?UTF-8?B?") {
		t.Fatalf("expected RFC 2047 encoded UTF-8 subject, got %q", enc)
	}
	if encodeHeaderSubject("ASCII Subject") != "ASCII Subject" {
		t.Fatal("ASCII subject should stay unchanged")
	}
}

func TestSMTPCtxCancellationOnHungServer(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		time.Sleep(5 * time.Second) // stall without SMTP banner
	}()
	tcpAddr := ln.Addr().(*net.TCPAddr)
	drv, err := Build("smtp", Config{
		Host:                 "127.0.0.1",
		Port:                 tcpAddr.Port,
		From:                 "noreply@example.com",
		AllowPrivateOutbound: true,
	})
	if err != nil {
		t.Fatalf("Build smtp: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	start := time.Now()
	if err := drv.Send(ctx, Message{Recipient: "a@example.com", Subject: "Hi", Content: "x"}); err == nil {
		t.Fatal("expected timeout error on hung SMTP server")
	}
	if time.Since(start) > 2*time.Second {
		t.Fatalf("SMTP Send did not respect ctx timeout: took %v", time.Since(start))
	}
}

func TestNotifySSRFBlockedAndWebhookSignature(t *testing.T) {
	var (
		gotSig  string
		gotBody map[string]any
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotSig = r.Header.Get("X-Notify-Signature")
		raw, _ := io.ReadAll(r.Body)
		gotBody = map[string]any{}
		_ = json.Unmarshal(raw, &gotBody)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	// Blocked when AllowPrivateOutbound=false
	if _, err := Build("aliyun", Config{Endpoint: srv.URL}); err == nil {
		t.Fatal("expected loopback webhook blocked when AllowPrivateOutbound=false")
	}
	if _, err := Build("smtp", Config{Host: "127.0.0.1", Port: 25, From: "a@b.com"}); err == nil {
		t.Fatal("expected loopback SMTP blocked when AllowPrivateOutbound=false")
	}
	if _, err := Build("twilio", Config{AccountSID: "AC1", AuthToken: "tok", From: "+1", Endpoint: "http://169.254.169.254/"}); err == nil {
		t.Fatal("expected IMDS Twilio endpoint blocked")
	}

	// Allowed when AllowPrivateOutbound=true; inherits channel SignName when Message.SignName is empty
	drv, err := Build("aliyun", Config{Endpoint: srv.URL, SignName: "ChanSign", AuthToken: "my-secret", AllowPrivateOutbound: true})
	if err != nil {
		t.Fatalf("Build aliyun: %v", err)
	}
	if err := drv.Send(context.Background(), Message{
		Recipient:          "+14155550100",
		Content:            "hi 123456",
		ProviderTemplateID: "SMS_10001",
		TemplateParams:     map[string]string{"code": "123456"},
	}); err != nil {
		t.Fatalf("Send aliyun: %v", err)
	}
	if len(gotSig) != 64 {
		t.Fatalf("expected 64-hex HMAC signature, got %q", gotSig)
	}
	if gotBody["signName"] != "ChanSign" || gotBody["templateId"] != "SMS_10001" {
		t.Fatalf("unexpected webhook payload: %+v", gotBody)
	}
	params, ok := gotBody["templateParams"].(map[string]any)
	if !ok || params["code"] != "123456" {
		t.Fatalf("expected templateParams forwarded, got %+v", gotBody["templateParams"])
	}

	// Message.SignName overrides channel SignName
	if err := drv.Send(context.Background(), Message{
		Recipient:          "+14155550100",
		Content:            "hi",
		SignName:           "TplSign",
		ProviderTemplateID: "SMS_20002",
	}); err != nil {
		t.Fatalf("Send aliyun override: %v", err)
	}
	if gotBody["signName"] != "TplSign" || gotBody["templateId"] != "SMS_20002" {
		t.Fatalf("expected template signName override, got %+v", gotBody)
	}
}

func TestSMTPEnvelopeAddressParsingAndDateHeader(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	var (
		gotMailFrom string
		gotRcptTo   string
		gotData     strings.Builder
	)
	doneSrv := make(chan struct{})
	go func() {
		defer close(doneSrv)
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		rw := bufio.NewReadWriter(bufio.NewReader(conn), bufio.NewWriter(conn))
		writeLine := func(s string) {
			_, _ = rw.WriteString(s + "\r\n")
			_ = rw.Flush()
		}
		writeLine("220 localhost ESMTP")
		inData := false
		for {
			line, err := rw.ReadString('\n')
			if err != nil {
				return
			}
			trimmed := strings.TrimRight(line, "\r\n")
			if inData {
				if trimmed == "." {
					inData = false
					writeLine("250 OK")
					continue
				}
				gotData.WriteString(line)
				continue
			}
			upper := strings.ToUpper(trimmed)
			switch {
			case strings.HasPrefix(upper, "EHLO"), strings.HasPrefix(upper, "HELO"):
				writeLine("250-localhost")
				writeLine("250 SIZE 10485760")
			case strings.HasPrefix(upper, "MAIL FROM:"):
				gotMailFrom = trimmed
				writeLine("250 OK")
			case strings.HasPrefix(upper, "RCPT TO:"):
				gotRcptTo = trimmed
				writeLine("250 OK")
			case upper == "DATA":
				inData = true
				writeLine("354 Start mail input")
			case upper == "QUIT":
				writeLine("221 Bye")
				return
			default:
				writeLine("250 OK")
			}
		}
	}()

	tcpAddr := ln.Addr().(*net.TCPAddr)
	drv, err := Build("smtp", Config{
		Host:                 "127.0.0.1",
		Port:                 tcpAddr.Port,
		From:                 "RBAC Admin <noreply@example.com>",
		AllowPrivateOutbound: true,
	})
	if err != nil {
		t.Fatalf("Build smtp with display name: %v", err)
	}
	if err := drv.Send(context.Background(), Message{
		Recipient: "Alice <alice@example.com>",
		Subject:   "Hello",
		Content:   "Welcome!",
	}); err != nil {
		t.Fatalf("SMTP Send: %v", err)
	}
	<-doneSrv
	if !strings.Contains(gotMailFrom, "<noreply@example.com>") {
		t.Fatalf("expected bare address in MAIL FROM, got %q", gotMailFrom)
	}
	if !strings.Contains(gotRcptTo, "<alice@example.com>") {
		t.Fatalf("expected bare address in RCPT TO, got %q", gotRcptTo)
	}
	if !strings.Contains(gotData.String(), "Date: ") {
		t.Fatalf("expected RFC 5322 Date header in DATA, got:\n%s", gotData.String())
	}
}
