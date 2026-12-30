package sse

import (
	"errors"
	"sync"
	"time"

	"rbac/server/internal/pkg/types"
)

const (
	defaultMaxPerUser = 10
	defaultMaxGlobal  = 2000
)

var (
	// ErrTooManyConnections 当前用户或全局 SSE 连接数达到上限。
	ErrTooManyConnections = errors.New("too many SSE connections")
	// ErrHubClosed SSE 中枢正在关闭或已关闭。
	ErrHubClosed = errors.New("SSE hub is closed")

	closedDone = func() <-chan struct{} {
		ch := make(chan struct{})
		close(ch)
		return ch
	}()

	closedEventCh = func() <-chan Event {
		ch := make(chan Event)
		close(ch)
		return ch
	}()
)

// Event SSE 推送给在线客户端的结构化事件。
type Event struct {
	Type      string    `json:"type"`
	Payload   any       `json:"payload,omitempty"`
	Timestamp time.Time `json:"timestamp"`
}

type userKey struct {
	tenantID types.ID
	userID   types.ID
}

type subscriber struct {
	seq       uint64
	tenantID  types.ID
	userID    types.ID
	sessionID types.ID
	ch        chan Event
}

// Hub 线程安全的进程内 SSE 推送中枢：
// 按 tenantID / userID 建立二级索引，支持每用户与全局连接数上限及优雅停机广播。
type Hub struct {
	mu         sync.RWMutex
	maxPerUser int
	maxGlobal  int
	nextSeq    uint64
	subs       map[*subscriber]struct{}
	byTenant   map[types.ID]map[*subscriber]struct{}
	byUser     map[userKey]map[*subscriber]struct{}
	done       chan struct{}
	closed     bool
	closeOnce  sync.Once
}

func NewHub() *Hub {
	return NewHubWithLimits(defaultMaxPerUser, defaultMaxGlobal)
}

func NewHubWithLimits(maxPerUser, maxGlobal int) *Hub {
	if maxPerUser <= 0 {
		maxPerUser = defaultMaxPerUser
	}
	if maxGlobal <= 0 {
		maxGlobal = defaultMaxGlobal
	}
	return &Hub{
		maxPerUser: maxPerUser,
		maxGlobal:  maxGlobal,
		subs:       make(map[*subscriber]struct{}),
		byTenant:   make(map[types.ID]map[*subscriber]struct{}),
		byUser:     make(map[userKey]map[*subscriber]struct{}),
		done:       make(chan struct{}),
	}
}

// Done 返回在 Close() 调用时关闭的信号通道，供 SSE 流处理循环感知服务停机。
func (h *Hub) Done() <-chan struct{} {
	if h == nil {
		return closedDone
	}
	return h.done
}

// Close 广播停机信号、关闭全部在线订阅通道并清空注册表，避免 SSE 长连接阻塞 HTTP 服务优雅停机。
func (h *Hub) Close() {
	if h == nil {
		return
	}
	h.closeOnce.Do(func() {
		h.mu.Lock()
		h.closed = true
		for sub := range h.subs {
			close(sub.ch)
		}
		clear(h.subs)
		clear(h.byTenant)
		clear(h.byUser)
		close(h.done)
		h.mu.Unlock()
	})
}

// Len 返回当前活跃订阅总数。
func (h *Hub) Len() int {
	if h == nil {
		return 0
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.subs)
}

// SubscribeWithLimit 注册一个会话订阅并严格校验每用户与全局连接数上限。
func (h *Hub) SubscribeWithLimit(tenantID, userID, sessionID types.ID) (<-chan Event, func(), error) {
	if h == nil {
		return nil, func() {}, ErrHubClosed
	}
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return nil, func() {}, ErrHubClosed
	}
	uk := userKey{tenantID: tenantID, userID: userID}
	if len(h.subs) >= h.maxGlobal || len(h.byUser[uk]) >= h.maxPerUser {
		h.mu.Unlock()
		return nil, func() {}, ErrTooManyConnections
	}
	sub := h.addLocked(tenantID, userID, sessionID)
	h.mu.Unlock()

	var once sync.Once
	return sub.ch, func() {
		once.Do(func() {
			h.mu.Lock()
			h.removeLocked(sub)
			h.mu.Unlock()
		})
	}, nil
}

