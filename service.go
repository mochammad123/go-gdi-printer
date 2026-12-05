package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"sync"
	"time"

	"print-service/config"
	"print-service/printer"
	"print-service/server"
	"print-service/shutdown"
	"print-service/templating"
	"print-service/tray"
	"print-service/winapi"
)

// serviceManager owns the HTTP listener + tray and supports live port switching.
type serviceManager struct {
	mu         sync.Mutex
	activePort int
	httpServer *http.Server
	listener   net.Listener
	coord      *shutdown.Coordinator
	trayApp    *tray.TrayApp
}

func runService(port int, enableTray bool, coord *shutdown.Coordinator) {
	m := &serviceManager{
		activePort: port,
		coord:      coord,
	}

	// Apply saved default printer
	cfg := config.GetConfig()
	if cfg.DefaultPrinter != "" {
		_ = winapi.SetDefaultPrinter(cfg.DefaultPrinter)
	}
	defPrinter, _ := winapi.GetDefaultPrinter()

	callbacks := server.ServerCallbacks{
		GetInstalledPrinters: func() ([]string, error) {
			return winapi.ListInstalledPrinters()
		},
		OnSetDefaultPrinter: func(printerName string) error {
			if err := winapi.SetDefaultPrinter(printerName); err != nil {
				return err
			}
			curCfg := config.GetConfig()
			curCfg.DefaultPrinter = printerName
			_ = config.SaveConfig(curCfg)
			if m.trayApp != nil {
				m.trayApp.UpdatePrinter(printerName)
			}
			return nil
		},
		OnTestPrint: func(printerName string) error {
			return printer.PrintDocuments(printerName, "label_kain_80x30", []printer.DocumentData{templating.TestPrintSampleData("label_kain_80x30")})
		},
		OnSavePort: func(p int) error {
			return m.switchPort(p)
		},
		OnOpenTemplateFolder: func() {
			_ = templating.OpenTemplateFolder()
		},
		OnAddTemplate: func(filePath string) (string, error) {
			return templating.AddTemplateFile(filePath)
		},
		BuildMode:     BuildMode,
		GetActivePort: m.getActivePort,
	}

	m.startHTTP(port, callbacks)

	// Shutdown callback for HTTP drain
	coord.Register("HTTP Server", func(ctx context.Context) error {
		return m.shutdownHTTP(ctx)
	})

	if enableTray {
		cb := tray.GuiCallbacks{
			GetInstalledPrinters: callbacks.GetInstalledPrinters,
			OnSetDefaultPrinter:  callbacks.OnSetDefaultPrinter,
			OnTestPrint:          callbacks.OnTestPrint,
			OnSavePort:           callbacks.OnSavePort,
			OnOpenTemplateFolder: callbacks.OnOpenTemplateFolder,
			OnAddTemplate:        callbacks.OnAddTemplate,
			OnUninstall: func() error {
				if err := winapi.UninstallService(); err != nil {
					return err
				}
				go coord.SignalShutdown()
				return nil
			},
		}

		trayApp, err := tray.StartTray(port, defPrinter, cb, func() {
			log.Println("Menghentikan server dari Tray...")
			coord.SignalShutdown()
		})
		if err != nil {
			log.Printf("⚠️ Gagal mengaktifkan tray: %v\n", err)
		} else {
			m.trayApp = trayApp
			coord.Register("System Tray", func(ctx context.Context) error {
				trayApp.Stop()
				return nil
			})
			fmt.Println("📌 System Tray aktif di taskbar (klik kanan icon untuk menu)")
			if winapi.IsLaunchedFromExplorer() {
				trayApp.HideConsole()
			}
		}
	}

	winapi.StartMemoryTrimmer(30 * time.Second)

	fmt.Println("==================================================")
	fmt.Println("🚀 Knitto Print Service v2 (Windows Native GDI)")
	fmt.Printf("📦 Mode Build         : %s\n", BuildMode)
	fmt.Printf("📡 API Server berjalan di http://localhost:%d\n", port)
	fmt.Printf("📦 Template Source    : %s (%s)\n", config.GetConfig().TemplateSource, templating.GetTemplateDir())
	fmt.Printf("📂 Folder Template    : %s\n", templating.GetTemplateDir())
	fmt.Printf("🖨️  Default Printer    : %s\n", defPrinter)
	fmt.Println("--------------------------------------------------")
	fmt.Println("Endpoints:")
	fmt.Printf("  GET  http://localhost:%d/ (Health Check)\n", port)
	fmt.Printf("  GET  http://localhost:%d/api/status\n", port)
	fmt.Printf("  GET  http://localhost:%d/api/printers\n", port)
	fmt.Printf("  GET  http://localhost:%d/api/templates\n", port)
	fmt.Printf("  POST http://localhost:%d/api/templates/open-dir\n", port)
	fmt.Printf("  POST http://localhost:%d/api/templates/upload\n", port)
	fmt.Printf("  POST http://localhost:%d/api/config/printer\n", port)
	fmt.Printf("  POST http://localhost:%d/api/config/port\n", port)
	fmt.Printf("  POST http://localhost:%d/api/config/autostart\n", port)
	fmt.Printf("  POST http://localhost:%d/api/config/template-dir\n", port)
	fmt.Printf("  POST http://localhost:%d/api/print\n", port)
	fmt.Printf("  POST http://localhost:%d/api/preview\n", port)
	fmt.Println("==================================================")
}

