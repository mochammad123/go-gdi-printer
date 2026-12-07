package shutdown

import (
	"context"
	"log"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"
)

// ShutdownFunc is a function that performs cleanup during shutdown
type ShutdownFunc func(ctx context.Context) error

// Coordinator manages graceful shutdown
type Coordinator struct {
	mu       sync.Mutex
	callbacks []namedCallback
	sigChan  chan os.Signal
	shutdownOnce sync.Once
}

type namedCallback struct {
	name string
	fn   ShutdownFunc
}

// NewCoordinator creates a new shutdown coordinator
func NewCoordinator() *Coordinator {
	return &Coordinator{
		callbacks: make([]namedCallback, 0),
		sigChan:   make(chan os.Signal, 1),
	}
}

// Register adds a shutdown callback with a name for logging
func (c *Coordinator) Register(name string, fn ShutdownFunc) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.callbacks = append(c.callbacks, namedCallback{name: name, fn: fn})
	log.Printf("[shutdown] Registered callback: %s", name)
}

// WaitForSignal blocks until a shutdown signal is received
func (c *Coordinator) WaitForSignal(sig ...os.Signal) {
	if len(sig) == 0 {
		sig = []os.Signal{syscall.SIGTERM, syscall.SIGINT}
	}
	signal.Notify(c.sigChan, sig...)
	
	received := <-c.sigChan
	log.Printf("[shutdown] Received signal: %v", received)
}

// Shutdown executes all registered callbacks with a timeout
func (c *Coordinator) Shutdown(timeout time.Duration) error {
	var err error
	c.shutdownOnce.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()

		c.mu.Lock()
		callbacks := make([]namedCallback, len(c.callbacks))
		copy(callbacks, c.callbacks)
		c.mu.Unlock()

		log.Printf("[shutdown] Starting graceful shutdown (timeout: %v)...", timeout)
		
		for _, cb := range callbacks {
			log.Printf("[shutdown] Executing: %s", cb.name)
			done := make(chan error, 1)
			go func(fn ShutdownFunc) {
				done <- fn(ctx)
			}(cb.fn)

			select {
			case cbErr := <-done:
				if cbErr != nil {
					log.Printf("[shutdown] %s error: %v", cb.name, cbErr)
					if err == nil {
						err = cbErr
					}
				} else {
					log.Printf("[shutdown] %s completed", cb.name)
				}
			case <-ctx.Done():
				log.Printf("[shutdown] %s timeout", cb.name)
				if err == nil {
					err = ctx.Err()
				}
			}
		}
		
		log.Printf("[shutdown] Graceful shutdown finished")
	})
	return err
}

// SignalShutdown triggers shutdown programmatically (for tray exit, etc.)
func (c *Coordinator) SignalShutdown() {
	select {
	case c.sigChan <- syscall.SIGTERM:
	default:
	}
}