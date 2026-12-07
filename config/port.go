package config

import (
	"fmt"
	"log"
	"net"
)

// ResolvePort determines the port to use based on priority:
// 1. Flag port (explicit -port argument)
// 2. Config port (from config.json)
// 3. OS-assigned port (bind :0) — persist to config.json
func ResolvePort(cfgPort, flagPort int) (int, error) {
	// Priority 1: explicit flag
	if flagPort > 0 {
		if err := validatePort(flagPort); err != nil {
			return 0, err
		}
		return flagPort, nil
	}

	// Priority 2: config port (if valid)
	if cfgPort > 0 {
		if err := validatePort(cfgPort); err != nil {
			return 0, err
		}
		// Verify port is actually available
		if isPortAvailable(cfgPort) {
			return cfgPort, nil
		}
		log.Printf("Port config %d tidak tersedia, fallback ke OS assign...", cfgPort)
	}

	// Priority 3: OS-assigned port (bind :0)
	port, err := getFreePort()
	if err != nil {
		return 0, fmt.Errorf("gagal mendapatkan port bebas dari OS: %w", err)
	}

	log.Printf("OS assign port: %d", port)
	return port, nil
}

// validatePort checks if port is in valid range
func validatePort(port int) error {
	if port < 1024 || port > 65535 {
		return fmt.Errorf("port harus antara 1024 dan 65535, got: %d", port)
	}
	return nil
}

// isPortAvailable checks if a port can be bound
func isPortAvailable(port int) bool {
	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		return false
	}
	ln.Close()
	return true
}

// getFreePort binds to port 0 to let OS assign a free port
func getFreePort() (int, error) {
	ln, err := net.Listen("tcp", ":0")
	if err != nil {
		return 0, err
	}
	defer ln.Close()

	addr := ln.Addr().(*net.TCPAddr)
	return addr.Port, nil
}
