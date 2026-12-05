package templating

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"print-service/config"
)

// GetTemplateDir returns the absolute path to the active template folder (remote folder saat mode Synology).
func GetTemplateDir() string {
	if RemoteActive() {
		return strings.TrimSpace(config.GetConfig().Synology.Profile("").TemplatePath)
	}
	return getLocalTemplateDir()
}

// getLocalTemplateDir seperti GetTemplateDir tetapi selalu folder disk (ignore mode config);
// dipakai saat payload memaksa template_source = local
func getLocalTemplateDir() string {
	if custom := os.Getenv("KNITTO_TEMPLATE_DIR"); custom != "" {
		return NormalizePath(custom)
	}
	cfg := config.GetConfig()
	if cfg.TemplateDir != "" {
		return NormalizePath(cfg.TemplateDir)
	}
	exePath, err := os.Executable()
	if err == nil {
		return filepath.Join(filepath.Dir(exePath), "template")
	}
	return "template"
}

// RemoteTemplateLocation returns a human readable location for the active template source
func RemoteTemplateLocation() string {
	if RemoteActive() {
		p := config.GetConfig().Synology.Profile("")
		return p.BaseURL + strings.Trim(p.TemplatePath, "/")
	}
	return GetTemplateDir()
}

// OpenTemplateFolder opens the active template location (Explorer untuk folder lokal, browser untuk mode Synology)
func OpenTemplateFolder() error {
	if RemoteActive() {
		targetURL := strings.TrimSuffix(config.GetConfig().Synology.Profile("").BaseURL, "/")
		return exec.Command("cmd", "/c", "start", "", targetURL).Start()
	}
	dir := GetTemplateDir()
	_ = os.MkdirAll(dir, 0755)
	return exec.Command("cmd", "/c", "start", "", dir).Start()
}

// AddTemplateFile copies an external JSON template file into the service template folder
func AddTemplateFile(srcPath string) (string, error) {
	if RemoteActive() {
		return "", fmt.Errorf("template dikelola manual di Synology (read-only); salin file .json ke %s di NAS",
			strings.TrimSpace(config.GetConfig().Synology.Profile("").TemplatePath))
	}
	srcPath = strings.Trim(strings.TrimSpace(srcPath), "\"")
	if srcPath == "" {
		return "", fmt.Errorf("path file template asal tidak boleh kosong")
	}

	srcData, err := os.ReadFile(srcPath)
	if err != nil {
		return "", fmt.Errorf("gagal membaca file '%s': %w", srcPath, err)
	}
	srcData = bytes.TrimPrefix(srcData, []byte("\xef\xbb\xbf"))

	var testTpl DocumentTemplate
	if err := json.Unmarshal(srcData, &testTpl); err != nil {
		return "", fmt.Errorf("file '%s' bukan format JSON template yang valid: %w", srcPath, err)
	}
	if err := testTpl.ValidatePaper(); err != nil {
		return "", fmt.Errorf("file '%s' memiliki ukuran kertas tidak valid: %w", srcPath, err)
	}

	targetDir := EnsureTemplateFolder()
	fileName := filepath.Base(srcPath)
	if !strings.HasSuffix(strings.ToLower(fileName), ".json") {
		fileName += ".json"
	}

	destPath := filepath.Join(targetDir, fileName)
	if err := os.WriteFile(destPath, srcData, 0644); err != nil {
		return "", fmt.Errorf("gagal menyalin ke '%s': %w", destPath, err)
	}

	return destPath, nil
}

// EnsureTemplateFolder ensures a template/ folder exists next to the executable.
func EnsureTemplateFolder() string {
	if RemoteActive() {
		// Mode Synology read-only: jangan buat folder lokal, jangan seed embedded ke disk
		return GetTemplateDir()
	}
	targetDir := GetTemplateDir()
	_, statErr := os.Stat(targetDir)
	firstRun := os.IsNotExist(statErr)

	_ = os.MkdirAll(targetDir, 0755)

	if firstRun && embeddedTemplatesFS != nil {
		entries, err := fs.ReadDir(embeddedTemplatesFS, embeddedSubdir)
		if err == nil {
			for _, e := range entries {
				if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".json") {
					destPath := filepath.Join(targetDir, e.Name())
					filePath := e.Name()
					if embeddedSubdir != "" {
						filePath = embeddedSubdir + "/" + e.Name()
					}
					data, err := fs.ReadFile(embeddedTemplatesFS, filePath)
					if err == nil {
						_ = os.WriteFile(destPath, data, 0644)
					}
				}
			}
		}
	}
	return targetDir
}