func (m *serviceManager) startHTTP(port int, cb server.ServerCallbacks) {
	m.mu.Lock()
	defer m.mu.Unlock()

	mux := server.NewMux(cb)
	m.httpServer = &http.Server{Handler: server.BuildHandler(mux)}

	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		log.Fatalf("Gagal mendengarkan di port %d: %v", port, err)
	}
	m.listener = ln
	m.activePort = port

	go func(ln net.Listener, srv *http.Server) {
		log.Printf("📡 HTTP Server aktif di port :%d", port)
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			// listener ditutup saat port berganti / shutdown
		}
	}(ln, m.httpServer)
}

func (m *serviceManager) getActivePort() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.activePort
}

func (m *serviceManager) switchPort(newPort int) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if newPort == m.activePort {
		return nil
	}
	if newPort < 1024 || newPort > 65535 {
		return fmt.Errorf("port harus antara 1024 dan 65535")
	}

	newLn, err := net.Listen("tcp", fmt.Sprintf(":%d", newPort))
	if err != nil {
		return fmt.Errorf("port %d gagal dibuka atau sedang digunakan: %w", newPort, err)
	}

	curCfg := config.GetConfig()
	curCfg.Port = newPort
	if err := config.SaveConfig(curCfg); err != nil {
		_ = newLn.Close()
		return fmt.Errorf("gagal menyimpan konfigurasi: %w", err)
	}

	oldLn := m.listener
	oldServer := m.httpServer

	m.listener = newLn
	m.activePort = newPort
	m.httpServer = &http.Server{Handler: oldServer.Handler}

	go func(ln net.Listener, srv *http.Server) {
		log.Printf("📡 HTTP Server sekarang aktif di port baru :%d", newPort)
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
		}
	}(newLn, m.httpServer)

	if m.trayApp != nil {
		m.trayApp.UpdatePort(newPort)
	}

	go func(old net.Listener) {
		time.Sleep(500 * time.Millisecond)
		if old != nil {
			_ = old.Close()
		}
	}(oldLn)

	log.Printf("Port berhasil dialihkan ke :%d", newPort)
	return nil
}

func (m *serviceManager) shutdownHTTP(ctx context.Context) error {
	m.mu.Lock()
	srv := m.httpServer
	m.mu.Unlock()
	if srv == nil {
		return nil
	}
	return srv.Shutdown(ctx)
}
