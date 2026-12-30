package events

import (
	"errors"
	"testing"
	"time"
)

func TestHubCoalescesAndIsolatesUsers(t *testing.T) {
	t.Parallel()
	hub := NewHub(2)
	userOne, unsubscribeOne, err := hub.Subscribe(1)
	if err != nil {
		t.Fatal(err)
	}
	defer unsubscribeOne()
	userTwo, unsubscribeTwo, err := hub.Subscribe(2)
	if err != nil {
		t.Fatal(err)
	}
	defer unsubscribeTwo()

	hub.Notify(1)
	hub.Notify(1)
	select {
	case <-userOne:
	case <-time.After(time.Second):
		t.Fatal("user one was not notified")
	}
	select {
	case <-userOne:
		t.Fatal("duplicate wake-up was not coalesced")
	default:
	}
	select {
	case <-userTwo:
		t.Fatal("notification leaked to another user")
	default:
	}

	hub.Close()
	select {
	case _, ok := <-userOne:
		if ok {
			t.Fatal("closed hub left subscription open")
		}
	case <-time.After(time.Second):
		t.Fatal("subscription was not closed")
	}
}

func TestHubEnforcesPerUserConnectionLimit(t *testing.T) {
	t.Parallel()
	hub := NewHub(1)
	_, unsubscribe, err := hub.Subscribe(7)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := hub.Subscribe(7); !errors.Is(err, ErrTooManyConnections) {
		t.Fatalf("second subscription error = %v", err)
	}
	if _, otherUnsubscribe, err := hub.Subscribe(8); err != nil {
		t.Fatalf("another user was limited: %v", err)
	} else {
		otherUnsubscribe()
	}
	unsubscribe()
	if _, replacementUnsubscribe, err := hub.Subscribe(7); err != nil {
		t.Fatalf("subscription slot was not released: %v", err)
	} else {
		replacementUnsubscribe()
	}
}
