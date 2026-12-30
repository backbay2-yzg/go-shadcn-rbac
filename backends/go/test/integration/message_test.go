package integration

import (
	"bufio"
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"rbac/server/internal/config"
)

func TestMessageCenterAndSSE(t *testing.T) {
	freshDB(t)

	// 1. 默认关闭时返回 40400
	srvOff := newServerWith(t, func(cfg *config.Config) {
		cfg.Tenant.Enabled = false
	})
	cOff := newClient(t, srvOff)
	cOff.login("", "admin", "admin123")
	cOff.fail("GET", "/message/inbox", nil, 404, 40400)
	cOff.fail("GET", "/message/inbox/unread-count", nil, 404, 40400)

	// 2. 开启 message + notice 后全链路测试
	srv := newServerWith(t, func(cfg *config.Config) {
		cfg.Tenant.Enabled = false
		cfg.Features["message"] = true
		cfg.Features["notice"] = true
	})
	admin := newClient(t, srv)
	admin.login("", "admin", "admin123")

	// 创建一个无收件箱列表权限的普通用户 bobmsg
	var bob idResult
	admin.ok("POST", "/system/users", map[string]any{
		"username": "bobmsg", "password": "Password1", "nickname": "Bob", "status": 1, "roleIds": []string{},
	}, &bob)

	bobClient := newClient(t, srv)
	bobClient.login("", "bobmsg", "Password1")

	// 无 message:inbox:list 权限时：4 个收件箱读/未读/已读接口均返回 40300，仅 /message/stream 允许连接（接收 kick/notice）
	bobClient.fail("GET", "/message/inbox", nil, 403, 40300)
	bobClient.fail("GET", "/message/inbox/unread-count", nil, 403, 40300)
	bobClient.fail("POST", "/message/inbox/read-all", nil, 403, 40300)
	bobClient.fail("PUT", "/message/inbox/1/read", nil, 403, 40300)

	// 建立 Bob 的 SSE 流连接
	sseCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(sseCtx, http.MethodGet, srv.URL+"/api/v1/message/stream", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+bobClient.token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(resp.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("unexpected SSE response: status=%d ct=%s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}

	events := make(chan string, 16)
	streamDone := make(chan struct{})
	go func() {
		defer close(streamDone)
		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			line := sc.Text()
			if strings.HasPrefix(line, "event: ") {
				events <- strings.TrimPrefix(line, "event: ")
			}
		}
	}()

	waitEvent := func(want string) {
		t.Helper()
		deadline := time.After(3 * time.Second)
		for {
			select {
			case ev := <-events:
				if ev == want {
					return
				}
			case <-deadline:
				t.Fatalf("timed out waiting for SSE event %q", want)
			}
		}
	}

	waitEvent("connected")

	// 3. 管理员向 Bob 发送站内信 -> Bob 实时收到 message 事件，且 /unread-count 变为 1
	var sendRes struct {
		Count int `json:"count"`
	}
	admin.ok("POST", "/message/inbox", map[string]any{
		"userIds":  []string{bob.ID},
		"category": "system",
		"title":    "Welcome Bob",
		"content":  "Hello from admin",
	}, &sendRes)
	if sendRes.Count != 1 {
		t.Fatalf("expected count=1, got %d", sendRes.Count)
	}
	waitEvent("message")

	// 授予 Bob message:inbox:list (5200) 权限后，4 个收件箱接口均可正常访问
	var inboxRole idResult
	admin.ok("POST", "/system/roles", map[string]any{"code": "inbox_reader", "name": "Inbox Reader", "status": 1}, &inboxRole)
	admin.ok("PUT", "/system/roles/"+inboxRole.ID+"/permissions", map[string]any{"permissionIds": []string{"5000", "5200"}}, nil)
	admin.ok("POST", "/system/roles/"+inboxRole.ID+"/users", map[string]any{"ids": []string{bob.ID}}, nil)

	var uc struct {
		UnreadCount int `json:"unreadCount"`
	}
	bobClient.ok("GET", "/message/inbox/unread-count", nil, &uc)
	if uc.UnreadCount != 1 {
		t.Fatalf("expected unreadCount=1, got %d", uc.UnreadCount)
	}

	// 4. Bob 查询收件箱，未读数为 1 -> 标为已读 -> 未读数归 0
	var inbox struct {
		Items []struct {
			ID    string `json:"id"`
			Title string `json:"title"`
			Read  bool   `json:"read"`
		} `json:"items"`
		Total       int `json:"total"`
		UnreadCount int `json:"unreadCount"`
	}
	bobClient.ok("GET", "/message/inbox?unreadOnly=true", nil, &inbox)
	if inbox.Total != 1 || inbox.UnreadCount != 1 || inbox.Items[0].Read {
		t.Fatalf("unexpected inbox: %+v", inbox)
	}
	bobClient.ok("PUT", "/message/inbox/"+inbox.Items[0].ID+"/read", nil, nil)
	bobClient.ok("GET", "/message/inbox", nil, &inbox)
	if inbox.UnreadCount != 0 || !inbox.Items[0].Read {
		t.Fatalf("expected read=true unreadCount=0, got %+v", inbox)
	}

	// 再发一条后测试全部已读
	admin.ok("POST", "/message/inbox", map[string]any{
		"userIds":  []string{bob.ID},
		"category": "security",
		"title":    "Second",
		"content":  "Second body",
	}, nil)
	bobClient.ok("POST", "/message/inbox/read-all", nil, nil)
	bobClient.ok("GET", "/message/inbox/unread-count", nil, &uc)
	if uc.UnreadCount != 0 {
		t.Fatalf("expected unreadCount=0 after read-all, got %d", uc.UnreadCount)
	}

	// 5. 发布公告触发 SSE notice 事件
	admin.ok("POST", "/message/notices", map[string]any{
		"title":      "Live Maintenance",
		"noticeType": "announcement",
		"content":    "Planned upgrade",
		"status":     1,
	}, nil)
	waitEvent("notice")

	// 6. 管理员强退 Bob 会话触发 SSE kick 事件，且服务端主动关闭 SSE 流
	var sessions struct {
		Items []struct {
			ID       string `json:"id"`
			Username string `json:"username"`
		} `json:"items"`
	}
	admin.ok("GET", "/monitor/online-sessions?username=bobmsg", nil, &sessions)
	if len(sessions.Items) == 0 {
		t.Fatal("expected bob session")
	}
	admin.ok("DELETE", "/monitor/online-sessions/"+sessions.Items[0].ID, nil, nil)
	waitEvent("kick")
	select {
	case <-streamDone:
	case <-time.After(2 * time.Second):
		t.Fatal("expected SSE stream to close after kick event")
	}
}
