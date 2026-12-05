package main

import (
	"flag"
	"fmt"
	"log"
	"os/exec"
	"strings"
	"time"

	"print-service/config"
	"print-service/printer"
	"print-service/shutdown"
	"print-service/templating"
	"print-service/tray"
	"print-service/winapi"
)

var (
	// DefaultTray menentukan apakah icon tray aktif secara default.
	DefaultTray = "true"
)

func main() {
	winapi.AttachParentConsole()

	initEmbedded()
	templating.EnsureTemplateFolder()

	defaultTrayBool := (strings.ToLower(DefaultTray) != "false" && DefaultTray != "0")

	port := flag.Int("port", 0, "Port untuk REST API server (0 = auto: config.json atau OS assign)")
	templateFlag := flag.String("template", "", "Nama file template di folder template/")
	trayFlag := flag.Bool("tray", defaultTrayBool, "Aktifkan icon System Tray di taskbar Windows")
	testPrint := flag.Bool("test", false, "Cetak 1 dokumen langsung dari template untuk tes")
	infoFlag := flag.Bool("info", false, "Tampilkan informasi ukuran kertas & resolusi printer default")
	listPrinters := flag.Bool("printers", false, "Tampilkan daftar printer yang terpasang")
	listTemplates := flag.Bool("templates", false, "Tampilkan daftar file template yang tersedia")
	addTemplateFlag := flag.String("add-template", "", "Salin file JSON template baru ke folder template service")
	openTemplatesFlag := flag.Bool("open-templates", false, "Buka folder template service di Windows Explorer")
	templateDirFlag := flag.Bool("template-dir", false, "Tampilkan path lokasi folder template")
	autostartFlag := flag.String("autostart", "", "Atur auto-start saat Windows booting ('true' atau 'false')")
	uninstallFlag := flag.Bool("uninstall", false, "Hapus instalasi service (auto-start, shortcut, folder)")
	portableFlag := flag.Bool("portable", false, "Jalankan di folder saat ini tanpa auto-install")
	installFlag := flag.Bool("install", false, "Paksa pasang/deploy ke %LocalAppData% dan buat shortcut")
	flag.Parse()

	// 0. Opsi CLI: Atur auto-start
	if strings.TrimSpace(*autostartFlag) != "" {
		enable := strings.EqualFold(strings.TrimSpace(*autostartFlag), "true") || strings.TrimSpace(*autostartFlag) == "1"
		if err := winapi.SetAutoStart(enable); err != nil {
			log.Fatalf("❌ Gagal mengatur auto-start: %v", err)
		}
		if enable {
			fmt.Println("✅ Auto-start saat Windows booting berhasil diaktifkan.")
		} else {
			fmt.Println("✅ Auto-start saat Windows booting berhasil dinonaktifkan.")
		}
		return
	}

	// 0. Opsi CLI: Tambah template baru
	if strings.TrimSpace(*addTemplateFlag) != "" {
		dest, err := templating.AddTemplateFile(*addTemplateFlag)
		if err != nil {
			log.Fatalf("❌ Gagal menyalin template: %v", err)
		}
		fmt.Println("✅ Berhasil menambahkan template baru!")
		fmt.Printf("📁 Lokasi File: %s\n", dest)
		return
	}

	// 0. Opsi CLI: Uninstall service
	if *uninstallFlag {
		if _, running, _ := winapi.AcquireSingleInstance("Local\\KnittoPrintServiceMutexV2"); running {
			log.Fatalf("Service sedang berjalan. Klik kanan icon tray → Keluar / Stop Service, lalu jalankan -uninstall lagi.")
		}
		if err := winapi.UninstallService(); err != nil {
			log.Fatalf("❌ Gagal uninstall: %v", err)
		}
		fmt.Println("✅ Knitto Print Service berhasil dihapus (auto-start, shortcut, folder instalasi).")
		return
	}

	// 0. Opsi CLI: Buka folder template
	if *openTemplatesFlag {
		fmt.Printf("📂 Membuka folder template: %s\n", templating.GetTemplateDir())
		_ = templating.OpenTemplateFolder()
		return
	}

	// 0. Opsi CLI: Tampilkan path folder template
	if *templateDirFlag {
		fmt.Println(templating.GetTemplateDir())
		return
	}

	// 0. Opsi CLI: Info printer
	if *infoFlag {
		if strings.TrimSpace(*templateFlag) == "" {
			log.Fatalf("Error: flag -template wajib diisi! Contoh: .\\print-service.exe -info -template label_kain_80x30")
		}
		def, err := winapi.GetDefaultPrinter()
		if err != nil {
			log.Fatalf("Error: %v", err)
		}
		tpl, err := templating.LoadTemplate(*templateFlag)
		if err != nil {
			log.Fatalf("Error template: %v", err)
		}
		paper, err := templating.ResolvePaper(tpl, "", "")
		if err != nil {
			log.Fatalf("Error ukuran kertas: %v", err)
		}
		gdi, err := winapi.NewGDIPrinterWithPaper(def, winapi.PaperOptions{
			Size:        paper.Size,
			Orientation: paper.Orientation,
			WidthMm:     paper.WidthMm,
			HeightMm:    paper.HeightMm,
			AutoMargin:  paper.Standard,
		})
		if err != nil {
			log.Fatalf("Error NewGDIPrinter: %v", err)
		}
		defer gdi.Close()

		fmt.Printf("Printer Name : %s\n", def)
		fmt.Printf("Template Name: %s (%s)\n", tpl.Name, *templateFlag)
		fmt.Printf("DPI (X x Y)  : %d x %d DPI\n", gdi.DpiX, gdi.DpiY)
		fmt.Printf("Ukuran       : %.1f mm x %.1f mm (%s %s)\n", paper.WidthMm, paper.HeightMm, paper.Size, paper.Orientation)
		return
	}

	// 1. Opsi CLI: List printers
	if *listPrinters {
		def, _ := winapi.GetDefaultPrinter()
		fmt.Printf("Default Printer: %s\n\n", def)
		printers, err := winapi.ListInstalledPrinters()
		if err != nil {
			log.Fatalf("Error list printer: %v", err)
		}
		fmt.Println("Daftar Printer Terpasang:")
		for i, p := range printers {
			marker := "  "
			if strings.EqualFold(p, def) {
				marker = "-> "
			}
			fmt.Printf("%s[%d] %s\n", marker, i+1, p)
		}
		return
	}

	// 2. Opsi CLI: List templates
	if *listTemplates {
		templates, err := templating.ListTemplates()
		if err != nil {
			log.Fatalf("Error list templates: %v", err)
		}
		fmt.Printf("Daftar Template di folder 'template/': (%d template ditemukan)\n", len(templates))
		for i, t := range templates {
			fmt.Printf("  [%d] %s\n", i+1, t)
		}
		return
	}

	// 3. Opsi CLI: Test print
	if *testPrint {
		if strings.TrimSpace(*templateFlag) == "" {
			log.Fatalf("Error: flag -template wajib diisi! Contoh: .\\print-service.exe -test -template label_kain_80x30")
		}
		def, err := winapi.GetDefaultPrinter()
		if err != nil {
			log.Fatalf("Error: %v", err)
		}
		fmt.Printf("Mencetak dokumen menggunakan template '%s' ke: %s\n", *templateFlag, def)
		err = printer.PrintDocuments(def, *templateFlag, []printer.DocumentData{templating.TestPrintSampleData(*templateFlag)})
		if err != nil {
			log.Fatalf("Gagal mencetak: %v", err)
		}
		fmt.Printf("Sukses mencetak dokumen dari template '%s'!\n", *templateFlag)
		return
	}

	// 4. Single-Instance Check
	hMutex, isAlreadyRunning, err := winapi.AcquireSingleInstance("Local\\KnittoPrintServiceMutexV2")
	if err == nil && isAlreadyRunning {
		fmt.Println("⚠️  Knitto Print Service sudah aktif di background!")
		if !tray.BringNativeGuiToFront() {
			cfg := config.GetConfig()
			targetPort := cfg.Port
			if targetPort == 0 {
				targetPort = 8367
			}
			fmt.Printf("🌐 Membuka status service: http://localhost:%d/api/status\n", targetPort)
			_ = exec.Command("cmd", "/c", "start", fmt.Sprintf("http://localhost:%d/api/status", targetPort)).Start()
		}
		time.Sleep(500 * time.Millisecond)
		return
	}
	if hMutex != 0 {
		defer winapi.ReleaseMutexHandle(hMutex)
	}

	// 4b. Auto-Deploy ke %LOCALAPPDATA%\Knitto\PrintService
	if (*installFlag || !winapi.IsRunningFromPermanentDir()) && !*portableFlag {
		targetExe, errDeploy := winapi.DeployToPermanentDirectory()
		if errDeploy == nil {
			if hMutex != 0 {
				winapi.ReleaseMutexHandle(hMutex)
				hMutex = 0
			}
			_ = exec.Command(targetExe).Start()
			winapi.ShowDeploySuccessDialog(winapi.GetPermanentAppDir())
			return
		}
		log.Printf("⚠️ Gagal auto-deploy: %v (melanjutkan di folder saat ini)\n", errDeploy)
	}

	winapi.EnsureShortcuts()

	if !winapi.IsAutoStartEnabled() {
		_ = winapi.SetAutoStart(true)
	}

	// 5. Muat Konfigurasi
	cfg := config.LoadConfig(*port)

	// 6. Resolve Port (flag > config > OS assign) dan persist
	activePort, err := config.ResolvePort(cfg.Port, *port)
	if err != nil {
		log.Fatalf("Gagal menentukan port: %v", err)
	}
	if activePort != cfg.Port {
		cfg.Port = activePort
		_ = config.SaveConfig(cfg)
	}

	// 7. Graceful shutdown coordinator
	coord := shutdown.NewCoordinator()

	// 8. Jalankan Server REST API & System Tray
	runService(activePort, *trayFlag, coord)

	// 9. Tunggu sinyal shutdown
	coord.WaitForSignal()
	if err := coord.Shutdown(30 * time.Second); err != nil {
		log.Printf("Shutdown selesai dengan error: %v", err)
	}
}