// ResolveTemplatePath finds the template file in template/ or root directories
func ResolveTemplatePath(templateName string) (string, error) {
	return ResolveTemplatePathWithDir(templateName, "")
}

// ResolveTemplatePathWithDir resolves a template path with an optional custom directory override
func ResolveTemplatePathWithDir(templateName string, customDir string) (string, error) {
	if RemoteActive() {
		return "", fmt.Errorf("mode Synology: template tidak punya path disk (gunakan LoadTemplateWithDir)")
	}
	return resolveLocalDiskPath(templateName, customDir)
}

// resolveLocalDiskPath resolution path disk/UNC tanpa consideration mode config
func resolveLocalDiskPath(templateName string, customDir string) (string, error) {
	raw := NormalizePath(templateName)
	if raw == "" {
		return "", fmt.Errorf("nama template wajib diisi (tidak boleh kosong)! Harap tentukan nama file template")
	}

	name := raw
	if !strings.HasSuffix(strings.ToLower(name), ".json") {
		name += ".json"
	}

	// 1. Cek langsung jika input sudah berupa full path atau UNC path jaringan
	if filepath.IsAbs(name) || strings.HasPrefix(name, `\\`) {
		if fi, err := os.Stat(name); err == nil && !fi.IsDir() {
			return name, nil
		}
	}

	baseName := filepath.Base(name)

	// 2. Jika customDir diberikan (dari payload request API)
	if customDir != "" {
		cDir := NormalizePath(customDir)
		candidate := filepath.Join(cDir, baseName)
		if fi, err := os.Stat(candidate); err == nil && !fi.IsDir() {
			return candidate, nil
		}
	}

	tmplDir := getLocalTemplateDir()
	exePath, _ := os.Executable()
	exeDir := filepath.Dir(exePath)

	// 3. Urutan pencarian
	candidates := []string{
		filepath.Join(tmplDir, baseName),
		filepath.Join("template", baseName),
		filepath.Join(exeDir, "template", baseName),
		filepath.Join(exeDir, baseName),
		name,
		filepath.Join("..", "template", baseName),
		filepath.Join("..", baseName),
	}

	for _, p := range candidates {
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
			return p, nil
		}
	}

	return "", fmt.Errorf("file template '%s' tidak ditemukan di disk maupun jaringan", name)
}

// LoadTemplate reads the requested template JSON from disk or from embedded templates
func LoadTemplate(templateName string) (*DocumentTemplate, error) {
	return LoadTemplateWithDir(templateName, "")
}

// validateRemoteFolderRejectsDiskPath menolak pola path disk (drive/UNC/URL) — mode Synology hanya menerima subfolder remote
func validateRemoteFolderRejectsDiskPath(path string) (string, bool) {
	low := strings.ToLower(path)
	if strings.HasPrefix(low, `\\`) || strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "https://") ||
		strings.Contains(path, ":") {
		return "", true
	}
	return path, false
}

