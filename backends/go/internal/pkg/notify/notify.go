package notify

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"net/url"
	"strconv"
	"strings"
	"time"

	"rbac/server/internal/pkg/netguard"
	"rbac/server/internal/pkg/strx"
)

// Message 一次通知发送的统一载荷。
type Message struct {
	ChannelType        string
	Recipient          string
	Subject            string
	Content            string
	SignName           string
	ProviderTemplateID string
	TemplateParams     map[string]string
}

// Config 渠道连接配置（序列化为 JSON 后加密存储于 sys_notify_channel.config_json）。
type Config struct {
	Host                 string `json:"host,omitempty"`
	Port                 int    `json:"port,omitempty"`
	Username             string `json:"username,omitempty"`
	Password             string `json:"password,omitempty"`
	From                 string `json:"from,omitempty"`
	AccountSID           string `json:"accountSid,omitempty"`
	AuthToken            string `json:"authToken,omitempty"`
	Endpoint             string `json:"endpoint,omitempty"`
	SignName             string `json:"signName,omitempty"`
	AllowPrivateOutbound bool   `json:"-"`
}

// Driver 通知渠道驱动接口。
type Driver interface {
	Send(ctx context.Context, msg Message) error
}

// RenderTemplate 单遍替换模板中的 {{key}} 变量占位符（确定性顺序且防变量值二次展开）。
func RenderTemplate(tpl string, vars map[string]string) string {
	if len(vars) == 0 || tpl == "" {
		return tpl
	}
	pairs := make([]string, 0, len(vars)*2)
	for k, v := range vars {
		pairs = append(pairs, "{{"+k+"}}", v)
	}
	return strings.NewReplacer(pairs...).Replace(tpl)
}

func hasHeaderInjection(s string) bool {
	return strings.ContainsAny(s, "\r\n\x00")
}

func encodeHeaderSubject(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return mime.BEncoding.Encode("UTF-8", s)
		}
	}
	return s
}

// Build 根据驱动名称与配置构建对应的发送驱动。
func Build(driver string, cfg Config) (Driver, error) {
	switch driver {
	case "", "console":
		return ConsoleDriver{}, nil
	case "smtp":
		if cfg.Host == "" || cfg.Port <= 0 || cfg.Port > 65535 || cfg.From == "" {
			return nil, fmt.Errorf("smtp driver requires valid host, port (1-65535), and from")
		}
		if hasHeaderInjection(cfg.From) {
			return nil, fmt.Errorf("smtp from address contains invalid control characters")
		}
		if addr, err := mail.ParseAddress(cfg.From); err != nil || strings.TrimSpace(addr.Address) == "" {
			return nil, fmt.Errorf("invalid smtp from address: %w", err)
		}
		if err := netguard.ValidateHost(cfg.Host, cfg.AllowPrivateOutbound); err != nil {
			return nil, fmt.Errorf("smtp host blocked: %w", err)
		}
		return SMTPDriver{cfg: cfg}, nil
	case "twilio":
		if cfg.AccountSID == "" || cfg.AuthToken == "" || cfg.From == "" {
			return nil, fmt.Errorf("twilio driver requires accountSid, authToken, and from")
		}
		if cfg.Endpoint != "" {
			if _, err := netguard.ValidateURL(cfg.Endpoint, cfg.AllowPrivateOutbound); err != nil {
				return nil, fmt.Errorf("twilio endpoint blocked: %w", err)
			}
		}
		return TwilioDriver{cfg: cfg}, nil
	case "aliyun", "tencent":
		if cfg.Endpoint == "" {
			return nil, fmt.Errorf("%s driver requires gateway endpoint URL", driver)
		}
		if _, err := netguard.ValidateURL(cfg.Endpoint, cfg.AllowPrivateOutbound); err != nil {
			return nil, fmt.Errorf("%s endpoint blocked: %w", driver, err)
		}
		return WebhookSMSDriver{driver: driver, cfg: cfg}, nil
	default:
		return nil, fmt.Errorf("unsupported notify driver: %s", driver)
	}
}

// ConsoleDriver 零外部依赖驱动：写入结构化日志（开发与测试默认）。
type ConsoleDriver struct{}

func (ConsoleDriver) Send(_ context.Context, msg Message) error {
	slog.Info("notify.console",
		"channelType", msg.ChannelType,
		"recipient", msg.Recipient,
		"subject", msg.Subject,
		"signName", msg.SignName,
		"providerTemplateId", msg.ProviderTemplateID,
		"content", msg.Content,
	)
	return nil
}

// SMTPDriver 标准库 net/smtp 邮件驱动（含 CRLF 防注入、RFC 2047 编码、SSRF 防护与超时控制）。
type SMTPDriver struct{ cfg Config }

