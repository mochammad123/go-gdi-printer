package config

import (
	"net"
	"testing"
)

func TestResolvePort_FlagPort(t *testing.T) {
	port, err := ResolvePort(8080, 9000)
	if err != nil {
		t.Fatalf("ResolvePort(8080, 9000) error: %v", err)
	}
	if port != 9000 {
		t.Errorf("expected 9000, got %d", port)
	}
}

func TestResolvePort_ConfigPortAvailable(t *testing.T) {
	// Find a free port to use as config
	ln, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatalf("failed to get free port: %v", err)
	}
	freePort := ln.Addr().(*net.TCPAddr).Port
	ln.Close()

	port, err := ResolvePort(freePort, 0)
	if err != nil {
		t.Fatalf("ResolvePort(%d, 0) error: %v", freePort, err)
	}
	if port != freePort {
		t.Errorf("expected %d, got %d", freePort, port)
	}
}

func TestResolvePort_ConfigPortTaken_FallbackToOS(t *testing.T) {
	// Bind to a port to make it unavailable
	ln, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatalf("failed to get free port: %v", err)
	}
	takenPort := ln.Addr().(*net.TCPAddr).Port
	// Keep it open

	port, err := ResolvePort(takenPort, 0)
	ln.Close() // Release after ResolvePort tries

	if err != nil {
		t.Fatalf("ResolvePort(%d, 0) error: %v", takenPort, err)
	}
	if port == takenPort {
		t.Errorf("expected different port (fallback), got same %d", port)
	}
	if port < 1024 || port > 65535 {
		t.Errorf("fallback port out of range: %d", port)
	}
}

func TestResolvePort_ConfigZero_FallbackToOS(t *testing.T) {
	port, err := ResolvePort(0, 0)
	if err != nil {
		t.Fatalf("ResolvePort(0, 0) error: %v", err)
	}
	if port < 1024 || port > 65535 {
		t.Errorf("fallback port out of range: %d", port)
	}
}

func TestValidatePort(t *testing.T) {
	tests := []struct {
		port    int
		wantErr bool
	}{
		{1023, true},
		{1024, false},
		{8080, false},
		{65535, false},
		{65536, true},
	}

	for _, tt := range tests {
		err := validatePort(tt.port)
		if (err != nil) != tt.wantErr {
			t.Errorf("validatePort(%d) error: %v, wantErr: %v", tt.port, err, tt.wantErr)
		}
	}
}