// resolveRemoteTemplateData fetches template JSON bytes from the Synology REST API
// untuk environment tertentu (env kosong = default_environment config)
func resolveRemoteTemplateData(name, env, customDir string) ([]byte, error) {
	profile, err := RemoteProfile(env)
	if err != nil {
		return nil, err
	}
	cfg := profile

	folder := ""
	if strings.TrimSpace(customDir) != "" {
		clean, invalid := validateRemoteFolderRejectsDiskPath(customDir)
		if invalid {
			return nil, fmt.Errorf("mode Synology: template_dir harus berupa subfolder remote (contoh: %s/struk)", strings.Trim(cfg.TemplatePath, "/"))
		}
		folder = strings.Trim(strings.ReplaceAll(clean, "\\", "/"), "/")
	}

	nameDir := ""
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		clean, invalid := validateRemoteFolderRejectsDiskPath(name[:i])
		if invalid {
			return nil, fmt.Errorf("mode Synology: template_name harus berupa nama file (opsional dengan subfolder remote), contoh: %s/struk/cetak_struk_kasir", strings.Trim(cfg.TemplatePath, "/"))
		}
		nameDir = strings.Trim(clean, `/\`)
		base := name[i+1:]
		if !strings.HasSuffix(strings.ToLower(base), ".json") {
			base += ".json"
		}
		if folder == "" {
			folder = nameDir
		}
		name = base
	}

	if !strings.HasSuffix(strings.ToLower(name), ".json") {
		name += ".json"
	}
	if folder == "" {
		folder = strings.Trim(cfg.TemplatePath, "/")
	}

	syn := NewSynology(profile)
	data, err := syn.Download(folder, name)
	if err != nil {
		// Fallback terakhir: embedded template di dalam binary
		if emb, ok := loadTemplateBytesFromEmbedded(name); ok {
			return emb, nil
		}
		return nil, err
	}
	return data, nil
}

// loadTemplateBytesFromEmbedded reads a bundled template from the embedded FS (fallback saat NAS tidak terjangkau)
func loadTemplateBytesFromEmbedded(baseName string) ([]byte, bool) {
	if embeddedTemplatesFS == nil {
		return nil, false
	}
	if !strings.HasSuffix(strings.ToLower(baseName), ".json") {
		baseName += ".json"
	}
	embeddedPath := baseName
	if embeddedSubdir != "" {
		embeddedPath = embeddedSubdir + "/" + baseName
	}
	data, err := fs.ReadFile(embeddedTemplatesFS, embeddedPath)
	if err != nil {
		return nil, false
	}
	return bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")), true
}

// SourceSpec describes a resolved template source decision for a single request
type SourceSpec struct {
	Kind string // "local" atau "synology"
	Env  string // environment Synology ("staging"/"production"), kosong untuk local
	Dir  string // folder override ("" = default sumber ybs)
}

// ResolveSourceSpec memusatkan validasi keputusan sumber template per-request:
// - source kosong            → mode standar dari config (TemplateSource + environment default)
// - "local"                  → folder disk/UNC
// - "synology"               → REST API NAS; env kosong → default_environment config, folder = Dir override
// - source env salah         → error (ditolak caller dengan HTTP 400)
func ResolveSourceSpec(source, env, dir string) (SourceSpec, error) {
	src := strings.ToLower(strings.TrimSpace(source))

	if src == "" {
		cfg := config.GetConfig()
		if strings.ToLower(strings.TrimSpace(cfg.TemplateSource)) == "synology" {
			src = "synology"
		} else {
			src = "local"
		}
	}

	switch src {
	case "local":
		return SourceSpec{Kind: "local", Dir: dir}, nil
	case "synology":
		if strings.TrimSpace(env) != "" && !config.ValidSynologyEnvironment(env) {
			return SourceSpec{}, fmt.Errorf("environment harus '%s' atau '%s'", config.EnvStaging, config.EnvProduction)
		}
		if strings.TrimSpace(env) == "" {
			env = config.GetConfig().Synology.DefaultEnvironment
		}
		env = strings.ToLower(strings.TrimSpace(env))
		// Environment dikunci ke environment saat build (baked-in) —
		// request tidak boleh melompat ke NAS environment lain.
		if env != config.BuildEnvironment {
			return SourceSpec{}, fmt.Errorf("service ini dibangun untuk environment '%s'; environment '%s' tidak tersedia", config.BuildEnvironment, env)
		}
		return SourceSpec{Kind: "synology", Env: env, Dir: dir}, nil
	default:
		return SourceSpec{}, fmt.Errorf("template_source harus 'local', 'synology', atau dikosongkan (mode standar)")
	}
}

// LoadTemplateWithSource reads a template JSON applying a per-request source override
func LoadTemplateWithSource(templateName string, source, env, customDir string) (*DocumentTemplate, error) {
	spec, err := ResolveSourceSpec(source, env, customDir)
	if err != nil {
		return nil, err
	}
	return LoadTemplateWithSpec(templateName, spec)
}

// LoadTemplateWithDir reads template JSON with an optional custom directory override
// (mode dari config — wrapper backward-compat untuk pemanggil lama)
func LoadTemplateWithDir(templateName string, customDir string) (*DocumentTemplate, error) {
	spec, err := ResolveSourceSpec("", "", customDir)
	if err != nil {
		return nil, err
	}
	return LoadTemplateWithSpec(templateName, spec)
}

// LoadTemplateWithSpec reads template JSON based on a resolved source spec
func LoadTemplateWithSpec(templateName string, spec SourceSpec) (*DocumentTemplate, error) {
	name := strings.TrimSpace(templateName)
	if name == "" {
		return nil, fmt.Errorf("nama template wajib diisi")
	}

	// Mode Synology: download via REST API (cache TTL + fallback cache basi + fallback embedded)
	if spec.Kind == "synology" {
		data, err := resolveRemoteTemplateData(name, spec.Env, spec.Dir)
		if err != nil {
			return nil, fmt.Errorf("file template '%s' tidak bisa dimuat dari Synology: %w", name, err)
		}
		var tpl DocumentTemplate
		if err := json.Unmarshal(data, &tpl); err != nil {
			return nil, fmt.Errorf("file template '%s' dari Synology bukan JSON template yang valid: %v", name, err)
		}
		if err := tpl.ValidatePaper(); err != nil {
			return nil, fmt.Errorf("file template '%s' dari Synology tidak valid: %v", name, err)
		}
		return &tpl, nil
	}

	baseName := filepath.Base(name)
	if !strings.HasSuffix(strings.ToLower(baseName), ".json") {
		baseName += ".json"
	}

	// 1. Prioritas 1: Baca dari disk/jaringan jika ada
	targetPath, err := resolveLocalDiskPath(name, spec.Dir)
	if err == nil {
		data, err := os.ReadFile(targetPath)
		if err == nil {
			data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
			var tpl DocumentTemplate
			if err := json.Unmarshal(data, &tpl); err == nil && tpl.ValidatePaper() == nil {
				return &tpl, nil
			}
		}
	}

	// 2. Prioritas 2 (Fallback): Baca dari embedded FS
	if data, ok := loadTemplateBytesFromEmbedded(baseName); ok {
		var tpl DocumentTemplate
		if err := json.Unmarshal(data, &tpl); err == nil && tpl.ValidatePaper() == nil {
			return &tpl, nil
		}
	}

	return nil, fmt.Errorf("file template '%s' tidak ditemukan di folder template (Synology/lokal) maupun di dalam binary: %v", name, err)
}

// ListTemplates lists template file names from the active source (Synology REST API atau folder disk)
func ListTemplates() ([]string, error) {
	if RemoteActive() {
		names, err := SynologyFromConfig("").ListJSONFiles()
		if err != nil {
			return nil, fmt.Errorf("gagal mengambil daftar template dari Synology: %w", err)
		}
		return names, nil
	}

	tmplDir := GetTemplateDir()
	dirs := []string{tmplDir, "template", filepath.Join("..", "template")}
	if exePath, err := os.Executable(); err == nil {
		dirs = append(dirs, filepath.Join(filepath.Dir(exePath), "template"))
	}

	seen := make(map[string]bool)
	var list []string

	for _, d := range dirs {
		entries, err := os.ReadDir(d)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".json") {
				if !seen[e.Name()] {
					seen[e.Name()] = true
					list = append(list, e.Name())
				}
			}
		}
	}

	return list, nil
}

// TestPrintSampleData returns the sample_data embedded in the template for
// Tes Cetak (GUI button / CLI -test). Falls back to a built-in label sample
// when the template has no sample_data or cannot be loaded.
func TestPrintSampleData(templateName string) DocumentData {
	if tpl, err := LoadTemplate(templateName); err == nil && len(tpl.SampleData) > 0 {
		return tpl.SampleData
	}
	return DocumentData{
		"roll_induk":      "IND-TEST001",
		"roll_pecahan":    "PC-TEST001",
		"nama_kain":       "COTTON COMBED 30S (CONTOH)",
		"warna_kain":      "HITAM (CONTOH)",
		"kode_verifikasi": "TEST-123",
		"kode_spk":        "SPK-TEST001",
	}
}