// Subscribe 注册一个会话订阅（兼容接口；若超过每用户上限将淘汰并关闭该用户最早的订阅以保证内存有界）。
// 若 Hub 为 nil、已关闭或全局连接已满，返回已关闭通道避免调用方永久挂起。
func (h *Hub) Subscribe(tenantID, userID, sessionID types.ID) (<-chan Event, func()) {
	if h == nil {
		return closedEventCh, func() {}
	}
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return closedEventCh, func() {}
	}
	uk := userKey{tenantID: tenantID, userID: userID}
	if len(h.byUser[uk]) >= h.maxPerUser {
		h.evictOldestLocked(h.byUser[uk])
	}
	if len(h.subs) >= h.maxGlobal {
		h.mu.Unlock()
		return closedEventCh, func() {}
	}
	sub := h.addLocked(tenantID, userID, sessionID)
	h.mu.Unlock()

	var once sync.Once
	return sub.ch, func() {
		once.Do(func() {
			h.mu.Lock()
			h.removeLocked(sub)
			h.mu.Unlock()
		})
	}
}

func (h *Hub) addLocked(tenantID, userID, sessionID types.ID) *subscriber {
	h.nextSeq++
	sub := &subscriber{
		seq:       h.nextSeq,
		tenantID:  tenantID,
		userID:    userID,
		sessionID: sessionID,
		ch:        make(chan Event, 32),
	}
	h.subs[sub] = struct{}{}
	if h.byTenant[tenantID] == nil {
		h.byTenant[tenantID] = make(map[*subscriber]struct{})
	}
	h.byTenant[tenantID][sub] = struct{}{}
	uk := userKey{tenantID: tenantID, userID: userID}
	if h.byUser[uk] == nil {
		h.byUser[uk] = make(map[*subscriber]struct{})
	}
	h.byUser[uk][sub] = struct{}{}
	return sub
}

func (h *Hub) removeLocked(sub *subscriber) {
	if _, ok := h.subs[sub]; !ok {
		return
	}
	delete(h.subs, sub)
	if m := h.byTenant[sub.tenantID]; m != nil {
		delete(m, sub)
		if len(m) == 0 {
			delete(h.byTenant, sub.tenantID)
		}
	}
	uk := userKey{tenantID: sub.tenantID, userID: sub.userID}
	if m := h.byUser[uk]; m != nil {
		delete(m, sub)
		if len(m) == 0 {
			delete(h.byUser, uk)
		}
	}
	close(sub.ch)
}

func (h *Hub) evictOldestLocked(set map[*subscriber]struct{}) {
	var oldest *subscriber
	for s := range set {
		if oldest == nil || s.seq < oldest.seq {
			oldest = s
		}
	}
	if oldest != nil {
		h.removeLocked(oldest)
	}
}

func (h *Hub) send(sub *subscriber, ev Event) {
	if ev.Timestamp.IsZero() {
		ev.Timestamp = time.Now().UTC()
	}
	select {
	case sub.ch <- ev:
	default:
		// 通道满时跳过，确保业务写接口不被慢客户端阻塞
	}
}

// PublishUser 向指定租户下的指定用户推送事件（O(该用户连接数)）。
func (h *Hub) PublishUser(tenantID, userID types.ID, ev Event) {
	if h == nil {
		return
	}
	if ev.Timestamp.IsZero() {
		ev.Timestamp = time.Now().UTC()
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	for sub := range h.byUser[userKey{tenantID: tenantID, userID: userID}] {
		h.send(sub, ev)
	}
}

// PublishTenant 向指定租户下的所有在线用户广播事件（如发布公告）。
func (h *Hub) PublishTenant(tenantID types.ID, ev Event) {
	if h == nil {
		return
	}
	if ev.Timestamp.IsZero() {
		ev.Timestamp = time.Now().UTC()
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	for sub := range h.byTenant[tenantID] {
		h.send(sub, ev)
	}
}

// PublishSession 向指定会话推送事件（如强制下线通知）。
func (h *Hub) PublishSession(tenantID, sessionID types.ID, ev Event) {
	if h == nil {
		return
	}
	if ev.Timestamp.IsZero() {
		ev.Timestamp = time.Now().UTC()
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	for sub := range h.byTenant[tenantID] {
		if sub.sessionID == sessionID {
			h.send(sub, ev)
		}
	}
}
