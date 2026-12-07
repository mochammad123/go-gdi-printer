package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"print-service/config"
	"print-service/printer"
	"print-service/templating"
	"print-service/winapi"
)

// ServerCallbacks defines callbacks for tray integration
type ServerCallbacks struct {
	GetInstalledPrinters func() ([]string, error)
	OnSetDefaultPrinter  func(printerName string) error
	OnTestPrint          func(printerName string) error
	OnSavePort           func(port int) error
	OnOpenTemplateFolder func()
	OnAddTemplate        func(filePath string) (string, error)
	BuildMode            string
	GetActivePort        func() int
}

// resolveActivePort returns the runtime active port (fallback ke config jika callback belum diset)
func (cb *ServerCallbacks) resolveActivePort() int {
	if cb.GetActivePort != nil {
		if p := cb.GetActivePort(); p > 0 {
			return p
		}
	}
	return config.GetConfig().Port
}

// BuildHandler wraps the mux with the standard middleware chain (Recovery, Logging, CORS, Auth hook)
func BuildHandler(mux *http.ServeMux) http.Handler {
	return MiddlewareChain(mux, Recovery, Logging, CORS, AuthMiddleware)
}

// NewMux creates the router and registers all routes
func NewMux(cb ServerCallbacks) *http.ServeMux {
	mux := http.NewServeMux()
	registerRoutes(mux, cb)
	return mux
}