func (d SMTPDriver) Send(ctx context.Context, msg Message) error {
	if hasHeaderInjection(d.cfg.From) || hasHeaderInjection(msg.Recipient) || hasHeaderInjection(msg.Subject) {
		return fmt.Errorf("smtp header contains forbidden CR/LF/NUL characters")
	}
	if strings.TrimSpace(msg.Recipient) == "" {
		return fmt.Errorf("smtp recipient is required")
	}
	fromAddr, err := mail.ParseAddress(d.cfg.From)
	if err != nil || strings.TrimSpace(fromAddr.Address) == "" {
		return fmt.Errorf("invalid smtp from address: %w", err)
	}
	rcptAddr, err := mail.ParseAddress(msg.Recipient)
	if err != nil || strings.TrimSpace(rcptAddr.Address) == "" {
		return fmt.Errorf("invalid smtp recipient address: %w", err)
	}
	if err := netguard.ValidateHost(d.cfg.Host, d.cfg.AllowPrivateOutbound); err != nil {
		return fmt.Errorf("smtp host blocked: %w", err)
	}

	host := strings.Trim(strings.TrimSpace(d.cfg.Host), "[]")
	addr := net.JoinHostPort(host, strconv.Itoa(d.cfg.Port))
	dialCtx, cancelDial := context.WithTimeout(ctx, 10*time.Second)
	defer cancelDial()

	rawConn, err := netguard.SafeDialContext(d.cfg.AllowPrivateOutbound)(dialCtx, "tcp", addr)
	if err != nil {
		return err
	}
	defer rawConn.Close()

	deadline := time.Now().Add(20 * time.Second)
	if dCtx, ok := ctx.Deadline(); ok && dCtx.Before(deadline) {
		deadline = dCtx
	}
	_ = rawConn.SetDeadline(deadline)

	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			_ = rawConn.Close()
		case <-done:
		}
	}()

	var conn net.Conn = rawConn
	tlsCfg := &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
	if d.cfg.Port == 465 {
		tlsConn := tls.Client(rawConn, tlsCfg)
		if err := tlsConn.HandshakeContext(ctx); err != nil {
			return err
		}
		conn = tlsConn
	}

	cli, err := smtp.NewClient(conn, host)
	if err != nil {
		return err
	}
	defer cli.Close()

	if d.cfg.Port != 465 {
		if ok, _ := cli.Extension("STARTTLS"); ok {
			if err := cli.StartTLS(tlsCfg); err != nil {
				return err
			}
		}
	}
	if d.cfg.Username != "" {
		auth := smtp.PlainAuth("", d.cfg.Username, d.cfg.Password, host)
		if err := cli.Auth(auth); err != nil {
			return err
		}
	}
	if err := cli.Mail(fromAddr.Address); err != nil {
		return err
	}
	if err := cli.Rcpt(rcptAddr.Address); err != nil {
		return err
	}
	w, err := cli.Data()
	if err != nil {
		return err
	}
	body := fmt.Sprintf("Date: %s\r\nFrom: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n%s",
		time.Now().UTC().Format(time.RFC1123Z), d.cfg.From, msg.Recipient, encodeHeaderSubject(msg.Subject), msg.Content)
	if _, err := io.WriteString(w, body); err != nil {
		_ = w.Close()
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return cli.Quit()
}

// TwilioDriver 零依赖 Twilio SMS REST API 驱动（海外短信首选）。
type TwilioDriver struct{ cfg Config }

func (d TwilioDriver) Send(ctx context.Context, msg Message) error {
	endpoint := d.cfg.Endpoint
	if endpoint == "" {
		endpoint = fmt.Sprintf("https://api.twilio.com/2010-04-01/Accounts/%s/Messages.json", url.PathEscape(d.cfg.AccountSID))
	}
	if _, err := netguard.ValidateURL(endpoint, d.cfg.AllowPrivateOutbound); err != nil {
		return fmt.Errorf("twilio endpoint blocked: %w", err)
	}
	form := url.Values{}
	form.Set("To", msg.Recipient)
	form.Set("From", d.cfg.From)
	form.Set("Body", msg.Content)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.SetBasicAuth(d.cfg.AccountSID, d.cfg.AuthToken)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	client := netguard.SharedHTTPClient(10*time.Second, d.cfg.AllowPrivateOutbound, true)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("twilio http %d: %s", resp.StatusCode, strx.TruncateUTF8(strings.TrimSpace(string(b)), 256))
	}
	return nil
}

// WebhookSMSDriver 适用于阿里云/腾讯云或企业内部短信网关的通用签名 HTTP 驱动。
type WebhookSMSDriver struct {
	driver string
	cfg    Config
}

func (d WebhookSMSDriver) Send(ctx context.Context, msg Message) error {
	if _, err := netguard.ValidateURL(d.cfg.Endpoint, d.cfg.AllowPrivateOutbound); err != nil {
		return fmt.Errorf("%s endpoint blocked: %w", d.driver, err)
	}
	signName := strings.TrimSpace(msg.SignName)
	if signName == "" {
		signName = strings.TrimSpace(d.cfg.SignName)
	}
	body := map[string]any{
		"driver":    d.driver,
		"signName":  signName,
		"recipient": msg.Recipient,
		"content":   msg.Content,
	}
	if tplID := strings.TrimSpace(msg.ProviderTemplateID); tplID != "" {
		body["templateId"] = tplID
	}
	if len(msg.TemplateParams) > 0 {
		body["templateParams"] = msg.TemplateParams
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.cfg.Endpoint, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if d.cfg.AuthToken != "" {
		mac := hmac.New(sha256.New, []byte(d.cfg.AuthToken))
		mac.Write(payload)
		req.Header.Set("X-Notify-Signature", hex.EncodeToString(mac.Sum(nil)))
	}
	client := netguard.SharedHTTPClient(10*time.Second, d.cfg.AllowPrivateOutbound, true)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("%s gateway http %d: %s", d.driver, resp.StatusCode, strx.TruncateUTF8(strings.TrimSpace(string(b)), 256))
	}
	return nil
}
