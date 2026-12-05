package shutdown

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestCoordinator_RegisterAndShutdown(t *testing.T) {
	c := NewCoordinator()
	
	var wg sync.WaitGroup
	var counter int32
	
	c.Register("callback1", func(ctx context.Context) error {
		wg.Add(1)
		defer wg.Done()
		atomic.AddInt32(&counter, 1)
		return nil
	})
	
	c.Register("callback2", func(ctx context.Context) error {
		wg.Add(1)
		defer wg.Done()
		atomic.AddInt32(&counter, 1)
		return nil
	})
	
	err := c.Shutdown(5 * time.Second)
	if err != nil {
		t.Errorf("Shutdown error: %v", err)
	}
	
	if atomic.LoadInt32(&counter) != 2 {
		t.Errorf("expected 2 callbacks executed, got %d", counter)
	}
}

func TestCoordinator_ShutdownTimeout(t *testing.T) {
	c := NewCoordinator()
	
	c.Register("slow", func(ctx context.Context) error {
		select {
		case <-time.After(2 * time.Second):
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	})
	
	err := c.Shutdown(100 * time.Millisecond)
	if err == nil {
		t.Error("expected timeout error")
	}
}

func TestCoordinator_ShutdownOnce(t *testing.T) {
	c := NewCoordinator()
	var count int32
	
	c.Register("once", func(ctx context.Context) error {
		atomic.AddInt32(&count, 1)
		return nil
	})
	
	c.Shutdown(1 * time.Second)
	c.Shutdown(1 * time.Second) // Second call should be no-op
	
	if atomic.LoadInt32(&count) != 1 {
		t.Errorf("expected 1 execution, got %d", count)
	}
}

func TestCoordinator_CallbackOrder(t *testing.T) {
	c := NewCoordinator()
	var order []string
	var mu sync.Mutex
	
	c.Register("first", func(ctx context.Context) error {
		mu.Lock()
		order = append(order, "first")
		mu.Unlock()
		return nil
	})
	
	c.Register("second", func(ctx context.Context) error {
		mu.Lock()
		order = append(order, "second")
		mu.Unlock()
		return nil
	})
	
	c.Shutdown(1 * time.Second)
	
	if len(order) != 2 || order[0] != "first" || order[1] != "second" {
		t.Errorf("expected [first second], got %v", order)
	}
}

func TestCoordinator_CallbackError(t *testing.T) {
	c := NewCoordinator()
	
	c.Register("ok", func(ctx context.Context) error {
		return nil
	})
	
	c.Register("fail", func(ctx context.Context) error {
		return context.DeadlineExceeded
	})
	
	err := c.Shutdown(1 * time.Second)
	if err == nil {
		t.Error("expected error from failed callback")
	}
}

func TestSignalShutdown(t *testing.T) {
	c := NewCoordinator()
	
	go func() {
		time.Sleep(50 * time.Millisecond)
		c.SignalShutdown()
	}()
	
	c.WaitForSignal()
	
	// If we get here, signal was received
}