func registerRoutes(mux *http.ServeMux, cb ServerCallbacks) {
	// GET / dan /dashboard: Health Check JSON fallback untuk API client
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		enableCORS(w)
		if r.Method == http.MethodOptions {
			return
		}
		if r.URL.Path != "/" && r.URL.Path != "/dashboard" {
			sendError(w, http.StatusNotFound, "Endpoint tidak ditemukan")
			return
		}

		templates, _ := templating.ListTemplates()
		curDef, _ := winapi.GetDefaultPrinter()

		sendSuccess(w, "Print Service online", map[string]interface{}{
			"status":            "online",
			"service":           "Print Service (Windows Native GDI)",
			"build_mode":        cb.BuildMode,
			"version":           config.AppVersion,
			"build_environment": config.AppBuildEnvironment(),
			"default_printer":   curDef,
			"port":              cb.resolveActivePort(),
			"template_dir":      templating.GetTemplateDir(),
			"templates":         templates,
			"autostart":         winapi.IsAutoStartEnabled(),
			"endpoints": []string{
				"GET  /",
				"GET  /api/status",
				"GET  /api/printers",
				"GET  /api/templates",
				"POST /api/templates/open-dir",
				"POST /api/templates/upload",
				"POST /api/config/printer",
				"POST /api/config/port",
				"POST /api/config/autostart",
				"POST /api/config/template-dir",
				"POST /api/config/template-source",
				"POST /api/preview",
				"POST /api/print",
			},
		})
	})

	// GET /api/status
	mux.HandleFunc("/api/status", func(w http.ResponseWriter, r *http.Request) {
		enableCORS(w)
		if r.Method == http.MethodOptions {
			return
		}

		defPrinter, _ := winapi.GetDefaultPrinter()
		templates, _ := templating.ListTemplates()
		cfg := config.GetConfig()

		sendSuccess(w, "Print Service status", map[string]interface{}{
			"status":            "online",
			"service":           "Print Service (Windows Native GDI)",
			"build_mode":        cb.BuildMode,
			"version":           config.AppVersion,
			"build_environment": config.AppBuildEnvironment(),
			"default_printer":   defPrinter,
			"port":              cb.resolveActivePort(),
			"configured_port":   cfg.Port,
			"template_dir":      templating.GetTemplateDir(),
			"template_source":   cfg.TemplateSource,
			"synology": map[string]interface{}{
				"default_environment": cfg.Synology.DefaultEnvironment,
				"staging":             synologyProfileJSON(cfg.Synology.Staging),
				"production":          synologyProfileJSON(cfg.Synology.Production),
			},
			"templates": templates,
			"autostart": winapi.IsAutoStartEnabled(),
		})
	})

	// GET /api/printers
	mux.HandleFunc("/api/printers", func(w http.ResponseWriter, r *http.Request) {
		enableCORS(w)
		if r.Method == http.MethodOptions {
			return
		}

		def, _ := winapi.GetDefaultPrinter()
		list, err := winapi.ListInstalledPrinters()
		if err != nil {
			sendError(w, http.StatusInternalServerError, fmt.Sprintf("Gagal mengambil daftar printer: %v", err))
			return
		}

		sendSuccess(w, "Berhasil mengambil daftar printer", map[string]interface{}{
			"default":  def,
			"printers": list,
		})
	})

	// GET /api/templates
	mux.HandleFunc("/api/templates", func(w http.ResponseWriter, r *http.Request) {
		enableCORS(w)
		if r.Method == http.MethodOptions {
			return
		}

		templates, err := templating.ListTemplates()
		if err != nil {
			sendError(w, http.StatusInternalServerError, err.Error())
			return
		}

		sendSuccess(w, "Berhasil mengambil daftar template", templates)
	})

	// POST /api/print
	mux.HandleFunc("/api/print", func(w http.ResponseWriter, r *http.Request) {
		enableCORS(w)
		if r.Method == http.MethodOptions {
			return
		}
		if r.Method != http.MethodPost {
			sendError(w, http.StatusMethodNotAllowed, "Method harus POST")
			return
		}

		var req printer.PrintRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			sendError(w, http.StatusBadRequest, fmt.Sprintf("Invalid JSON: %v", err))
			return
		}

		docs := req.GetData()
		if len(docs) == 0 {
			docs = []printer.DocumentData{{}}
		}

		targetPrinter := req.GetPrinterName()
		if targetPrinter == "" {
			targetPrinter, _ = winapi.GetDefaultPrinter()
		}

		tplName := req.GetTemplateName()
		if tplName == "" && !req.HasInlineTemplate() {
			sendError(w, http.StatusBadRequest, "template_name atau template_json wajib diisi! Cantumkan nama file template atau kirim template_json lengkap dari designer.")
			return
		}

		// Validasi dulu override sumber (template_source/environment/template_dir) → 400 bila invalid
		if _, err := req.GetSourceSpec(); err != nil {
			sendError(w, http.StatusBadRequest, err.Error())
			return
		}

		printResult, err := printer.PrintWithResult(&req, targetPrinter, tplName, docs)
		if err != nil {
			var reqErr *printer.RequestError
			if errors.As(err, &reqErr) {
				sendError(w, http.StatusBadRequest, reqErr.Error())
				return
			}
			log.Printf("Gagal mencetak: %v", err)
			sendError(w, http.StatusInternalServerError, err.Error())
			return
		}

		message := fmt.Sprintf("Berhasil mencetak %d dokumen menggunakan template '%s' ke %s", len(docs), tplName, printResult.PrinterUsed)
		if printResult.FallbackUsed {
			message = fmt.Sprintf("Printer tidak tersedia; %d dokumen dicetak via fallback PDF ke %s", len(docs), printResult.PrinterUsed)
		}
		sendSuccess(w, message, printResult)
	})

	// POST /api/preview (Base64 PNG - hasil render GDI sama persis dengan printer fisik)
	mux.HandleFunc("/api/preview", func(w http.ResponseWriter, r *http.Request) {
		enableCORS(w)
		if r.Method == http.MethodOptions {
			return
		}
		if r.Method != http.MethodPost {
			sendError(w, http.StatusMethodNotAllowed, "Method harus POST")
			return
		}

		var req printer.PrintRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			sendError(w, http.StatusBadRequest, fmt.Sprintf("Invalid JSON: %v", err))
			return
		}

		tplName := req.GetTemplateName()
		if tplName == "" && !req.HasInlineTemplate() {
			sendError(w, http.StatusBadRequest, "template_name atau template_json wajib diisi! Cantumkan nama file template atau kirim template_json lengkap dari designer.")
			return
		}

		docs := req.GetData()
		targetPrinter := req.GetPrinterName()

		spec, err := templating.ResolveSourceSpec(req.GetTemplateSource(), req.GetEnvironment(), req.GetTemplateDir())
		if err != nil {
			sendError(w, http.StatusBadRequest, err.Error())
			return
		}

		log.Printf("Menerima request preview %d dokumen (template: '%s', source: '%s', env: '%s', dir: '%s')\n",
			len(docs), req.GetTemplateName(), req.GetTemplateSource(), req.GetEnvironment(), req.GetTemplateDir())

		previews, err := printer.GeneratePreviewsWithRequest(&req, tplName, spec, docs, targetPrinter)
		if err != nil {
			log.Printf("Gagal membuat preview: %v", err)
			var reqErr *printer.RequestError
			if errors.As(err, &reqErr) {
				sendError(w, http.StatusBadRequest, reqErr.Error())
				return
			}
			sendError(w, http.StatusBadRequest, err.Error())
			return
		}

		sendSuccess(w, fmt.Sprintf("Berhasil membuat preview %d dokumen", len(previews)), previews)
	})

	// POST /api/config/printer
	mux.HandleFunc("/api/config/printer", func(w http.ResponseWriter, r *http.Request) {
		enableCORS(w)
		if r.Method == http.MethodOptions {
			return
		}
		if r.Method != http.MethodPost {
			sendError(w, http.StatusMethodNotAllowed, "Method harus POST")
			return
		}

		var req struct {
			DefaultPrinter string `json:"default_printer"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			sendError(w, http.StatusBadRequest, "Invalid JSON payload")
			return
		}

		req.DefaultPrinter = strings.TrimSpace(req.DefaultPrinter)
		if req.DefaultPrinter == "" {
			sendError(w, http.StatusBadRequest, "Nama printer tidak boleh kosong")
			return
		}

		err := winapi.SetDefaultPrinter(req.DefaultPrinter)
		if err != nil {
			sendError(w, http.StatusInternalServerError, err.Error())
			return
		}

		curCfg := config.GetConfig()
		curCfg.DefaultPrinter = req.DefaultPrinter
		_ = config.SaveConfig(curCfg)

		if cb.OnSetDefaultPrinter != nil {
			_ = cb.OnSetDefaultPrinter(req.DefaultPrinter)
		}

		sendSuccess(w, fmt.Sprintf("Default printer berhasil diubah ke: %s", req.DefaultPrinter), req.DefaultPrinter)
	})

	// POST /api/config/port
	mux.HandleFunc("/api/config/port", func(w http.ResponseWriter, r *http.Request) {
		enableCORS(w)
		if r.Method == http.MethodOptions {
			return
		}
		if r.Method != http.MethodPost {
			sendError(w, http.StatusMethodNotAllowed, "Method harus POST")
			return
		}

		var req struct {
			Port int `json:"port"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			sendError(w, http.StatusBadRequest, "Invalid JSON payload")
			return
		}

		if req.Port < 1024 || req.Port > 65535 {
			sendError(w, http.StatusBadRequest, "Port harus antara 1024 dan 65535")
			return
		}

		if cb.OnSavePort != nil {
			if err := cb.OnSavePort(req.Port); err != nil {
				sendError(w, http.StatusBadRequest, err.Error())
				return
			}
		}

		sendSuccess(w, fmt.Sprintf("Port %d berhasil diterapkan dan disimpan ke config.json", req.Port), req.Port)
	})

	// POST /api/config/template-dir
	mux.HandleFunc("/api/config/template-dir", func(w http.ResponseWriter, r *http.Request) {
		enableCORS(w)
		if r.Method == http.MethodOptions {
			return
		}
		if r.Method != http.MethodPost {
			sendError(w, http.StatusMethodNotAllowed, "Method harus POST")
			return
		}

		var req struct {
			TemplateDir string `json:"template_dir"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			sendError(w, http.StatusBadRequest, "Invalid JSON payload")
			return
		}

		cleanedPath := templating.NormalizePath(strings.TrimSpace(req.TemplateDir))
		if templating.RemoteActive() {
			sendError(w, http.StatusBadRequest, "Template source aktif = synology; gunakan POST /api/config/synology untuk mengubah lokasi folder remote, atau toggle balik ke local")
			return
		}
		curCfg := config.GetConfig()
		curCfg.TemplateDir = cleanedPath
		if err := config.SaveConfig(curCfg); err != nil {
			sendError(w, http.StatusInternalServerError, fmt.Sprintf("Gagal menyimpan konfigurasi: %v", err))
			return
		}

		sendSuccess(w, "Lokasi folder template berhasil disimpan ke config.json", map[string]string{
			"template_dir": cleanedPath,
			"active_dir":   templating.GetTemplateDir(),
		})
	})

	// POST /api/config/template-source (toggle lokasi template: local / synology)
	mux.HandleFunc("/api/config/template-source", func(w http.ResponseWriter, r *http.Request) {
		enableCORS(w)
		if r.Method == http.MethodOptions {
			return
		}
		if r.Method != http.MethodPost {
			sendError(w, http.StatusMethodNotAllowed, "Method harus POST")
			return
		}

		var req struct {
			Source string `json:"source"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			sendError(w, http.StatusBadRequest, "Invalid JSON payload")
			return
		}

		source := strings.ToLower(strings.TrimSpace(req.Source))
		if source != "local" && source != "synology" {
			sendError(w, http.StatusBadRequest, "source harus 'local' atau 'synology'")
			return
		}

		if source == "synology" {
			p := config.GetConfig().Synology.Profile("")
			if strings.TrimSpace(p.BaseURL) == "" || strings.TrimSpace(p.Base) == "" {
				sendError(w, http.StatusBadRequest, "Konfigurasi Synology belum lengkap; isi dulu via POST /api/config/synology")
				return
			}
		}

		curCfg := config.GetConfig()
		curCfg.TemplateSource = source
		if err := config.SaveConfig(curCfg); err != nil {
			sendError(w, http.StatusInternalServerError, fmt.Sprintf("Gagal menyimpan konfigurasi: %v", err))
			return
		}

		templating.ClearSynologyCache()
		msg := "Template source diubah ke local (folder disk)"
		if source == "synology" {
			msg = "Template source diubah ke synology (REST API, read-only)"
		}
		log.Println(msg)
		sendSuccess(w, msg, map[string]interface{}{
			"template_source": source,
			"template_dir":    templating.GetTemplateDir(),
		})
	})

	// Endpoint: Ubah Auto-Start Windows Booting
	mux.HandleFunc("/api/config/autostart", func(w http.ResponseWriter, r *http.Request) {
		enableCORS(w)
		if r.Method == http.MethodOptions {
			return
		}
		if r.Method != http.MethodPost {
			sendError(w, http.StatusMethodNotAllowed, "Method harus POST")
			return
		}

		var req struct {
			Enabled bool `json:"enabled"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			sendError(w, http.StatusBadRequest, "Invalid JSON payload")
			return
		}

		if err := winapi.SetAutoStart(req.Enabled); err != nil {
			log.Printf("Gagal mengatur auto-start Windows: %v\n", err)
			sendError(w, http.StatusInternalServerError, err.Error())
			return
		}

		msg := "Auto-start saat booting dinonaktifkan"
		if req.Enabled {
			msg = "Auto-start saat booting berhasil diaktifkan"
		}
		log.Println(msg)
		sendSuccess(w, msg, map[string]interface{}{
			"autostart": req.Enabled,
		})
	})

	// POST /api/templates/upload
	mux.HandleFunc("/api/templates/upload", func(w http.ResponseWriter, r *http.Request) {
		enableCORS(w)
		if r.Method == http.MethodOptions {
			return
		}
		if r.Method != http.MethodPost {
			sendError(w, http.StatusMethodNotAllowed, "Method harus POST")
			return
		}

		if templating.RemoteActive() {
			sendError(w, http.StatusBadRequest, fmt.Sprintf("Upload dinonaktifkan saat template source = synology (template dikelola manual di NAS: %s)", strings.TrimSpace(config.GetConfig().Synology.Profile("").TemplatePath)))
			return
		}

		r.Body = http.MaxBytesReader(w, r.Body, 10<<20)
		if err := r.ParseMultipartForm(10 << 20); err != nil {
			sendError(w, http.StatusBadRequest, "Ukuran file terlalu besar atau form-data salah")
			return
		}

		file, header, err := r.FormFile("template_file")
		if err != nil {
			sendError(w, http.StatusBadRequest, "Field form-data 'template_file' tidak ditemukan")
			return
		}
		defer file.Close()

		// Sanitasi nama file: cegah path traversal (hanya nama dasar, wajib .json)
		safeName := filepath.Base(filepath.FromSlash(header.Filename))
		if safeName == "." || safeName == ".." || strings.ContainsAny(safeName, `\/:`) {
			sendError(w, http.StatusBadRequest, "Nama file tidak valid")
			return
		}
		if !strings.HasSuffix(strings.ToLower(safeName), ".json") {
			sendError(w, http.StatusBadRequest, "Format file harus berupa .json")
			return
		}

		data, err := io.ReadAll(file)
		if err != nil {
			sendError(w, http.StatusInternalServerError, "Gagal membaca konten file")
			return
		}
		data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))

		var testTpl templating.DocumentTemplate
		if err := json.Unmarshal(data, &testTpl); err != nil {
			sendError(w, http.StatusBadRequest, fmt.Sprintf("Konten bukan format JSON template yang valid: %v", err))
			return
		}
		if err := testTpl.ValidatePaper(); err != nil {
			sendError(w, http.StatusBadRequest, fmt.Sprintf("Ukuran kertas template tidak valid: %v", err))
			return
		}

		destDir := templating.EnsureTemplateFolder()
		destPath := filepath.Join(destDir, safeName)
		if err := os.WriteFile(destPath, data, 0644); err != nil {
			sendError(w, http.StatusInternalServerError, fmt.Sprintf("Gagal menyimpan file template: %v", err))
			return
		}

		log.Printf("Template baru berhasil diunggah: %s", destPath)
		sendSuccess(w, fmt.Sprintf("Template '%s' berhasil diunggah ke folder template", safeName), map[string]string{
			"filename": safeName,
			"path":     destPath,
		})
	})

	// POST /api/templates/open-dir
	mux.HandleFunc("/api/templates/open-dir", func(w http.ResponseWriter, r *http.Request) {
		enableCORS(w)
		if r.Method == http.MethodOptions {
			return
		}
		if r.Method != http.MethodPost {
			sendError(w, http.StatusMethodNotAllowed, "Method harus POST")
			return
		}

		err := templating.OpenTemplateFolder()
		if err != nil {
			sendError(w, http.StatusInternalServerError, fmt.Sprintf("Gagal membuka folder template: %v", err))
			return
		}

		if templating.RemoteActive() {
			sendSuccess(w, "Berhasil membuka lokasi template (Synology) di browser", templating.GetTemplateDir())
			return
		}

		sendSuccess(w, "Berhasil membuka folder template di Explorer", templating.GetTemplateDir())
	})
}

// synologyProfileJSON menampilkan satu profil Synology secara read-only (untuk /api/status)
func synologyProfileJSON(p config.SynologyProfileCfg) map[string]interface{} {
	return map[string]interface{}{
		"base_url":      p.BaseURL,
		"base":          p.Base,
		"template_path": p.TemplatePath,
		"cache_ttl_sec": p.CacheTTLSec,
	}
}

func enableCORS(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-API-Key")
}

func sendSuccess(w http.ResponseWriter, message string, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": message,
		"result":  data,
	})
}

func sendError(w http.ResponseWriter, code int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": false,
		"message": message,
		"result":  nil,
	})
}
