package sse

import (
	"errors"
	"testing"
	"time"
)

func TestHubLimitsIndexingAndClose(t *testing.T) {
	h := NewHubWithLimits(2, 3)

	ch1, unsub1, err := h.SubscribeWithLimit(1, 10, 100)
	if err != nil {
		t.Fatalf("sub1: %v", err)
	}
	ch2, unsub2, err := h.SubscribeWithLimit(1, 10, 101)
	if err != nil {
		t.Fatalf("sub2: %v", err)
	}
	// Exceeds per-user limit (2)
	if _, _, err := h.SubscribeWithLimit(1, 10, 102); !errors.Is(err, ErrTooManyConnections) {
		t.Fatalf("expected ErrTooManyConnections for per-user cap, got %v", err)
	}
	// Another user succeeds up to global cap (3)
	ch3, unsub3, err := h.SubscribeWithLimit(1, 20, 200)
	if err != nil {
		t.Fatalf("sub3: %v", err)
	}
	if _, _, err := h.SubscribeWithLimit(2, 30, 300); !errors.Is(err, ErrTooManyConnections) {
		t.Fatalf("expected ErrTooManyConnections for global cap, got %v", err)
	}

	h.PublishUser(1, 10, Event{Type: "msg", Payload: "hi"})
	select {
	case ev := <-ch1:
		if ev.Type != "msg" {
			t.Fatalf("unexpected ev: %+v", ev)
		}
	case <-time.After(time.Second):
		t.Fatal("ch1 did not receive event")
	}
	select {
	case <-ch2:
	case <-time.After(time.Second):
		t.Fatal("ch2 did not receive event")
	}
	select {
	case ev := <-ch3:
		t.Fatalf("ch3 should not receive user 10 event: %+v", ev)
	default:
	}

	unsub1()
	unsub1() // idempotent
	if h.Len() != 2 {
		t.Fatalf("Len after unsub1 = %d, want 2", h.Len())
	}

	h.Close()
	select {
	case <-h.Done():
	default:
		t.Fatal("Done() channel should be closed after Close()")
	}
	if h.Len() != 0 {
		t.Fatalf("Len after Close = %d, want 0", h.Len())
	}
	if _, _, err := h.SubscribeWithLimit(1, 10, 103); !errors.Is(err, ErrHubClosed) {
		t.Fatalf("expected ErrHubClosed after Close, got %v", err)
	}
	unsub2()
	unsub3()

	// Nil receiver safety
	var nilHub *Hub
	nilCh, noop := nilHub.Subscribe(1, 1, 1)
	noop()
	if _, ok := <-nilCh; ok {
		t.Fatal("nil hub Subscribe should return a pre-closed channel")
	}
	select {
	case <-nilHub.Done():
	default:
		t.Fatal("nil hub Done() should be closed")
	}
}

func TestHubChannelClosedOnEvictCloseAndCapExceeded(t *testing.T) {
	h := NewHubWithLimits(1, 2)

	ch1, unsub1 := h.Subscribe(1, 10, 100)
	defer unsub1()
	// Second subscribe for same user evicts ch1 and must close ch1
	ch2, unsub2 := h.Subscribe(1, 10, 101)
	defer unsub2()
	if _, ok := <-ch1; ok {
		t.Fatal("evicted subscriber channel should be closed")
	}

	// Fill global cap (2), third subscribe returns pre-closed channel
	ch3, unsub3 := h.Subscribe(1, 20, 200)
	defer unsub3()
	chOver, noopOver := h.Subscribe(1, 30, 300)
	defer noopOver()
	if _, ok := <-chOver; ok {
		t.Fatal("global-cap-exceeded Subscribe should return pre-closed channel")
	}

	// Close() closes remaining subscriber channels
	h.Close()
	if _, ok := <-ch2; ok {
		t.Fatal("ch2 should be closed after Hub.Close()")
	}
	if _, ok := <-ch3; ok {
		t.Fatal("ch3 should be closed after Hub.Close()")
	}
	chClosed, noopClosed := h.Subscribe(1, 40, 400)
	defer noopClosed()
	if _, ok := <-chClosed; ok {
		t.Fatal("closed hub Subscribe should return pre-closed channel")
	}
}
